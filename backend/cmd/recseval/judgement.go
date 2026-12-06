package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The judgement sheet (slice 28, docs/evaluation/judgements.csv): what the system returned
// for 20 hand-written search queries (top 10 researchers) and 10 hand-written projects (top 5
// venues with a deadline ahead). A person fills the relevant column with 1 or 0; the optional
// AI judge (judge-ai, judgeai.go) fills ai_relevant and never relevant; human_sample marks
// the whole lists a person was asked to judge. judge-export writes it, judge-score reads it.

// judgeColumns is the sheet's header row. legacyJudgeColumns is the header of a sheet
// exported before the AI judge; such a sheet reads with the two new columns blank and is
// written back with them.
var (
	judgeColumns       = []string{"kind", "item", "lang", "text", "rank", "result_id", "result", "score", "relevant", "ai_relevant", "human_sample"}
	legacyJudgeColumns = judgeColumns[:9]
)

// The two kinds of list and how many results each is judged at.
const (
	kindSearch = "search"
	kindVenue  = "venue"
	searchK    = 10
	venueJK    = 5
)

// Comment lines the tools read. exportedPrefix says when the sheet was exported; the rubric
// line holds the question a judge answers for each kind; aiJudgedPrefix says who the AI judge
// was; aiCallsPrefix counts the AI judge's calls of one UTC day (EVAL_JUDGE_DAILY_LIMIT).
const (
	exportedPrefix  = "# exported: "
	rubricPrefix    = "# search: "
	rubricVenueSep  = " venue: "
	aiJudgedPrefix  = "# ai-judged: "
	aiCallsPrefix   = "# ai-judge-calls: "
	rubricSearchDef = "would a person who typed this query want to contact this researcher?"
	rubricVenueDef  = "could this project sensibly be submitted to this venue?"
)

// judgement is one row. Rank 0 marks a list that came back empty: it counts as a list with
// no relevant result.
type judgement struct {
	line                    int
	kind, item, lang, text  string
	rank                    int
	resultID, result, score string
	relevant                int  // 1, 0, or -1 when not judged by a person yet
	ai                      int  // the AI judge's 1 or 0, or -1 when not judged by it yet
	sample                  bool // human_sample: part of the lists a person is asked to judge
	raw                     []string
}

// sheet is a read judgement sheet.
type sheet struct {
	date     string   // from the exported comment line, "" when absent
	comments []string // the comment lines but the AI judge's two, in order
	rubric   map[string]string
	aiBy     string // the AI judge's line without its prefix, "" when none
	callsDay string // the UTC day of the AI judge's calls counted in calls
	calls    int
	rows     []judgement
}

// unjudged counts the results whose relevant cell is still blank.
func (s sheet) unjudged() int {
	n := 0
	for _, r := range s.rows {
		if r.relevant < 0 {
			n++
		}
	}
	return n
}

// readJudgements reads a sheet: an optional UTF-8 byte order mark, comment lines starting
// with #, the header row, then one row per result. It refuses an unknown kind, a rank
// outside the list, a duplicate (kind, item, rank), a relevant or ai_relevant cell other
// than blank, 0 or 1, a human_sample cell other than blank or 1, and an empty-list row
// (rank 0) judged relevant.
func readJudgements(r io.Reader) (sheet, error) {
	sh := sheet{rubric: map[string]string{}}
	b, err := io.ReadAll(r)
	if err != nil {
		return sh, err
	}
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(line, "#") {
			continue
		}
		switch {
		case strings.HasPrefix(line, aiJudgedPrefix):
			sh.aiBy = strings.TrimPrefix(line, aiJudgedPrefix)
			continue
		case strings.HasPrefix(line, aiCallsPrefix):
			f := strings.Fields(strings.TrimPrefix(line, aiCallsPrefix))
			if len(f) != 2 {
				return sh, fmt.Errorf("%q: want %s<UTC date> <calls>", line, aiCallsPrefix)
			}
			n, err := strconv.Atoi(f[1])
			if err != nil || n < 0 {
				return sh, fmt.Errorf("%q: the calls must be a whole number", line)
			}
			sh.callsDay, sh.calls = f[0], n
			continue
		case strings.HasPrefix(line, exportedPrefix) && sh.date == "":
			sh.date, _, _ = strings.Cut(strings.TrimPrefix(line, exportedPrefix), " ")
		case strings.HasPrefix(line, rubricPrefix):
			search, venue, ok := strings.Cut(strings.TrimPrefix(line, rubricPrefix), rubricVenueSep)
			if ok && strings.TrimSpace(search) != "" && strings.TrimSpace(venue) != "" {
				sh.rubric[kindSearch], sh.rubric[kindVenue] = strings.TrimSpace(search), strings.TrimSpace(venue)
			}
		}
		sh.comments = append(sh.comments, line)
	}
	cr := csv.NewReader(bytes.NewReader(b))
	cr.Comment = '#'
	cr.FieldsPerRecord = 0 // the header row sets it; the header is checked below
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return sh, errors.New("the sheet is empty")
	}
	if err != nil {
		return sh, err
	}
	switch strings.Join(header, ",") {
	case strings.Join(judgeColumns, ","), strings.Join(legacyJudgeColumns, ","):
	default:
		return sh, fmt.Errorf("header %q, want %q", strings.Join(header, ","), strings.Join(judgeColumns, ","))
	}
	seen := map[string]bool{}
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return sh, err
		}
		line, _ := cr.FieldPos(0)
		raw := append(append([]string(nil), rec...), make([]string, len(judgeColumns)-len(rec))...)
		j := judgement{line: line, kind: raw[0], item: strings.TrimSpace(raw[1]), lang: raw[2], text: raw[3],
			resultID: raw[5], result: raw[6], score: raw[7], relevant: -1, ai: -1, raw: raw}
		k := searchK
		switch j.kind {
		case kindSearch:
		case kindVenue:
			k = venueJK
		default:
			return sh, fmt.Errorf("line %d: kind %q, want search or venue", line, j.kind)
		}
		if j.item == "" {
			return sh, fmt.Errorf("line %d: no item", line)
		}
		if j.rank, err = strconv.Atoi(strings.TrimSpace(raw[4])); err != nil || j.rank < 0 || j.rank > k {
			return sh, fmt.Errorf("line %d: rank %q, want 1 to %d (0 for an empty list)", line, raw[4], k)
		}
		for _, c := range []struct {
			name string
			cell string
			dst  *int
		}{{"relevant", raw[8], &j.relevant}, {"ai_relevant", raw[9], &j.ai}} {
			switch v := strings.TrimSpace(c.cell); v {
			case "":
			case "0", "1":
				*c.dst = int(v[0] - '0')
			default:
				return sh, fmt.Errorf("line %d: %s %q, want 1 (relevant), 0 (not relevant) or blank (not judged yet)", line, c.name, v)
			}
		}
		switch v := strings.TrimSpace(raw[10]); v {
		case "":
		case "1":
			j.sample = true
		default:
			return sh, fmt.Errorf("line %d: human_sample %q, want 1 (a person judges this list) or blank", line, v)
		}
		if j.rank == 0 && (j.relevant == 1 || j.ai == 1) {
			return sh, fmt.Errorf("line %d: an empty list (rank 0) cannot be relevant", line)
		}
		key := j.kind + "\x00" + j.item + "\x00" + strconv.Itoa(j.rank)
		if seen[key] {
			return sh, fmt.Errorf("line %d: %s %s rank %d appears twice", line, j.kind, j.item, j.rank)
		}
		seen[key] = true
		sh.rows = append(sh.rows, j)
	}
	for _, j := range sh.rows {
		if j.rank == 0 {
			for _, o := range sh.rows {
				if o.kind == j.kind && o.item == j.item && o.rank > 0 {
					return sh, fmt.Errorf("line %d: %s %s is marked empty (rank 0) but has results", j.line, j.kind, j.item)
				}
			}
		}
	}
	if len(sh.rows) == 0 {
		return sh, errors.New("the sheet has no rows")
	}
	return sh, nil
}

// readSheetFile reads the sheet at path.
func readSheetFile(path string) (sheet, error) {
	f, err := os.Open(path) //nolint:gosec // the sheet the developer named
	if err != nil {
		return sheet{}, err
	}
	defer func() { _ = f.Close() }()
	sh, err := readJudgements(f)
	if err != nil {
		return sh, fmt.Errorf("%s: %w", path, err)
	}
	return sh, nil
}

// encode writes the sheet in the current format: its comment lines, the AI judge's two lines
// when set, the header and the rows. The first nine cells of each row are written as they were
// read, so the relevant column a person filled never changes; ai_relevant and human_sample come
// from the row.
func (s sheet) encode() ([]byte, error) {
	var b bytes.Buffer
	for _, c := range s.comments {
		b.WriteString(c + "\n")
	}
	if s.aiBy != "" {
		b.WriteString(aiJudgedPrefix + s.aiBy + "\n")
	}
	if s.callsDay != "" {
		fmt.Fprintf(&b, "%s%s %d\n", aiCallsPrefix, s.callsDay, s.calls)
	}
	w := csv.NewWriter(&b)
	if err := w.Write(judgeColumns); err != nil {
		return nil, err
	}
	for _, r := range s.rows {
		rec := append([]string(nil), r.raw[:9]...)
		ai, sample := "", ""
		if r.ai >= 0 {
			ai = strconv.Itoa(r.ai)
		}
		if r.sample {
			sample = "1"
		}
		if err := w.Write(append(rec, ai, sample)); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

// writeSheetFile writes the sheet to path through a temporary file in the same folder, so an
// interrupted write leaves the old sheet whole.
func writeSheetFile(path string, s sheet) error {
	b, err := s.encode()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".judgements-*.csv")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // a document in the repository
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// errNothingJudged is scoreSheet's answer for a sheet with no list judged whole by anyone.
var errNothingJudged = errors.New("no list is judged whole yet, by a person (relevant) or by the AI judge (ai_relevant)")

// scoreSheet computes the judged precision of a sheet, kept apart by who judged: by a person
// (relevant) over the lists whose every row a person filled, by the AI judge (ai_relevant) over
// the lists it filled whole, and the agreement of the two on the results both judged. A list
// shorter than k still divides by k, as AI-5.2 does.
func scoreSheet(sh sheet) (Judged, error) {
	j := Judged{SheetDate: sh.date}
	human := precisionOf(sh.rows, func(r judgement) int { return r.relevant })
	ai := precisionOf(sh.rows, func(r judgement) int { return r.ai })
	j.TotalLists = human.total
	if human.complete > 0 {
		j.Search, j.Venues, j.HumanLists, j.HumanPartial = human.search, human.venues, human.complete, human.partial
		for _, r := range sh.rows {
			if r.sample {
				j.HumanSample = true
				break
			}
		}
	}
	if ai.complete > 0 {
		by := sh.aiBy
		if by == "" {
			by = "an unnamed model"
		}
		j.AI = &AIJudged{By: by, Lists: ai.complete, Partial: ai.partial, Search: ai.search, Venues: ai.venues}
	}
	j.Agreement = agreementOf(sh.rows)
	if j.HumanLists == 0 && j.AI == nil {
		return j, errNothingJudged
	}
	return j, nil
}

// listPrecision is the precision of the lists one judge filled whole.
type listPrecision struct {
	search                   map[string]JudgedScore
	venues                   *JudgedScore
	complete, partial, total int
}

// precisionOf scores the lists whose every row get judges (0 or 1): P@10 of the search lists
// by language (en, bn, all) and P@5 of the venue lists. Lists it judged only in part are
// counted in partial and left out.
func precisionOf(rows []judgement, get func(judgement) int) listPrecision {
	type list struct {
		kind, lang    string
		hits, blank   int
		judged, total int
	}
	lists := map[string]*list{}
	var order []string
	for _, r := range rows {
		key := r.kind + "\x00" + r.item
		l, ok := lists[key]
		if !ok {
			l = &list{kind: r.kind, lang: r.lang}
			lists[key] = l
			order = append(order, key)
		}
		l.total++
		switch get(r) {
		case 1:
			l.hits++
			l.judged++
		case 0:
			l.judged++
		default:
			l.blank++
		}
	}
	p := listPrecision{search: map[string]JudgedScore{}, total: len(order)}
	sums := map[string]float64{}
	var venueSum float64
	venues := 0
	for _, key := range order {
		l := lists[key]
		switch {
		case l.blank == 0:
			p.complete++
		case l.judged > 0:
			p.partial++
			continue
		default:
			continue
		}
		if l.kind == kindVenue {
			venues++
			venueSum += float64(l.hits) / venueJK
			continue
		}
		for _, lang := range []string{l.lang, "all"} {
			s := p.search[lang]
			s.Lists++
			s.K = searchK
			p.search[lang] = s
			sums[lang] += float64(l.hits) / searchK
		}
	}
	for lang, s := range p.search {
		s.Precision = sums[lang] / float64(s.Lists)
		p.search[lang] = s
	}
	if len(p.search) == 0 {
		p.search = nil
	}
	if venues > 0 {
		p.venues = &JudgedScore{Lists: venues, K: venueJK, Precision: venueSum / float64(venues)}
	}
	return p
}

// agreementOf compares the person and the AI judge on every result both judged (empty-list
// rows, which have no result, are left out): the share that agree and Cohen's kappa,
// (observed - expected) / (1 - expected), where expected is the agreement two judges with the
// same rates of 1 would reach by chance. Kappa is left out when expected is 1 (both judges
// gave one answer only). Nil when no result is judged by both.
func agreementOf(rows []judgement) *Agreement {
	n, agree, human1, ai1 := 0, 0, 0, 0
	for _, r := range rows {
		if r.rank == 0 || r.relevant < 0 || r.ai < 0 {
			continue
		}
		n++
		if r.relevant == r.ai {
			agree++
		}
		human1 += r.relevant
		ai1 += r.ai
	}
	if n == 0 {
		return nil
	}
	po := float64(agree) / float64(n)
	ph, pa := float64(human1)/float64(n), float64(ai1)/float64(n)
	pe := ph*pa + (1-ph)*(1-pa)
	a := &Agreement{Results: n, Observed: po, HumanRelevant: ph, AIRelevant: pa}
	if pe < 1-1e-12 {
		k := (po - pe) / (1 - pe)
		a.Kappa = &k
	}
	return a
}

// renderJudged is the judged block of docs/evaluation.md: each number says who judged it.
func renderJudged(j Judged) string {
	var b strings.Builder
	date := j.SheetDate
	if date == "" {
		date = "an unknown day"
	}
	fmt.Fprintf(&b, "Sheet exported on %s (`make eval-judge-score`). Each part below says who judged it.\n\n", date)
	if j.HumanLists > 0 {
		scope := "every list"
		if j.HumanLists < j.TotalLists {
			scope = fmt.Sprintf("%d of %d lists", j.HumanLists, j.TotalLists)
			if j.HumanSample {
				scope += ", a random sample of whole lists (`sample=`, seed 17)"
			}
		}
		fmt.Fprintf(&b, "**Human-judged** (judged by a person: %s):\n\n", scope)
		writeJudgedTable(&b, j.Search, j.Venues)
	} else {
		b.WriteString("**Human-judged:** no list is judged whole by a person yet.\n")
	}
	if j.HumanPartial > 0 {
		fmt.Fprintf(&b, "\n%d lists judged only in part by a person are left out.\n", j.HumanPartial)
	}
	if a := j.AI; a != nil {
		fmt.Fprintf(&b, "\n**AI-judged, not human** (%s; %d of %d lists, `make eval-judge-ai`). Not a human judgement:\n\n", a.By, a.Lists, j.TotalLists)
		writeJudgedTable(&b, a.Search, a.Venues)
	}
	if g := j.Agreement; g != nil {
		kappa := "n/a (one judge gave a single answer throughout)"
		if g.Kappa != nil {
			kappa = fmt.Sprintf("%.3f", *g.Kappa)
		}
		fmt.Fprintf(&b, "\n**Human vs AI agreement** on the %d results both judged: observed agreement %.3f, Cohen's kappa %s (share relevant: person %.3f, AI %.3f).\n",
			g.Results, g.Observed, kappa, g.HumanRelevant, g.AIRelevant)
	}
	return b.String()
}

func writeJudgedTable(b *strings.Builder, search map[string]JudgedScore, venues *JudgedScore) {
	b.WriteString("| Lists | Judged | Precision |\n| --- | ---: | ---: |\n")
	for _, lang := range searchLangs {
		if s, ok := search[lang]; ok {
			fmt.Fprintf(b, "| Researcher search, %s | %d queries | P@%d = %.3f |\n", lang, s.Lists, s.K, s.Precision)
		}
	}
	if venues != nil {
		fmt.Fprintf(b, "| Venue recommendations | %d projects | P@%d = %.3f |\n", venues.Lists, venues.K, venues.Precision)
	}
}
