package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Results is one run of make eval (slice 28): what docs/evaluation/results-<date>.json and
// docs/evaluation/baseline.json hold. Every quality metric is a fraction in 0..1; every time
// is in milliseconds. Bump resultsSchema when a field changes meaning.
type Results struct {
	Schema  int       `json:"schema"`
	RunAt   time.Time `json:"run_at"`
	Commit  string    `json:"commit"`
	Dirty   bool      `json:"dirty"`
	Model   string    `json:"model"`
	Seeds   Seeds     `json:"seeds"`
	Dataset Dataset   `json:"dataset"`
	// ScoreMaps are the AI-2.2 maps the run scored with (people, project, venue).
	ScoreMaps map[string]ScoreMapValues `json:"score_maps"`

	People   *PeopleQuality  `json:"people,omitempty"`
	Projects *ProjectQuality `json:"projects,omitempty"`
	Search   *SearchQuality  `json:"search,omitempty"`
	Venues   *VenueQuality   `json:"venues,omitempty"`
	// Speed holds the NFR-1 timings by key (speedKeys).
	Speed map[string]Timing `json:"speed,omitempty"`
	// Compile is NFR-3 when it ran; CompileStatus says "ran", "no image" or "failed".
	Compile       *CompileTiming `json:"compile,omitempty"`
	CompileStatus string         `json:"compile_status,omitempty"`
	// Judged holds what judgements.csv has judged whole, by a person and by the AI judge,
	// kept apart. Never part of the regression check.
	Judged *Judged `json:"judged,omitempty"`

	Regression *Regression `json:"regression,omitempty"`
}

// resultsSchema is the version of the Results layout.
const resultsSchema = 1

// dataSeed is the seed cmd/seedsample makes the sample data with (slice 16).
const dataSeed = 16

// Seeds are the fixed seeds of a run.
type Seeds struct {
	Data  uint64 `json:"data"`
	Draws uint64 `json:"draws"`
}

// Dataset is the size of what was measured. Two runs are comparable only when the fields
// compared by sameDataset agree.
type Dataset struct {
	Profiles                 int `json:"profiles"`
	ProfilesTuning           int `json:"profiles_tuning"`
	ProfilesTest             int `json:"profiles_test"`
	Clusters                 int `json:"clusters"`
	ProjectsTuning           int `json:"projects_tuning"`
	ProjectsTest             int `json:"projects_test"`
	TestProjectsWithAbstract int `json:"test_projects_with_abstract"`
	SampleVenues             int `json:"sample_venues"`
	LiveSampleVenues         int `json:"live_sample_venues"`
	SearchQueries            int `json:"search_queries"`
}

// sameDataset reports how a and b differ, or "" when they are comparable. The live sample
// venues are not compared: their deadlines are drawn relative to the day of the run.
func sameDataset(a, b Dataset) string {
	var diffs []string
	add := func(name string, x, y int) {
		if x != y {
			diffs = append(diffs, fmt.Sprintf("%s %d against %d", name, x, y))
		}
	}
	add("profiles", a.Profiles, b.Profiles)
	add("test profiles", a.ProfilesTest, b.ProfilesTest)
	add("test projects", a.ProjectsTest, b.ProjectsTest)
	add("test projects with an abstract", a.TestProjectsWithAbstract, b.TestProjectsWithAbstract)
	add("sample venues", a.SampleVenues, b.SampleVenues)
	add("search queries", a.SearchQueries, b.SearchQueries)
	return strings.Join(diffs, ", ")
}

// ScoreMapValues is one AI-2.2 score map.
type ScoreMapValues struct {
	Slope     float64 `json:"slope"`
	Intercept float64 `json:"intercept"`
}

// RuleResult is the mean over the queries of one relevance rule (evalResult).
type RuleResult struct {
	Queries        int     `json:"queries"`
	Skipped        int     `json:"skipped,omitempty"`
	MeanRelevant   float64 `json:"mean_relevant"`
	RecallCapped   float64 `json:"recall_at_10_capped"`
	Precision      float64 `json:"precision_at_10"`
	RecallStandard float64 `json:"recall_at_10_standard"`
}

func (r evalResult) rule() RuleResult {
	return RuleResult{Queries: r.queries, Skipped: r.skipped, MeanRelevant: r.meanRelevant,
		RecallCapped: r.capped, Precision: r.precision, RecallStandard: r.standard}
}

// ScoreStats is one line of a score distribution table.
type ScoreStats struct {
	Name  string  `json:"name"`
	Pairs int     `json:"pairs"`
	Mean  float64 `json:"mean"`
	P10   int     `json:"p10"`
	P25   int     `json:"p25"`
	P50   int     `json:"p50"`
	P75   int     `json:"p75"`
	P90   int     `json:"p90"`
}

// scoreStatsOf is the count, mean and nearest-rank percentiles of scores.
func scoreStatsOf(name string, scores []int) ScoreStats {
	st := ScoreStats{Name: name, Pairs: len(scores)}
	if len(scores) == 0 {
		return st
	}
	sorted := slices.Clone(scores)
	slices.Sort(sorted)
	sum := 0
	for _, v := range sorted {
		sum += v
	}
	pct := func(p int) int {
		i := (p*len(sorted)+99)/100 - 1
		return sorted[min(max(i, 0), len(sorted)-1)]
	}
	st.Mean = float64(sum) / float64(len(sorted))
	st.P10, st.P25, st.P50, st.P75, st.P90 = pct(10), pct(25), pct(50), pct(75), pct(90)
	return st
}

// row is the Markdown table line of st.
func (st ScoreStats) row() string {
	if st.Pairs == 0 {
		return fmt.Sprintf("| %s | 0 | | | | | | |", st.Name)
	}
	return fmt.Sprintf("| %s | %d | %.1f | %d | %d | %d | %d | %d |", st.Name, st.Pairs, st.Mean, st.P10, st.P25, st.P50, st.P75, st.P90)
}

const scoreTableHead = "| Score of | Pairs | Mean | p10 | p25 | p50 | p75 | p90 |\n| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n"

// PeopleQuality is NFR-6 collaborator matching (evaluate).
type PeopleQuality struct {
	Queries       int          `json:"queries"`
	Candidates    int          `json:"candidates"`
	Same          RuleResult   `json:"same_main_cluster"`
	Related       RuleResult   `json:"shared_cluster"`
	Misses        int          `json:"misses"`
	RelatedMisses int          `json:"related_misses"`
	Scores        []ScoreStats `json:"scores"`
}

// ProjectQuality is project matching in both directions (evaluateProjects).
type ProjectQuality struct {
	OpenProjects     int          `json:"open_projects"`
	ToProjectSame    RuleResult   `json:"profile_to_project_same"`
	ToProjectRelated RuleResult   `json:"profile_to_project_related"`
	ToProfileSame    RuleResult   `json:"project_to_profile_same"`
	ToProfileRelated RuleResult   `json:"project_to_profile_related"`
	Scores           []ScoreStats `json:"scores"`
}

// SearchQueryResult is one AI-5.2 query's precision@10.
type SearchQueryResult struct {
	Cluster        string  `json:"cluster"`
	Lang           string  `json:"lang"`
	Text           string  `json:"text"`
	Hybrid         float64 `json:"hybrid"`
	Keyword        float64 `json:"keyword"`
	KeywordResults int     `json:"keyword_results"`
	Meaning        float64 `json:"meaning"`
}

// SearchSummary is the mean precision@10 of a group of queries.
type SearchSummary struct {
	Queries int     `json:"queries"`
	Hybrid  float64 `json:"hybrid"`
	Keyword float64 `json:"keyword"`
	Meaning float64 `json:"meaning"`
}

// SearchQuality is AI-5.2 (evaluateSearch): per query, and by language ("en", "bn", "all").
type SearchQuality struct {
	Candidates int                      `json:"candidates"`
	PerQuery   []SearchQueryResult      `json:"per_query"`
	ByLang     map[string]SearchSummary `json:"by_lang"`
}

// searchLangs is the order the languages are reported in.
var searchLangs = []string{"en", "bn", "all"}

// VenueQuality is NFR-6 venue top-5 accuracy (evaluateVenues).
type VenueQuality struct {
	Queries    int          `json:"queries"`
	Hits       int          `json:"hits"`
	Accuracy   float64      `json:"top5_accuracy"`
	WilsonLow  float64      `json:"wilson_low"`
	WilsonHigh float64      `json:"wilson_high"`
	Precision  float64      `json:"precision_at_5"`
	Chance     float64      `json:"chance_top5_accuracy"`
	Skipped    int          `json:"skipped,omitempty"`
	Fewer      int          `json:"fewer_than_5,omitempty"`
	Scores     []ScoreStats `json:"scores"`
}

// Timing is one NFR-1 benchmark, in milliseconds.
type Timing struct {
	Calls int     `json:"calls"`
	P50   float64 `json:"p50_ms"`
	P95   float64 `json:"p95_ms"`
	Max   float64 `json:"max_ms"`
}

// timingOf summarises sorted times.
func timingOf(sorted []time.Duration) Timing {
	if len(sorted) == 0 {
		return Timing{}
	}
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	return Timing{Calls: len(sorted), P50: ms(percentile(sorted, 50)), P95: ms(percentile(sorted, 95)), Max: ms(sorted[len(sorted)-1])}
}

// speedKeys are the NFR-1 timings in report order, with their names.
var speedKeys = []struct{ key, name string }{
	{"people", "People recommendations"},
	{"profile_to_project", "Project recommendations (profile -> project)"},
	{"project_to_profile", "Recommended researchers (project -> profile)"},
	{"venues", "Venue recommendations"},
	{"search_cold", "Researcher search, cold query vector"},
	{"search_cached", "Researcher search, cached query vector"},
}

// nfr1Target is NFR-1's limit for the p95 of every timing; nfr3Target is NFR-3's for a
// 10-page compile.
const (
	nfr1Target = 2 * time.Second
	nfr3Target = 20 * time.Second
)

// CompileTiming is the NFR-3 benchmark (compile/cmd/bench -json).
type CompileTiming struct {
	Pages int     `json:"pages"`
	Runs  int     `json:"runs"`
	P50   float64 `json:"p50_s"`
	Max   float64 `json:"max_s"`
}

// Judged is the judged precision of judgements.csv (judge-score), kept apart by who judged
// it. Search and Venues are a person's judgements only (the relevant column), over the
// HumanLists lists a person judged whole; AI holds the AI judge's (ai_relevant), never a
// human number. None of it is part of the regression check.
type Judged struct {
	SheetDate    string                 `json:"sheet_date"`
	TotalLists   int                    `json:"total_lists,omitempty"`
	HumanLists   int                    `json:"human_lists,omitempty"`
	HumanSample  bool                   `json:"human_sample,omitempty"`        // human_sample marks the lists to judge
	HumanPartial int                    `json:"human_partial_lists,omitempty"` // judged in part by a person, left out
	Search       map[string]JudgedScore `json:"search,omitempty"`              // by language: en, bn, all
	Venues       *JudgedScore           `json:"venues,omitempty"`
	AI           *AIJudged              `json:"ai,omitempty"`
	Agreement    *Agreement             `json:"agreement,omitempty"`
}

// AIJudged is the precision the AI judge gives (make eval-judge-ai): AI-judged, not human.
type AIJudged struct {
	By      string                 `json:"by"` // date, provider, model and temperature
	Lists   int                    `json:"lists"`
	Partial int                    `json:"partial_lists,omitempty"`
	Search  map[string]JudgedScore `json:"search,omitempty"`
	Venues  *JudgedScore           `json:"venues,omitempty"`
}

// Agreement compares a person and the AI judge on the results both judged.
type Agreement struct {
	Results       int      `json:"results"`
	Observed      float64  `json:"observed"`
	Kappa         *float64 `json:"kappa,omitempty"` // Cohen's kappa; absent when undefined
	HumanRelevant float64  `json:"human_relevant"`
	AIRelevant    float64  `json:"ai_relevant"`
}

// JudgedScore is the mean precision of a group of judged lists.
type JudgedScore struct {
	Lists     int     `json:"lists"`
	Precision float64 `json:"precision"`
	K         int     `json:"k"`
}

// Regression is the outcome of the regression check.
type Regression struct {
	Baseline  string   `json:"baseline"` // the baseline's run time, or "" when none
	Tolerance float64  `json:"tolerance"`
	Failures  []string `json:"failures"`
	Notes     []string `json:"notes,omitempty"`
}

// qualityMetrics flattens every quality metric the regression check compares, by a stable
// key. Reference values (keyword search, chance level, standard recall) are left out: a
// drop in them is not a regression of the product.
func (r Results) qualityMetrics() map[string]float64 {
	m := map[string]float64{}
	if p := r.People; p != nil {
		m["people.same.recall_at_10_capped"] = p.Same.RecallCapped
		m["people.same.precision_at_10"] = p.Same.Precision
		m["people.related.recall_at_10_capped"] = p.Related.RecallCapped
		m["people.related.precision_at_10"] = p.Related.Precision
	}
	if p := r.Projects; p != nil {
		m["projects.profile_to_project.recall_at_10_capped"] = p.ToProjectSame.RecallCapped
		m["projects.profile_to_project.precision_at_10"] = p.ToProjectSame.Precision
		m["projects.project_to_profile.recall_at_10_capped"] = p.ToProfileSame.RecallCapped
		m["projects.project_to_profile.precision_at_10"] = p.ToProfileSame.Precision
	}
	if s := r.Search; s != nil {
		for _, lang := range searchLangs {
			if v, ok := s.ByLang[lang]; ok {
				m["search."+lang+".hybrid_precision_at_10"] = v.Hybrid
			}
		}
	}
	if v := r.Venues; v != nil {
		m["venues.top5_accuracy"] = v.Accuracy
		m["venues.precision_at_5"] = v.Precision
	}
	return m
}

// sortedKeys returns m's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// readResults reads a results or baseline file.
func readResults(path string) (Results, error) {
	var r Results
	b, err := os.ReadFile(path) //nolint:gosec // a file of docs/evaluation the developer named
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("%s: %w", path, err)
	}
	if r.Schema != resultsSchema {
		return r, fmt.Errorf("%s: schema %d, want %d", path, r.Schema, resultsSchema)
	}
	return r, nil
}

// writeResults writes r as indented JSON with a final newline.
func writeResults(path string, r Results) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // a folder of the repository
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644) //nolint:gosec // a document in the repository
}

// resultsPath is the file of a run on the day of at (UTC).
func resultsPath(dir string, at time.Time) string {
	return filepath.Join(dir, "results-"+at.UTC().Format("2006-01-02")+".json")
}

// latestResults is the newest results-<date>.json in dir, or "" when there is none.
func latestResults(dir string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(dir, "results-*.json"))
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "", nil
	}
	sort.Strings(matches) // the date in the name sorts as text
	return matches[len(matches)-1], nil
}
