package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
)

const sheetHead = exportedPrefix + "2026-12-03 exported from database researchsphere on localhost:5433, commit abc, model e5.\n" +
	"kind,item,lang,text,rank,result_id,result,score,relevant\n"

// sheetOf writes a sheet: search q01 (en) with 10 results of which hitsEn are relevant,
// search q02 (bn) with 4 results of which 2 are relevant, venue p01 with 5 of which 3 are.
func sheetOf(hitsEn int, blank bool) string {
	var b strings.Builder
	b.WriteString("\xEF\xBB\xBF# a comment line\r\n" + strings.ReplaceAll(sheetHead, "\n", "\r\n"))
	cell := func(rel bool) string {
		switch {
		case blank:
			return ""
		case rel:
			return "1"
		}
		return "0"
	}
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&b, "search,q01,en,\"people who, teach\",%d,id%d,\"Name — Headline\",,%s\r\n", i, i, cell(i <= hitsEn))
	}
	for i := 1; i <= 4; i++ {
		fmt.Fprintf(&b, "search,q02,bn,বন্যা,%d,id%d,Name,,%s\r\n", i, i, cell(i <= 2))
	}
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&b, "venue,p01,,A project,%d,v%d,\"Venue (V), deadline 2027-01-01\",87,%s\r\n", i, i, cell(i <= 3))
	}
	return b.String()
}

func TestReadAndScoreJudgements(t *testing.T) {
	sh, err := readJudgements(strings.NewReader(sheetOf(7, false)))
	if err != nil {
		t.Fatal(err)
	}
	if sh.date != "2026-12-03" || len(sh.rows) != 19 || sh.unjudged() != 0 || sh.rows[0].text != "people who, teach" {
		t.Errorf("sheet = %q, %d rows, %d unjudged, %q", sh.date, len(sh.rows), sh.unjudged(), sh.rows[0].text)
	}
	j, err := scoreSheet(sh)
	if err != nil {
		t.Fatal(err)
	}
	// q01: 7/10; q02: 2/10 (a list of 4 still divides by 10); all: (0.7 + 0.2) / 2; venues 3/5.
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"en", j.Search["en"].Precision, 0.7}, {"bn", j.Search["bn"].Precision, 0.2},
		{"all", j.Search["all"].Precision, 0.45}, {"venues", j.Venues.Precision, 0.6},
	} {
		if math.Abs(c.got-c.want) > 1e-12 {
			t.Errorf("%s precision = %v, want %v", c.name, c.got, c.want)
		}
	}
	if j.Search["all"].Lists != 2 || j.Search["en"].K != 10 || j.Venues.Lists != 1 || j.Venues.K != 5 || j.SheetDate != "2026-12-03" {
		t.Errorf("judged = %+v", j)
	}
	if !strings.Contains(renderJudged(j), "| Researcher search, all | 2 queries | P@10 = 0.450 |") ||
		!strings.Contains(renderJudged(j), "| Venue recommendations | 1 projects | P@5 = 0.600 |") {
		t.Errorf("rendered:\n%s", renderJudged(j))
	}

	// An empty list counts as a list with no hit.
	empty := sheetHead + "search,q01,en,x,0,,(no results),,0\nsearch,q02,en,y,1,id,Name,,1\n"
	sh, err = readJudgements(strings.NewReader(empty))
	if err != nil {
		t.Fatal(err)
	}
	if j, err := scoreSheet(sh); err != nil || math.Abs(j.Search["en"].Precision-0.05) > 1e-12 {
		t.Errorf("empty list: %v, %v", j.Search["en"], err)
	}
}

func TestReadJudgementsUnjudged(t *testing.T) {
	sh, err := readJudgements(strings.NewReader(sheetOf(0, true)))
	if err != nil {
		t.Fatal(err)
	}
	if sh.unjudged() != 19 {
		t.Errorf("unjudged = %d", sh.unjudged())
	}
	if _, err := scoreSheet(sh); !errors.Is(err, errNothingJudged) {
		t.Errorf("scoring a blank sheet: %v", err)
	}
}

func TestReadJudgementsRefuses(t *testing.T) {
	row := func(kind, item, rank, rel string) string {
		return fmt.Sprintf("%s,%s,en,t,%s,id,r,,%s\n", kind, item, rank, rel)
	}
	ok := row("search", "q01", "1", "1")
	for name, c := range map[string]struct{ body, want string }{
		"relevant 2":        {ok + row("search", "q01", "2", "2"), `line 4: relevant "2"`},
		"relevant yes":      {ok + row("search", "q01", "2", "yes"), `relevant "yes"`},
		"duplicate rank":    {ok + row("search", "q01", "1", "0"), "search q01 rank 1 appears twice"},
		"unknown kind":      {row("people", "q01", "1", "1"), `kind "people"`},
		"rank past k":       {row("venue", "p01", "6", "1"), `rank "6", want 1 to 5`},
		"rank not a number": {row("search", "q01", "x", "1"), `rank "x"`},
		"no item":           {row("search", "", "1", "1"), "no item"},
		"empty list judged": {row("search", "q01", "0", "1"), "an empty list (rank 0) cannot be relevant"},
		"too many columns":  {"search,q01,en,t,1,id,r,,1,0\n", "wrong number of fields"},
		"empty with rows":   {row("search", "q01", "0", "0") + row("search", "q01", "1", "1"), "marked empty (rank 0) but has results"},
		"no rows":           {"", "no rows"},
		"few columns":       {"search,q01,en\n", "wrong number of fields"},
	} {
		_, err := readJudgements(strings.NewReader(sheetHead + c.body))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", name, err, c.want)
		}
	}
	if _, err := readJudgements(strings.NewReader("kind,item\n")); err == nil || !strings.Contains(err.Error(), "header") {
		t.Errorf("bad header: %v", err)
	}
	if _, err := readJudgements(strings.NewReader("# only comments\n")); err == nil {
		t.Error("an empty sheet was accepted")
	}
}

// newSheet is a sheet in the current format with the rubric line: search q01 (en, 10 results),
// search q02 (bn, 10 results), venue p01 (5 results). cells gives each row's relevant,
// ai_relevant and human_sample cells by kind, item and rank; unnamed rows are blank.
func newSheet(cells func(kind, item string, rank int) (rel, ai, sample string)) string {
	var b strings.Builder
	b.WriteString(exportedPrefix + "2026-12-06 exported from database researchsphere on localhost:5433, commit abc, model e5.\n")
	b.WriteString(rubricPrefix + rubricSearchDef + rubricVenueSep + rubricVenueDef + "\n")
	b.WriteString(strings.Join(judgeColumns, ",") + "\n")
	for _, l := range []struct {
		kind, item, lang string
		n                int
	}{{kindSearch, "q01", "en", 10}, {kindSearch, "q02", "bn", 10}, {kindVenue, "p01", "", 5}} {
		for i := 1; i <= l.n; i++ {
			rel, ai, sample := cells(l.kind, l.item, i)
			fmt.Fprintf(&b, "%s,%s,%s,\"text, %s\",%d,id%d,\"Result %d\",,%s,%s,%s\n", l.kind, l.item, l.lang, l.item, i, i, i, rel, ai, sample)
		}
	}
	return b.String()
}

func TestReadJudgementsNewColumns(t *testing.T) {
	sh, err := readJudgements(strings.NewReader(newSheet(func(kind, item string, rank int) (string, string, string) {
		if item == "q01" {
			return "1", "0", "1"
		}
		return "", "", ""
	})))
	if err != nil {
		t.Fatal(err)
	}
	if r := sh.rows[0]; r.relevant != 1 || r.ai != 0 || !r.sample || sh.rows[10].ai != -1 || sh.rows[10].sample {
		t.Errorf("rows = %+v, %+v", sh.rows[0], sh.rows[10])
	}
	if sh.rubric[kindSearch] != rubricSearchDef || sh.rubric[kindVenue] != rubricVenueDef {
		t.Errorf("rubric = %q", sh.rubric)
	}
	// The sheet exported before the AI judge reads with the new cells blank.
	old, err := readJudgements(strings.NewReader(sheetOf(7, false)))
	if err != nil || old.rows[0].ai != -1 || old.rows[0].sample || len(old.rubric) != 0 {
		t.Errorf("old sheet: %+v, %v", old.rows[0], err)
	}
	head := strings.Join(judgeColumns, ",") + "\n"
	for name, c := range map[string]struct{ body, want string }{
		"ai 2":          {"search,q01,en,t,1,id,r,,1,2,\n", `ai_relevant "2"`},
		"sample 0":      {"search,q01,en,t,1,id,r,,1,1,0\n", `human_sample "0"`},
		"empty list ai": {"search,q01,en,t,0,,r,,0,1,\n", "an empty list (rank 0) cannot be relevant"},
		"calls bad":     {"", "the calls must be a whole number"},
	} {
		body := head + c.body
		if name == "calls bad" {
			body = aiCallsPrefix + "2026-12-06 many\n" + head + "search,q01,en,t,1,id,r,,1,,\n"
		}
		if _, err := readJudgements(strings.NewReader(body)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", name, err, c.want)
		}
	}
}

// Writing a sheet back keeps every relevant cell and comment line as read, and adds the AI
// judge's lines and columns.
func TestSheetRoundTrip(t *testing.T) {
	in := strings.Replace(sheetOf(7, false), ",,1\r\n", ",, 1\r\n", 1) // an odd but valid cell survives
	sh, err := readJudgements(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	sh.rows[0].ai, sh.rows[1].sample = 1, true
	sh.aiBy, sh.callsDay, sh.calls = "2026-12-06 by Groq, model m, temperature 0, one call per list", "2026-12-06", 3
	b, err := sh.encode()
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	for _, want := range []string{"# a comment line\n", exportedPrefix + "2026-12-03", aiJudgedPrefix + "2026-12-06 by Groq",
		aiCallsPrefix + "2026-12-06 3\n", strings.Join(judgeColumns, ",") + "\n", `,id1,Name — Headline,," 1",1,` + "\n", ",id2,Name — Headline,,1,,1\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("written sheet lacks %q:\n%s", want, out)
		}
	}
	back, err := readJudgements(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if back.aiBy != sh.aiBy || back.calls != 3 || back.callsDay != "2026-12-06" || len(back.comments) != len(sh.comments) {
		t.Errorf("read back: %q %d %q %d comments", back.aiBy, back.calls, back.callsDay, len(back.comments))
	}
	for i := range sh.rows {
		if back.rows[i].relevant != sh.rows[i].relevant || back.rows[i].raw[8] != sh.rows[i].raw[8] ||
			back.rows[i].ai != sh.rows[i].ai || back.rows[i].sample != sh.rows[i].sample {
			t.Errorf("row %d: %+v, want %+v", i, back.rows[i], sh.rows[i])
		}
	}
}

// Each judge is scored over the lists it judged whole; the two are never mixed.
func TestScoreSheetByJudge(t *testing.T) {
	// A person judged q01 whole (4 hits) and q02 in part; the AI judged every list:
	// q01 6 hits, q02 1 hit, p01 2 hits.
	sh, err := readJudgements(strings.NewReader(newSheet(func(kind, item string, rank int) (string, string, string) {
		bit := func(b bool) string { return map[bool]string{true: "1", false: "0"}[b] }
		switch item {
		case "q01":
			return bit(rank <= 4), bit(rank <= 6), "1"
		case "q02":
			rel := ""
			if rank <= 3 {
				rel = "1"
			}
			return rel, bit(rank <= 1), ""
		}
		return "", bit(rank <= 2), ""
	})))
	if err != nil {
		t.Fatal(err)
	}
	sh.aiBy = "2026-12-06 by Groq, model m"
	j, err := scoreSheet(sh)
	if err != nil {
		t.Fatal(err)
	}
	if j.HumanLists != 1 || j.TotalLists != 3 || j.HumanPartial != 1 || !j.HumanSample || j.Venues != nil ||
		math.Abs(j.Search["en"].Precision-0.4) > 1e-12 || j.Search["bn"].Lists != 0 {
		t.Errorf("human = %+v", j)
	}
	a := j.AI
	if a == nil || a.Lists != 3 || a.By != sh.aiBy || math.Abs(a.Search["all"].Precision-0.35) > 1e-12 ||
		a.Venues == nil || math.Abs(a.Venues.Precision-0.4) > 1e-12 {
		t.Fatalf("ai = %+v", a)
	}
	// Both judged q01 whole and q02 ranks 1 to 3: 13 results. q01 agrees on 8 of 10 (ranks 5
	// and 6 differ), q02 on 1 of 3. Observed 9/13; person 7/13 relevant, AI 7/13.
	g := j.Agreement
	po, ph := 9.0/13, 7.0/13
	pe := ph*ph + (1-ph)*(1-ph)
	if g == nil || g.Results != 13 || math.Abs(g.Observed-po) > 1e-12 || g.Kappa == nil || math.Abs(*g.Kappa-(po-pe)/(1-pe)) > 1e-12 {
		t.Errorf("agreement = %+v", g)
	}
	text := renderJudged(j)
	for _, want := range []string{"**Human-judged** (judged by a person: 1 of 3 lists, a random sample of whole lists",
		"| Researcher search, en | 1 queries | P@10 = 0.400 |", "1 lists judged only in part by a person are left out.",
		"**AI-judged, not human** (2026-12-06 by Groq, model m; 3 of 3 lists", "| Venue recommendations | 1 projects | P@5 = 0.400 |",
		"**Human vs AI agreement** on the 13 results both judged"} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered lacks %q:\n%s", want, text)
		}
	}
}

func TestAgreementKappa(t *testing.T) {
	rows := func(pairs ...[2]int) []judgement {
		var out []judgement
		for i, p := range pairs {
			out = append(out, judgement{rank: i + 1, relevant: p[0], ai: p[1]})
		}
		return out
	}
	// Perfect agreement with both answers: kappa 1.
	if g := agreementOf(rows([2]int{1, 1}, [2]int{0, 0}, [2]int{1, 1}, [2]int{0, 0})); g == nil || g.Kappa == nil || math.Abs(*g.Kappa-1) > 1e-12 {
		t.Errorf("perfect: %+v", g)
	}
	// Agreement at chance: person 1,1,0,0, AI 1,0,1,0: observed 0.5, expected 0.5, kappa 0.
	if g := agreementOf(rows([2]int{1, 1}, [2]int{1, 0}, [2]int{0, 1}, [2]int{0, 0})); g == nil || g.Kappa == nil || math.Abs(*g.Kappa) > 1e-12 {
		t.Errorf("chance: %+v", g)
	}
	// Both always 0: expected agreement 1, kappa undefined.
	if g := agreementOf(rows([2]int{0, 0}, [2]int{0, 0})); g == nil || g.Kappa != nil || g.Observed != 1 {
		t.Errorf("one class: %+v", g)
	}
	// Rows one judge left blank, and empty-list rows, do not count.
	if g := agreementOf([]judgement{{rank: 1, relevant: 1, ai: -1}, {rank: 0, relevant: 0, ai: 0}}); g != nil {
		t.Errorf("nothing both judged: %+v", g)
	}
	if !strings.Contains(renderJudged(Judged{TotalLists: 1, Agreement: &Agreement{Results: 2, Observed: 1}}), "Cohen's kappa n/a") {
		t.Error("undefined kappa not shown as n/a")
	}
}
