package main

import (
	"strings"
	"testing"
)

// The summary shows every metric with its baseline, tolerance and status, the NFR-1 and
// NFR-3 targets, the human-judged numbers, then the verdict.
func TestBuildSummary(t *testing.T) {
	cur, base := fixtureResults(), fixtureResults()
	cur.People.Same.RecallCapped = 0.90
	cur.Speed["search_cold"] = Timing{Calls: 200, P95: 2100}
	cur.Compile, cur.CompileStatus = nil, "no image"
	cur.Judged = &Judged{SheetDate: "2026-12-03", Search: map[string]JudgedScore{"en": {Lists: 10, Precision: 0.61, K: 10}, "all": {Lists: 20, Precision: 0.5, K: 10}}, Venues: &JudgedScore{Lists: 10, Precision: 0.4, K: 5},
		AI:        &AIJudged{By: "2026-12-06 by Groq, model m", Lists: 30, Search: map[string]JudgedScore{"all": {Lists: 20, Precision: 0.55, K: 10}}},
		Agreement: &Agreement{Results: 50, Observed: 0.8, Kappa: func() *float64 { k := 0.6; return &k }()}}
	reg := checkRegression(cur, &base, defaultTolerance)
	cur.Regression = &reg
	got := buildSummary(cur, &base)
	for _, want := range []string{
		"| Area | Metric | Value | Baseline | Target / tolerance | Status |",
		"| Collaborator matching (NFR-6) | Recall@10 capped, same main cluster | 0.9000 | 0.9585 | -0.02 | REGRESSED |",
		"| Collaborator matching (NFR-6) | Precision@10, same main cluster | 0.9585 | 0.9585 | -0.02 | ok |",
		"| Collaborator matching (NFR-6) | Standard recall@10, same main cluster | 0.0192 |  |  | reference |",
		"| Project matching (AI-3.1, AI-2.3) | Project -> profile precision@10 | 0.9995 | 0.9995 | -0.02 | ok |",
		"| Semantic search (AI-5.2) | Hybrid P@10, bn (20 queries) | 0.6550 | 0.6550 | -0.02 | ok |",
		"| Venue ranking (NFR-6, AI-6) | Top-5 accuracy (95% Wilson interval) | 1.0000 (0.965 to 1.000, n = 107) | 1.0000 | -0.02 | ok |",
		"| Speed (NFR-1) | People recommendations p95 | 2.60 ms |  | under 2 s | met |",
		"| Speed (NFR-1) | Researcher search, cold query vector p95 | 2100.00 ms |  | under 2 s | FAIL |",
		"| Speed (NFR-3) | 10-page compile, slowest run | skipped (no compile image) |  | under 20 s | skipped |",
		"| Human-judged (sheet of 2026-12-03) | Search P@10, en (10 queries) | 0.6100 |  |  | reference |",
		"| Human-judged (sheet of 2026-12-03) | Venues P@5 (10 projects) | 0.4000 |  |  | reference |",
		"| AI-judged, not human (sheet of 2026-12-03) | Search P@10, all (20 queries) | 0.5500 |  |  | reference |",
		"| Human vs AI judge | Cohen's kappa (50 results) | 0.6000 |  |  | reference |",
		"Result: FAIL.",
		"- NFR-1: Researcher search, cold query vector p95 2100.00 ms",
		"- people.same.recall_at_10_capped: 0.9000",
		"Note: NFR-3 compile benchmark skipped",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("summary lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Human-judged (sheet of 2026-12-03) | Search P@10, bn") {
		t.Error("a language without judged lists is shown")
	}

	// Without a baseline every quality row says so; on other data none is compared.
	first := fixtureResults()
	r1 := checkRegression(first, nil, defaultTolerance)
	first.Regression = &r1
	if s := buildSummary(first, nil); !strings.Contains(s, "| 0.9585 |  | -0.02 | no baseline |") || !strings.Contains(s, "Result: PASS.") ||
		!strings.Contains(s, "| Speed (NFR-3) | 10-page compile, slowest run | 2.28 s (p50 2.26 s, 5 runs) |  | under 20 s | met |") {
		t.Errorf("first run summary:\n%s", s)
	}
	other := fixtureResults()
	other.Dataset.Profiles = 2000
	if s := buildSummary(other, &base); !strings.Contains(s, "| 0.9585 | 0.9585 | -0.02 | not comparable |") {
		t.Errorf("other data summary:\n%s", s)
	}
}

// The generated blocks carry the run's identity and every table the hand-written text refers to.
func TestRenderBlocks(t *testing.T) {
	r := fixtureResults()
	r.Dirty = true
	r.Search.PerQuery = []SearchQueryResult{{Cluster: "robotics", Lang: "en", Text: "machines that walk", Hybrid: 1, Meaning: 1}}
	r.People.Scores = []ScoreStats{scoreStatsOf("top10 same", []int{90, 95, 99})}
	blocks := renderBlocks(r, nil, "venue report\n")
	for name, want := range map[string]string{
		blockSummary:  "commit 0123456789ab (with uncommitted changes), model `e5@rev`, seeds 16 (data) and 17 (draws). Data: 10000 sample profiles (8012 tuning, 1988 test) in 20 clusters",
		blockPeople:   "| **Recall@10 (capped)** | **0.9585** | 0.9863 |",
		blockProjects: "| Recall@10 (capped) | 0.9552 | 0.9885 | 0.9995 | 0.9995 |",
		blockSearch:   "| robotics | en | machines that walk | 1.0 | 0.0 (0) | 1.0 |",
		blockVenues:   "venue report",
		blockSpeed:    "| Recommended researchers (project -> profile) | 200 | 3.50 ms | 5.30 ms | 6.20 ms | met |",
	} {
		if !strings.Contains(blocks[name], want) {
			t.Errorf("block %s lacks %q:\n%s", name, want, blocks[name])
		}
	}
	if !strings.Contains(blocks[blockPeople], "| top10 same | 3 | 94.7 | 90 | 90 | 95 | 99 | 99 |") ||
		!strings.Contains(blocks[blockPeople], "825 of 19880; 552 of them (66.9%)") {
		t.Errorf("people block:\n%s", blocks[blockPeople])
	}
	if !strings.Contains(blocks[blockSpeed], "NFR-3 (`compile/cmd/bench`, 5 runs of the 10-page sample): p50 2.26 s, slowest 2.28 s, target under 20 s: met.") {
		t.Errorf("speed block:\n%s", blocks[blockSpeed])
	}
	if _, ok := renderBlocks(Results{Speed: map[string]Timing{}}, nil, "")[blockVenues]; ok {
		t.Error("an empty venue report made a block")
	}
}
