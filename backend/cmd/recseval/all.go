package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/postgres"
)

// errFailed is what all returns after writing its files when a target or the regression
// check failed, so make eval exits non-zero. The failures are in the summary already.
var errFailed = errors.New("make eval failed: see the summary above")

// allBenchCalls is how many calls each benchmark of make eval measures (bench-recs and
// bench-search default to the same).
const allBenchCalls = 200

// runAll is make eval (slice 28): every measurement in a fixed order with fixed seeds, then
// the summary, docs/evaluation/results-<date>.json, the generated blocks of
// docs/evaluation.md and the regression check against docs/evaluation/baseline.json.
func runAll(ctx context.Context, o options, getenv func(string) string, out io.Writer) error {
	devURL, testURL := getenv("DATABASE_URL"), getenv("TEST_DATABASE_URL")
	if err := checkTarget(devURL, getenv("APP_ENV")); err != nil {
		return err
	}
	if err := checkTestTarget(testURL); err != nil {
		return err
	}
	people, err := scoreMapFromEnv(getenv)
	if err != nil {
		return err
	}
	projectMap, err := projectScoreMapFromEnv(getenv)
	if err != nil {
		return err
	}
	venueMap, err := venueScoreMapFromEnv(getenv)
	if err != nil {
		return err
	}
	ai, err := newAI(getenv)
	if err != nil {
		return err
	}
	pool, err := postgres.NewPool(ctx, devURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := preflight(ctx, pool, ai, out); err != nil {
		return err
	}
	s, err := loadSamples(ctx, pool)
	if err != nil {
		return err
	}
	ps, err := loadProjectSamples(ctx, pool, s.model)
	if err != nil {
		return err
	}
	devRO, err := readOnlyPool(ctx, devURL)
	if err != nil {
		return err
	}
	defer devRO.Close()
	tst, err := readOnlyPool(ctx, testURL)
	if err != nil {
		return err
	}
	defer tst.Close()
	d, err := loadVenueData(ctx, devRO, tst)
	if err != nil {
		return err
	}
	d.devTarget, d.tstTarget = describeTarget(devURL), describeTarget(testURL)
	if d.model != s.model {
		return fmt.Errorf("the sample venues are embedded with %s and the sample profiles with %s: run make eval again after re-embedding", d.model, s.model)
	}
	qs, err := loadSearchQueries()
	if err != nil {
		return err
	}

	started := time.Now()
	r := Results{
		Schema: resultsSchema, RunAt: started.UTC().Truncate(time.Second), Commit: o.commit, Dirty: o.dirty, Model: s.model,
		Seeds: Seeds{Data: dataSeed, Draws: o.seed},
		Dataset: Dataset{
			Profiles: len(s.all), ProfilesTuning: len(s.ids("tuning")), ProfilesTest: len(s.ids("test")), Clusters: len(s.clusterSize),
			ProjectsTuning: d.perSplit["tuning"], ProjectsTest: d.perSplit["test"], TestProjectsWithAbstract: len(d.split("test")),
			SampleVenues: len(d.venues), LiveSampleVenues: d.liveCount(), SearchQueries: len(qs),
		},
		ScoreMaps: map[string]ScoreMapValues{
			"people":  {Slope: people.Slope, Intercept: people.Intercept},
			"project": {Slope: projectMap.Slope, Intercept: projectMap.Intercept},
			"venue":   {Slope: venueMap.Slope, Intercept: venueMap.Intercept},
		},
		Speed: map[string]Timing{},
	}
	step := func(n int, name string) {
		fmt.Fprintf(out, "\n=== %d/6 %s (%s) ===\n", n, name, time.Since(started).Round(time.Second))
	}

	step(1, "Collaborator matching, NFR-6 (make eval-recs)")
	pq, err := evaluate(ctx, pool, s, people, o.seed, out)
	if err != nil {
		return err
	}
	r.People = &pq

	step(2, "Project matching, AI-3.1 and AI-2.3 (make eval-recs)")
	prq, err := evaluateProjects(ctx, pool, s, ps, projectMap, o.seed, out)
	if err != nil {
		return err
	}
	r.Projects = &prq

	step(3, "Semantic search, AI-5.2 (make eval-search)")
	sq, err := evaluateSearch(ctx, pool, s, ai, out)
	if err != nil {
		return err
	}
	r.Search = &sq

	step(4, "Venue ranking, NFR-6 and AI-6 (make eval-venues)")
	var venueReport strings.Builder
	vq, err := evaluateVenues(ctx, tst, d, venueMap, o.seed, started, &venueReport)
	if err != nil {
		return err
	}
	fmt.Fprint(out, venueReport.String())
	r.Venues = &vq

	bo := o
	bo.queries = allBenchCalls
	step(5, "Recommendation speed, NFR-1 (make bench-recs)")
	if r.Speed["people"], err = bench(ctx, pool, s, people, bo, out); err != nil {
		return err
	}
	if r.Speed["profile_to_project"], r.Speed["project_to_profile"], err = benchProjects(ctx, pool, s, ps, people, projectMap, bo, out); err != nil {
		return err
	}
	if r.Speed["venues"], err = benchVenues(ctx, pool, people, venueMap, bo, out); err != nil {
		return err
	}

	step(6, "Search speed, NFR-1 (make bench-search)")
	if r.Speed["search_cold"], r.Speed["search_cached"], err = benchSearch(ctx, pool, s, ai, bo, out); err != nil {
		return err
	}

	if err := addCompile(&r, o); err != nil {
		return err
	}
	judgedNote, err := addJudged(&r, o.judgements)
	if err != nil {
		return err
	}
	base, err := readBaseline(o.resultsDir)
	if err != nil {
		return err
	}
	reg := checkRegression(r, base, o.tolerance)
	if judgedNote != "" {
		reg.Notes = append(reg.Notes, judgedNote)
	}
	r.Regression = &reg

	path := resultsPath(o.resultsDir, r.RunAt)
	if err := writeResults(path, r); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nWrote %s.\n", path)
	if o.write != "" {
		blocks := renderBlocks(r, base, venueReport.String())
		if r.Judged != nil {
			blocks[blockJudged] = renderJudged(*r.Judged)
		}
		if err := writeBlocks(o.write, blocks); err != nil {
			return err
		}
		fmt.Fprintf(out, "Wrote the generated blocks of %s.\n", o.write)
	}
	targets := targetFailures(r)
	if o.baseline {
		if len(targets) > 0 {
			fmt.Fprintln(out, "Not kept as the baseline: a target failed.")
		} else {
			b := r
			b.Regression = nil
			if err := writeResults(baselinePath(o.resultsDir), b); err != nil {
				return err
			}
			fmt.Fprintf(out, "Kept this run as the baseline: %s (review and commit it).\n", baselinePath(o.resultsDir))
		}
	}
	fmt.Fprintf(out, "\n=== Summary (%s in all) ===\n\n%s", time.Since(started).Round(time.Second), buildSummary(r, base))
	// A run kept as the new baseline is judged only by its targets.
	if len(targets) > 0 || (!o.baseline && len(reg.Failures) > 0) {
		return errFailed
	}
	return nil
}

func baselinePath(dir string) string { return filepath.Join(dir, "baseline.json") }

// readBaseline reads the baseline, or returns nil when there is none yet.
func readBaseline(dir string) (*Results, error) {
	b, err := readResults(baselinePath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// addCompile records the NFR-3 benchmark that make eval ran before this command
// (compile/cmd/bench -json), or why it did not run.
func addCompile(r *Results, o options) error {
	if o.compileResult == "" {
		r.CompileStatus = o.compileStatus
		if r.CompileStatus == "" {
			r.CompileStatus = "no image"
		}
		return nil
	}
	b, err := os.ReadFile(o.compileResult)
	if err != nil {
		return fmt.Errorf("read the compile benchmark's result: %w", err)
	}
	var c CompileTiming
	if err := json.Unmarshal(b, &c); err != nil {
		return fmt.Errorf("the compile benchmark's result: %w", err)
	}
	r.Compile, r.CompileStatus = &c, "ran"
	return nil
}

// addJudged adds what the judgement sheet has judged whole, by a person and by the AI judge;
// when nothing is, it returns a note saying why the judged numbers are not in the run.
func addJudged(r *Results, path string) (string, error) {
	if path == "" {
		return "", nil
	}
	sh, err := readSheetFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "no judgement sheet yet (make eval-judge exports one)", nil
	}
	if err != nil {
		return "", err
	}
	j, err := scoreSheet(sh)
	if errors.Is(err, errNothingJudged) {
		return fmt.Sprintf("the judgement sheet has %d results not yet judged by a person and no list judged by the AI judge, so the judged numbers are left out", sh.unjudged()), nil
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	r.Judged = &j
	return "", nil
}
