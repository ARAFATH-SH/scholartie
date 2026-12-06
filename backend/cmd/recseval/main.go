// Command recseval measures collaborator recommendations (slice 17) on the sample data of
// slice 16, in the development database:
//
//   - calibrate (make calibrate-recs) fits the AI-2.2 score map on the TUNING split only and
//     prints its constants, which go into config (RECS_SCORE_* defaults); then checks it on
//     profile-project pairs of the tuning split and fits the project map
//     (RECS_PROJECT_SCORE_*, slice 19);
//   - eval (make eval-recs) measures NFR-6 on the held-out TEST split: precision@10 and
//     recall@10 against "relevant = same main cluster", for people and then for project
//     matching in both directions (AI-3.1, AI-2.3);
//   - bench (make bench-recs) measures NFR-1: the endpoint's work for 200 random sample users,
//     p50, p95 and max, and EXPLAIN ANALYZE of the ranking query; then the same for both
//     project matching endpoints;
//   - eval-search (make eval-search) measures AI-5.2 for hybrid researcher search (slice 18):
//     precision@10 of plain-language queries that share no word with their cluster, among
//     TEST split profiles, hybrid against keyword;
//   - bench-search (make bench-search) measures NFR-1 for hybrid search: p50, p95 and max
//     with a cold and a cached query vector, and EXPLAIN ANALYZE of the meaning query;
//   - calibrate-venues (make calibrate-venues) checks the project score map on project ->
//     venue pairs of the TUNING split and prints RECS_VENUE_SCORE_* (slice 25);
//   - eval-venues (make eval-venues) measures NFR-6 venue top-5 accuracy, its 95% Wilson
//     interval and precision@5 on the TEST split, and with -write puts them into
//     docs/evaluation.md. Both venue modes read the sample projects from the development
//     database and the sample venues from the TEST database (TEST_DATABASE_URL), which
//     `seedsample -test-venues` makes, in read-only sessions (venues.go);
//   - preflight and all (make eval, slice 28) check that the sample data is ready, then run
//     every measurement above but the calibrations in a fixed order, print one summary,
//     write docs/evaluation/results-<date>.json and the generated blocks of
//     docs/evaluation.md, and fail when a target is missed or a quality metric falls more
//     than the tolerance below docs/evaluation/baseline.json (all.go);
//   - judge-export (make eval-judge) writes a blank judgement sheet from hand-written
//     queries and projects run against the development data, and judge-score
//     (make eval-judge-score) reports the judged precision of a filled one, by a person and
//     by the AI judge apart, with their agreement (judge.go, judgement.go);
//   - judge-ai (make eval-judge-ai) marks whole lists for a person to judge (-sample) and has
//     the assistant's model fill the sheet's ai_relevant column, never relevant (judgeai.go).
//
// Definitions and results are in docs/evaluation.md. It reads DATABASE_URL and APP_ENV and
// refuses anything but a local development database (checkTarget). It only reads databases;
// it writes only the files under docs/ it is told to. The test split is never used to fit
// anything.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/aiclient"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/config"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/postgres"
	recommendationusecase "github.com/ARAFATH-SH/researchsphere/backend/internal/recommendation/usecase"
)

// defaultSeed draws the calibration queries and the benchmark users. Fixed, so a run can be
// repeated; slice 16 used 16 for the data.
const defaultSeed = 17

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "recseval:", err)
		stop()
		os.Exit(1)
	}
}

type options struct {
	mode    string
	seed    uint64
	queries int    // calibrate: tuning queries; bench: measured users
	write   string // eval-venues, all, judge-score: the evaluation document to write the results into

	// all (make eval, slice 28)
	resultsDir    string  // where results-<date>.json and baseline.json live
	commit        string  // the commit measured
	dirty         bool    // the working tree had uncommitted changes
	tolerance     float64 // how far below the baseline a quality metric may fall
	baseline      bool    // keep this run as the baseline when no target failed
	compileResult string  // the NFR-3 result of compile/cmd/bench -json, when it ran
	compileStatus string  // why it did not: "no image" or "failed"

	// judge-export, judge-score, all
	judgements string // the judgement sheet
	out        string // judge-export: where to write the sheet
	force      bool   // judge-export: replace a sheet that holds judgements; judge-ai: redraw the sample, re-judge with another model
	sample     int    // judge-ai: mark about this many rows, as whole lists, for a person to judge
	dryOne     bool   // judge-ai: judge only the first search list, print it, write nothing
}

const usage = "usage: recseval [flags] calibrate|eval|bench|eval-search|bench-search|calibrate-venues|eval-venues|preflight|all|judge-export|judge-score|judge-ai"

func parseFlags(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("recseval", flag.ContinueOnError)
	fs.Uint64Var(&o.seed, "seed", defaultSeed, "seed of the random draws (calibration queries, benchmark users)")
	fs.IntVar(&o.queries, "n", 0, "calibrate: tuning queries (default 2000); bench: users measured (default 200)")
	fs.StringVar(&o.write, "write", "", "eval-venues, all, judge-score: write the results into this Markdown file (docs/evaluation.md)")
	fs.StringVar(&o.resultsDir, "results-dir", "", "all: the folder of results-<date>.json and baseline.json (docs/evaluation); judge-score: add the judged numbers to its newest results file")
	fs.StringVar(&o.commit, "commit", "", "all: the commit measured")
	fs.BoolVar(&o.dirty, "dirty", false, "all: the working tree had uncommitted changes")
	fs.Float64Var(&o.tolerance, "tolerance", defaultTolerance, "all: how far (absolute) a quality metric may fall below the baseline")
	fs.BoolVar(&o.baseline, "baseline", false, "all: keep this run as the baseline when no target failed")
	fs.StringVar(&o.compileResult, "compile-result", "", "all: the JSON result of compile/cmd/bench -json")
	fs.StringVar(&o.compileStatus, "compile-status", "", `all: why the compile benchmark did not run: "no image" or "failed"`)
	fs.StringVar(&o.judgements, "judgements", "", "judge-score, judge-ai, all: the judgement sheet (docs/evaluation/judgements.csv)")
	fs.StringVar(&o.out, "out", "", "judge-export: where to write the sheet")
	fs.BoolVar(&o.force, "force", false, "judge-export: replace a sheet that holds judgements; judge-ai: draw a new sample, or clear ai_relevant filled by another model")
	fs.BoolVar(&o.dryOne, "dry-one", false, "judge-ai: judge only the first search list (q01), print the parsed result, write and count nothing")
	fs.IntVar(&o.sample, "sample", 0, "judge-ai: mark about this many rows, as whole lists drawn with -seed, for a person to judge")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() != 1 {
		return o, errors.New(usage)
	}
	o.mode = fs.Arg(0)
	switch o.mode {
	case "calibrate":
		if o.queries == 0 {
			o.queries = 2000
		}
	case "bench", "bench-search":
		if o.queries == 0 {
			o.queries = 200
		}
	case "eval":
		if o.queries != 0 {
			return o, errors.New("eval uses every test profile; -n does not apply")
		}
	case "eval-search":
		if o.queries != 0 {
			return o, errors.New("eval-search uses every evaluation query; -n does not apply")
		}
	case "calibrate-venues", "eval-venues":
		if o.queries != 0 {
			return o, fmt.Errorf("%s uses every sample project of its split; -n does not apply", o.mode)
		}
	case "preflight":
	case "all":
		if o.queries != 0 {
			return o, errors.New("all measures fixed sizes; -n does not apply")
		}
		if o.resultsDir == "" {
			return o, errors.New("all needs -results-dir (docs/evaluation)")
		}
		if o.tolerance < 0 || o.tolerance >= 1 {
			return o, errors.New("-tolerance must be 0 to below 1")
		}
		switch o.compileStatus {
		case "", "no image", "failed":
		default:
			return o, errors.New(`-compile-status must be "no image" or "failed"`)
		}
		if o.compileResult != "" && o.compileStatus != "" {
			return o, errors.New("-compile-result and -compile-status do not go together")
		}
	case "judge-export":
		if o.out == "" {
			return o, errors.New("judge-export needs -out (docs/evaluation/judgements.csv)")
		}
	case "judge-score":
		if o.judgements == "" {
			return o, errors.New("judge-score needs -judgements (docs/evaluation/judgements.csv)")
		}
	case "judge-ai":
		if o.judgements == "" {
			return o, errors.New("judge-ai needs -judgements (docs/evaluation/judgements.csv)")
		}
		if o.sample < 0 {
			return o, errors.New("-sample must be a positive number of rows")
		}
	default:
		return o, fmt.Errorf("unknown mode %q: %s", o.mode, usage)
	}
	if (o.sample != 0 || o.dryOne) && o.mode != "judge-ai" {
		return o, errors.New("-sample and -dry-one go with judge-ai only")
	}
	if o.sample != 0 && o.dryOne {
		return o, errors.New("-dry-one writes nothing, so it does not go with -sample")
	}
	if o.write != "" && o.mode != "eval-venues" && o.mode != "all" && o.mode != "judge-score" {
		return o, errors.New("-write goes with eval-venues, all and judge-score only")
	}
	if o.queries < 0 || o.queries > 10_000 {
		return o, errors.New("-n must be 1 to 10000")
	}
	return o, nil
}

func run(ctx context.Context, args []string, getenv func(string) string, out io.Writer) error {
	o, err := parseFlags(args)
	if err != nil {
		return err
	}
	switch o.mode {
	case "calibrate-venues", "eval-venues":
		return runVenueModes(ctx, o, getenv, out)
	case "all":
		return runAll(ctx, o, getenv, out)
	case "judge-export":
		return runJudgeExport(ctx, o, getenv, out)
	case "judge-score":
		return runJudgeScore(o, out)
	case "judge-ai":
		return runJudgeAI(ctx, o, getenv, out, clock{now: time.Now, sleep: realSleep})
	}
	databaseURL := getenv("DATABASE_URL")
	if err := checkTarget(databaseURL, getenv("APP_ENV")); err != nil {
		return err
	}
	pool, err := postgres.NewPool(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if o.mode == "preflight" {
		var ai aiclient.Embedder
		if c, err := newAI(getenv); err == nil {
			ai = c
		}
		return preflight(ctx, pool, ai, out)
	}
	s, err := loadSamples(ctx, pool)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Sample data in %s: %d embedded sample profiles (%d tuning, %d test) in %d clusters, model %s.\n",
		describeTarget(databaseURL), len(s.all), len(s.ids("tuning")), len(s.ids("test")), len(s.clusterSize), s.model)

	switch o.mode {
	case "calibrate":
		if err := calibrate(ctx, pool, s, o, out); err != nil {
			return err
		}
		ps, err := loadProjectSamples(ctx, pool, s.model)
		if err != nil {
			return err
		}
		people, err := scoreMapFromEnv(getenv)
		if err != nil {
			return err
		}
		return calibrateProjects(ctx, pool, s, ps, people, o, out)
	case "eval-search", "bench-search":
		ai, err := newAI(getenv)
		if err != nil {
			return err
		}
		if o.mode == "eval-search" {
			_, err := evaluateSearch(ctx, pool, s, ai, out)
			return err
		}
		_, _, err = benchSearch(ctx, pool, s, ai, o, out)
		return err
	case "eval":
		cfg, err := scoreMapFromEnv(getenv)
		if err != nil {
			return err
		}
		if _, err := evaluate(ctx, pool, s, cfg, o.seed, out); err != nil {
			return err
		}
		pcfg, err := projectScoreMapFromEnv(getenv)
		if err != nil {
			return err
		}
		ps, err := loadProjectSamples(ctx, pool, s.model)
		if err != nil {
			return err
		}
		_, err = evaluateProjects(ctx, pool, s, ps, pcfg, o.seed, out)
		return err
	default:
		cfg, err := scoreMapFromEnv(getenv)
		if err != nil {
			return err
		}
		if _, err := bench(ctx, pool, s, cfg, o, out); err != nil {
			return err
		}
		pcfg, err := projectScoreMapFromEnv(getenv)
		if err != nil {
			return err
		}
		ps, err := loadProjectSamples(ctx, pool, s.model)
		if err != nil {
			return err
		}
		if _, _, err := benchProjects(ctx, pool, s, ps, cfg, pcfg, o, out); err != nil {
			return err
		}
		vcfg, err := venueScoreMapFromEnv(getenv)
		if err != nil {
			return err
		}
		_, err = benchVenues(ctx, pool, cfg, vcfg, o, out)
		return err
	}
}

// scoreMapFromEnv is the score map the API would use with these settings.
func scoreMapFromEnv(getenv func(string) string) (recommendationusecase.ScoreMap, error) {
	m := recommendationusecase.ScoreMap{Model: config.DefaultRecsScoreModel, Slope: config.DefaultRecsScoreSlope, Intercept: config.DefaultRecsScoreIntercept}
	if v := strings.TrimSpace(getenv("RECS_SCORE_MODEL")); v != "" {
		m.Model = v
	}
	for name, dst := range map[string]*float64{"RECS_SCORE_SLOPE": &m.Slope, "RECS_SCORE_INTERCEPT": &m.Intercept} {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			if _, err := fmt.Sscan(v, dst); err != nil {
				return m, fmt.Errorf("%s must be a number", name)
			}
		}
	}
	return m, m.Validate()
}

func describeTarget(databaseURL string) string {
	u, err := url.Parse(databaseURL)
	if err != nil {
		return "the database"
	}
	return fmt.Sprintf("database %s on %s", strings.TrimPrefix(u.Path, "/"), u.Host)
}

// checkTarget refuses anything but a local development database, as cmd/seedsample does:
// the sample data lives only there.
func checkTarget(databaseURL, appEnv string) error {
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	switch strings.ToLower(strings.TrimSpace(appEnv)) {
	case "development":
	case "production":
		return errors.New("refusing to run with APP_ENV=production")
	default:
		return errors.New("APP_ENV is not development: the measurements need the development sample data")
	}
	u, err := url.Parse(databaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is not a valid URL") // the error would repeat the password
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" {
		return errors.New("DATABASE_URL names no database")
	}
	if strings.HasSuffix(name, "_test") {
		return fmt.Errorf("refusing the test database %s", name)
	}
	if host := u.Hostname(); host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return fmt.Errorf("refusing the database on %s: only a local database is measured", host)
	}
	return nil
}
