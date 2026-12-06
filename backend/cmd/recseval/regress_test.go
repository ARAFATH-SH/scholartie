package main

import (
	"strings"
	"testing"
	"time"
)

// fixtureResults is a complete, passing run.
func fixtureResults() Results {
	return Results{
		Schema: resultsSchema, RunAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC), Commit: "0123456789abcdef", Model: "e5@rev",
		Seeds:   Seeds{Data: dataSeed, Draws: defaultSeed},
		Dataset: Dataset{Profiles: 10000, ProfilesTuning: 8012, ProfilesTest: 1988, Clusters: 20, ProjectsTuning: 778, ProjectsTest: 222, TestProjectsWithAbstract: 107, SampleVenues: 200, LiveSampleVenues: 161, SearchQueries: 40},
		People: &PeopleQuality{Queries: 1988, Candidates: 9999,
			Same:    RuleResult{Queries: 1988, MeanRelevant: 500.2, RecallCapped: 0.9585, Precision: 0.9585, RecallStandard: 0.0192},
			Related: RuleResult{Queries: 1988, MeanRelevant: 847, RecallCapped: 0.9863, Precision: 0.9863, RecallStandard: 0.0129},
			Misses:  825, RelatedMisses: 552},
		Projects: &ProjectQuality{
			ToProjectSame: RuleResult{RecallCapped: 0.9552, Precision: 0.9552}, ToProjectRelated: RuleResult{RecallCapped: 0.9885, Precision: 0.9885},
			ToProfileSame: RuleResult{RecallCapped: 0.9995, Precision: 0.9995}, ToProfileRelated: RuleResult{RecallCapped: 0.9995, Precision: 0.9995}},
		Search: &SearchQuality{Candidates: 1988, ByLang: map[string]SearchSummary{
			"en": {Queries: 20, Hybrid: 0.92}, "bn": {Queries: 20, Hybrid: 0.655}, "all": {Queries: 40, Hybrid: 0.7875}}},
		Venues: &VenueQuality{Queries: 107, Hits: 107, Accuracy: 1, WilsonLow: 0.965, WilsonHigh: 1, Precision: 0.957, Chance: 0.227},
		Speed: map[string]Timing{
			"people": {Calls: 200, P50: 2.2, P95: 2.6, Max: 3.1}, "profile_to_project": {Calls: 200, P50: 12.5, P95: 19.3, Max: 26.6},
			"project_to_profile": {Calls: 200, P50: 3.5, P95: 5.3, Max: 6.2}, "venues": {Calls: 200, P50: 6.2, P95: 7.1, Max: 8.2},
			"search_cold": {Calls: 200, P50: 52, P95: 63, Max: 72}, "search_cached": {Calls: 200, P50: 18, P95: 20.6, Max: 25.6},
		},
		CompileStatus: "ran", Compile: &CompileTiming{Pages: 10, Runs: 5, P50: 2.26, Max: 2.28},
	}
}

func TestCheckRegression(t *testing.T) {
	tests := []struct {
		name     string
		change   func(cur, base *Results)
		noBase   bool
		failures []string // substrings, one per expected failure
		note     string
	}{
		{name: "equal", change: func(_, _ *Results) {}},
		{name: "within tolerance", change: func(c, _ *Results) { c.People.Same.RecallCapped -= 0.019 }},
		{name: "exactly at the edge", change: func(c, _ *Results) { c.Search.ByLang["bn"] = SearchSummary{Queries: 20, Hybrid: 0.655 - 0.02} }},
		{name: "improved", change: func(c, _ *Results) { c.Venues.Precision = 1 }},
		{name: "below the tolerance", change: func(c, _ *Results) { c.People.Same.RecallCapped = 0.9384 },
			failures: []string{"people.same.recall_at_10_capped: 0.9384, more than 0.02 below the baseline 0.9585"}},
		{name: "two below", change: func(c, _ *Results) { c.Venues.Accuracy = 0.97; c.Projects.ToProfileSame.Precision = 0.5 },
			failures: []string{"projects.project_to_profile.precision_at_10", "venues.top5_accuracy"}},
		{name: "missing metric", change: func(c, _ *Results) { c.Search = nil },
			failures: []string{"search.all.hybrid_precision_at_10: in the baseline", "search.bn.", "search.en."}},
		{name: "other dataset", change: func(c, _ *Results) { c.Dataset.Profiles = 2000; c.People.Same.RecallCapped = 0.1 },
			failures: []string{"not comparable with the baseline (profiles 2000 against 10000)"}},
		{name: "live venues differ only", change: func(c, _ *Results) { c.Dataset.LiveSampleVenues = 150 }},
		{name: "NFR-1 p95 at 2 s", change: func(c, _ *Results) { c.Speed["venues"] = Timing{Calls: 200, P95: 2000} },
			failures: []string{"NFR-1: Venue recommendations p95 2000.00 ms"}},
		{name: "NFR-1 timing missing", change: func(c, _ *Results) { delete(c.Speed, "search_cold") },
			failures: []string{"NFR-1: Researcher search, cold query vector was not measured"}},
		{name: "NFR-3 slow", change: func(c, _ *Results) { c.Compile.Max = 20 }, failures: []string{"NFR-3: slowest 10-page compile 20.00 s"}},
		{name: "NFR-3 failed", change: func(c, _ *Results) { c.Compile, c.CompileStatus = nil, "failed" }, failures: []string{"NFR-3: the compile benchmark failed"}},
		{name: "NFR-3 no image", change: func(c, _ *Results) { c.Compile, c.CompileStatus = nil, "no image" }, note: "NFR-3 compile benchmark skipped"},
		{name: "other model", change: func(c, _ *Results) { c.Model = "e5@new" }, note: "the baseline was measured with e5@rev"},
		{name: "first run", noBase: true, change: func(c, _ *Results) { c.People.Same.RecallCapped = 0.1 }, note: "no baseline yet"},
		{name: "first run still checks targets", noBase: true, change: func(c, _ *Results) { c.Speed["people"] = Timing{Calls: 200, P95: 2500} },
			failures: []string{"NFR-1: People recommendations p95 2500.00 ms"}, note: "no baseline yet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cur, base := fixtureResults(), fixtureResults()
			tt.change(&cur, &base)
			var bp *Results
			if !tt.noBase {
				bp = &base
			}
			reg := checkRegression(cur, bp, defaultTolerance)
			if len(reg.Failures) != len(tt.failures) {
				t.Fatalf("failures %q, want %d matching %q", reg.Failures, len(tt.failures), tt.failures)
			}
			for i, want := range tt.failures {
				if !strings.Contains(reg.Failures[i], want) {
					t.Errorf("failure %d = %q, want it to contain %q", i, reg.Failures[i], want)
				}
			}
			if tt.note != "" && !strings.Contains(strings.Join(reg.Notes, "\n"), tt.note) {
				t.Errorf("notes %q, want %q", reg.Notes, tt.note)
			}
			if !tt.noBase && reg.Baseline != "2026-12-03 10:00 UTC" {
				t.Errorf("baseline = %q", reg.Baseline)
			}
		})
	}
}

// The regression check compares only product quality: reference numbers may move freely.
func TestQualityMetricsLeaveOutReferences(t *testing.T) {
	cur, base := fixtureResults(), fixtureResults()
	cur.People.Same.RecallStandard = 0
	cur.Venues.Chance = 0
	cur.Search.ByLang["all"] = SearchSummary{Queries: 40, Hybrid: 0.7875, Keyword: 0}
	base.Search.ByLang["all"] = SearchSummary{Queries: 40, Hybrid: 0.7875, Keyword: 0.5}
	if reg := checkRegression(cur, &base, defaultTolerance); len(reg.Failures) != 0 {
		t.Errorf("failures %q", reg.Failures)
	}
	if n := len(fixtureResults().qualityMetrics()); n != 13 {
		t.Errorf("%d quality metrics, want 13", n)
	}
}

func TestResultsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	r := fixtureResults()
	reg := checkRegression(r, nil, defaultTolerance)
	r.Regression = &reg
	path := resultsPath(dir, r.RunAt)
	if !strings.HasSuffix(path, "results-2026-12-03.json") {
		t.Errorf("path %s", path)
	}
	if err := writeResults(path, r); err != nil {
		t.Fatal(err)
	}
	got, err := readResults(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.People.Same.RecallCapped != 0.9585 || got.Speed["venues"].P95 != 7.1 || got.Compile.Max != 2.28 || got.Regression.Tolerance != defaultTolerance {
		t.Errorf("round trip lost values: %+v", got)
	}
	if latest, err := latestResults(dir); err != nil || latest != path {
		t.Errorf("latestResults = %q, %v", latest, err)
	}
	if base, err := readBaseline(dir); err != nil || base != nil {
		t.Errorf("readBaseline without a file = %v, %v", base, err)
	}
	r.Schema = 99
	if err := writeResults(path, r); err != nil {
		t.Fatal(err)
	}
	if _, err := readResults(path); err == nil {
		t.Error("another schema was accepted")
	}
}
