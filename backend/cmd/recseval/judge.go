package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	embeddingdomain "github.com/ARAFATH-SH/researchsphere/backend/internal/embedding/domain"
	embeddingusecase "github.com/ARAFATH-SH/researchsphere/backend/internal/embedding/usecase"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/postgres"
	profilepg "github.com/ARAFATH-SH/researchsphere/backend/internal/profile/adapter/postgres"
	profiledomain "github.com/ARAFATH-SH/researchsphere/backend/internal/profile/domain"
	profileusecase "github.com/ARAFATH-SH/researchsphere/backend/internal/profile/usecase"
	recommendationpg "github.com/ARAFATH-SH/researchsphere/backend/internal/recommendation/adapter/postgres"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/recommendation/adapter/postgres/sqlcgen"
)

// judgeQuery is one hand-written search query of the judgement sheet. The queries were
// fixed before the first export and are never changed after seeing a result.
type judgeQuery struct {
	ID   string `json:"id"`
	Lang string `json:"lang"`
	Text string `json:"text"`
}

// judgeProject is one hand-written, fictional project of the judgement sheet: prose, not the
// sample templates.
type judgeProject struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Abstract string `json:"abstract"`
}

//go:embed judge_queries.json
var judgeQueriesJSON []byte

//go:embed judge_projects.json
var judgeProjectsJSON []byte

func loadJudgeInputs() ([]judgeQuery, []judgeProject, error) {
	var qs []judgeQuery
	if err := json.Unmarshal(judgeQueriesJSON, &qs); err != nil {
		return nil, nil, fmt.Errorf("judge_queries.json: %w", err)
	}
	var ps []judgeProject
	if err := json.Unmarshal(judgeProjectsJSON, &ps); err != nil {
		return nil, nil, fmt.Errorf("judge_projects.json: %w", err)
	}
	return qs, ps, nil
}

// fictionalDomains are the only email domains a person in the judgement sheet may have: the
// sample, ui:compare and dev-seed accounts, and the other domains RFC 2606 reserves for
// examples. The sheet is committed, so a result of any other account stops the export.
var fictionalDomains = map[string]bool{
	"sample.researchsphere.local":  true,
	"compare.researchsphere.local": true,
	"example.com":                  true,
	"example.org":                  true,
	"example.net":                  true,
}

// fictional reports whether email is at one of fictionalDomains.
func fictional(email string) bool {
	_, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	return ok && fictionalDomains[domain]
}

// sheetHasJudgements reports whether path holds a sheet with any relevant or ai_relevant cell
// filled.
func sheetHasJudgements(path string) (bool, error) {
	sh, err := readSheetFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return true, fmt.Errorf("%w: move it away or pass force=1", err)
	}
	for _, r := range sh.rows {
		if r.rank > 0 && (r.relevant >= 0 || r.ai >= 0) {
			return true, nil
		}
	}
	return false, nil
}

// runJudgeExport is make eval-judge: it runs the hand-written queries and projects against
// the development database as the product does and writes a blank judgement sheet. It
// writes nothing to the database and refuses a result of any account outside
// fictionalDomains, before writing the sheet.
func runJudgeExport(ctx context.Context, o options, getenv func(string) string, out io.Writer) error {
	devURL := getenv("DATABASE_URL")
	if err := checkTarget(devURL, getenv("APP_ENV")); err != nil {
		return err
	}
	if !o.force {
		filled, err := sheetHasJudgements(o.out)
		if err != nil {
			return err
		}
		if filled {
			return fmt.Errorf("%s already holds judgements: score it with make eval-judge-score, or pass force=1 to replace it", o.out)
		}
	}
	qs, ps, err := loadJudgeInputs()
	if err != nil {
		return err
	}
	ai, err := newAI(getenv)
	if err != nil {
		return err
	}
	venueMap, err := venueScoreMapFromEnv(getenv)
	if err != nil {
		return err
	}
	pool, err := postgres.NewPool(ctx, devURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	model, err := ai.Model(ctx)
	if err != nil {
		return fmt.Errorf("the AI service does not answer (run make ai-up): %w", err)
	}
	var viewer string
	if err := pool.QueryRow(ctx, `SELECT user_id::text FROM sample_profiles ORDER BY seq LIMIT 1`).Scan(&viewer); err != nil {
		return fmt.Errorf("the searches need a sample profile as the viewer (run make sample-data): %w", err)
	}

	var rows [][]string
	svc := profileusecase.New(profilepg.NewStore(pool), profileusecase.WithPeopleSearch(profileusecase.PeopleSearch{
		Searcher: profilepg.NewStore(pool), Limiter: noLimit{}, Embedder: aiEmbedder{ai: ai},
		Cache: &memoryVectors{kept: map[string][]float32{}}, Logger: slog.New(slog.DiscardHandler),
	}))
	var people []string
	for _, q := range qs {
		res, err := svc.SearchPeople(ctx, viewer, profileusecase.SearchInput{Q: ptr(q.Text), Page: 1})
		if err != nil {
			return fmt.Errorf("search %s: %w", q.ID, err)
		}
		if res.Mode != profiledomain.ResultHybrid {
			return fmt.Errorf("search %s: mode %s, want hybrid (is the AI service up?)", q.ID, res.Mode)
		}
		hits := res.Hits[:min(searchK, len(res.Hits))]
		if len(hits) == 0 {
			rows = append(rows, []string{kindSearch, q.ID, q.Lang, q.Text, "0", "", "(no results)", "", "0", "0", ""})
		}
		for i, h := range hits {
			label := h.FullName
			if h.Headline != nil && *h.Headline != "" {
				label += " — " + *h.Headline
			}
			rows = append(rows, []string{kindSearch, q.ID, q.Lang, q.Text, strconv.Itoa(i + 1), h.UserID, label, "", "", "", ""})
			people = append(people, h.UserID)
		}
	}
	if err := checkFictional(ctx, pool, people); err != nil {
		return err
	}

	sql, err := rankVenuesSQL()
	if err != nil {
		return err
	}
	for _, p := range ps {
		text := embeddingusecase.ProjectAbstractText(embeddingdomain.ProjectSource{Title: p.Title, Abstract: p.Abstract})
		doc, err := ai.EmbedDocument(ctx, text, embeddingdomain.MaxChunks)
		if err != nil {
			return fmt.Errorf("embed project %s: %w", p.ID, err)
		}
		venues, err := rankVenueRows(ctx, pool, sql, vectorText(doc.Vector), doc.Model, venueJK)
		if err != nil {
			return fmt.Errorf("rank venues for %s: %w", p.ID, err)
		}
		if len(venues) == 0 {
			rows = append(rows, []string{kindVenue, p.ID, "", p.Title, "0", "", "(no venue with a deadline ahead)", "", "0", "0", ""})
		}
		for i, v := range venues {
			rows = append(rows, []string{kindVenue, p.ID, "", p.Title, strconv.Itoa(i + 1), v.id, v.label(),
				strconv.Itoa(venueMap.Score(v.cosine)), "", "", ""})
		}
	}

	var b bytes.Buffer
	fmt.Fprintf(&b, "# ResearchSphere judgement sheet (slice 28, docs/evaluation.md). Fill every relevant cell with 1 (relevant) or 0 (not), or only those of the lists marked human_sample, then run make eval-judge-score. ai_relevant is the AI judge's (make eval-judge-ai), never a person's.\n")
	fmt.Fprintf(&b, "%s%s%s%s\n", rubricPrefix, rubricSearchDef, rubricVenueSep, rubricVenueDef)
	fmt.Fprintf(&b, "%s%s exported from %s, commit %s, model %s. Only fictional accounts.\n",
		exportedPrefix, time.Now().UTC().Format("2006-01-02"), describeTarget(devURL), shortCommit(o.commit), model)
	w := csv.NewWriter(&b)
	if err := w.Write(judgeColumns); err != nil {
		return err
	}
	if err := w.WriteAll(rows); err != nil {
		return err
	}
	if err := os.WriteFile(o.out, b.Bytes(), 0o644); err != nil { //nolint:gosec // a document in the repository
		return err
	}
	nSearch, nVenue := 0, 0
	for _, r := range rows {
		if r[0] == kindSearch {
			nSearch++
		} else {
			nVenue++
		}
	}
	fmt.Fprintf(out, "Wrote %s: %d search results for %d queries and %d venues for %d projects, to judge by hand.\n", o.out, nSearch, len(qs), nVenue, len(ps))
	return nil
}

func shortCommit(c string) string {
	if len(c) > 12 {
		return c[:12]
	}
	if c == "" {
		return "unknown"
	}
	return c
}

// checkFictional refuses when any of ids belongs to an account outside fictionalDomains,
// naming only how many (never who).
func checkFictional(ctx context.Context, pool *pgxpool.Pool, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := pool.Query(ctx, `SELECT email FROM users WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return fmt.Errorf("read the result accounts: %w", err)
	}
	emails, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read the result accounts: %w", err)
	}
	others := 0
	for _, e := range emails {
		if !fictional(e) {
			others++
		}
	}
	if others > 0 {
		return fmt.Errorf("refusing to write the sheet: %d of the accounts in the search results are not at a fictional domain (%s); the sheet is committed, so it may hold only fictional people. Nothing was written",
			others, strings.Join(sortedKeys(fictionalDomains), ", "))
	}
	return nil
}

// rankedVenue is one venue of RankProjectVenues with what the sheet shows of it.
type rankedVenue struct {
	id, name string
	short    *string
	deadline *time.Time
	cosine   float64
}

func (v rankedVenue) label() string {
	s := v.name
	if v.short != nil && *v.short != "" {
		s += " (" + *v.short + ")"
	}
	if v.deadline != nil {
		s += ", deadline " + v.deadline.UTC().Format("2006-01-02")
	}
	return s
}

// rankVenueRows ranks a database's venues for one vector as the endpoint does, under the
// endpoint's settings (sql is rankVenuesSQL).
func rankVenueRows(ctx context.Context, pool *pgxpool.Pool, sql, vector, model string, k int) ([]rankedVenue, error) {
	var out []rankedVenue
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := recommendationpg.SetupRanking(ctx, sqlcgen.New(tx)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, sql, vector, model, false, k)
		if err != nil {
			return err
		}
		for rows.Next() {
			var v rankedVenue
			var typ, link, kind string
			var tz *string
			if err := rows.Scan(&v.id, &v.cosine, &v.name, &v.short, &typ, &tz, &v.deadline, &link, &kind); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

// runJudgeScore is make eval-judge-score: it reads a sheet and reports the judged precision,
// by a person and by the AI judge apart, and their agreement; with -write it updates the
// judged block of docs/evaluation.md, and with -results-dir the judged field of the newest
// results file.
func runJudgeScore(o options, out io.Writer) error {
	sh, err := readSheetFile(o.judgements)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w (make eval-judge exports a sheet)", err)
	}
	if err != nil {
		return err
	}
	j, err := scoreSheet(sh)
	if err != nil {
		return fmt.Errorf("%s: %w", o.judgements, err)
	}
	text := renderJudged(j)
	fmt.Fprint(out, text)
	if o.write != "" {
		if err := writeBlocks(o.write, map[string]string{blockJudged: text}); err != nil {
			return err
		}
		fmt.Fprintf(out, "\nWrote the judged block of %s.\n", o.write)
	}
	if o.resultsDir != "" {
		path, err := latestResults(o.resultsDir)
		if err != nil || path == "" {
			return err
		}
		r, err := readResults(path)
		if err != nil {
			return err
		}
		r.Judged = &j
		if err := writeResults(path, r); err != nil {
			return err
		}
		fmt.Fprintf(out, "Added the judged numbers to %s.\n", path)
	}
	return nil
}
