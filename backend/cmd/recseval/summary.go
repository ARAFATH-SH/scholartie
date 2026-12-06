package main

import (
	"fmt"
	"strings"
)

// summaryRow is one line of the make eval summary.
type summaryRow struct {
	area, metric string
	key          string // the qualityMetrics key compared with the baseline, or ""
	value        float64
	text         string // the value as shown when it is not a plain fraction
	target       string
	status       string // set for rows that are not compared with the baseline
}

// summaryRows lists what the summary shows of r, in a fixed order.
func summaryRows(r Results) []summaryRow {
	var rows []summaryRow
	add := func(area, metric, key string, v float64) {
		rows = append(rows, summaryRow{area: area, metric: metric, key: key, value: v})
	}
	ref := func(area, metric, text string) {
		rows = append(rows, summaryRow{area: area, metric: metric, text: text, status: "reference"})
	}
	if p := r.People; p != nil {
		const a = "Collaborator matching (NFR-6)"
		add(a, "Recall@10 capped, same main cluster", "people.same.recall_at_10_capped", p.Same.RecallCapped)
		add(a, "Precision@10, same main cluster", "people.same.precision_at_10", p.Same.Precision)
		ref(a, "Standard recall@10, same main cluster", fmt.Sprintf("%.4f", p.Same.RecallStandard))
		add(a, "Recall@10 capped, shared cluster", "people.related.recall_at_10_capped", p.Related.RecallCapped)
		add(a, "Precision@10, shared cluster", "people.related.precision_at_10", p.Related.Precision)
		ref(a, "Standard recall@10, shared cluster", fmt.Sprintf("%.4f", p.Related.RecallStandard))
	}
	if p := r.Projects; p != nil {
		const a = "Project matching (AI-3.1, AI-2.3)"
		add(a, "Profile -> project recall@10 capped", "projects.profile_to_project.recall_at_10_capped", p.ToProjectSame.RecallCapped)
		add(a, "Profile -> project precision@10", "projects.profile_to_project.precision_at_10", p.ToProjectSame.Precision)
		add(a, "Project -> profile recall@10 capped", "projects.project_to_profile.recall_at_10_capped", p.ToProfileSame.RecallCapped)
		add(a, "Project -> profile precision@10", "projects.project_to_profile.precision_at_10", p.ToProfileSame.Precision)
	}
	if s := r.Search; s != nil {
		const a = "Semantic search (AI-5.2)"
		for _, lang := range searchLangs {
			v, ok := s.ByLang[lang]
			if !ok {
				continue
			}
			add(a, fmt.Sprintf("Hybrid P@10, %s (%d queries)", lang, v.Queries), "search."+lang+".hybrid_precision_at_10", v.Hybrid)
		}
		if v, ok := s.ByLang["all"]; ok {
			ref(a, "Keyword-only P@10, all", fmt.Sprintf("%.4f", v.Keyword))
		}
	}
	if v := r.Venues; v != nil {
		const a = "Venue ranking (NFR-6, AI-6)"
		rows = append(rows, summaryRow{area: a, metric: "Top-5 accuracy (95% Wilson interval)", key: "venues.top5_accuracy",
			value: v.Accuracy, text: fmt.Sprintf("%.4f (%.3f to %.3f, n = %d)", v.Accuracy, v.WilsonLow, v.WilsonHigh, v.Queries)})
		add(a, "Precision@5", "venues.precision_at_5", v.Precision)
		ref(a, "Top-5 accuracy of 5 random open venues", fmt.Sprintf("%.4f", v.Chance))
	}
	limit := float64(nfr1Target.Milliseconds())
	for _, k := range speedKeys {
		t, ok := r.Speed[k.key]
		row := summaryRow{area: "Speed (NFR-1)", metric: k.name + " p95", target: "under 2 s"}
		switch {
		case !ok || t.Calls == 0:
			row.text, row.status = "not measured", "FAIL"
		case t.P95 >= limit:
			row.text, row.status = fmt.Sprintf("%.2f ms", t.P95), "FAIL"
		default:
			row.text, row.status = fmt.Sprintf("%.2f ms", t.P95), "met"
		}
		rows = append(rows, row)
	}
	compile := summaryRow{area: "Speed (NFR-3)", metric: "10-page compile, slowest run", target: "under 20 s"}
	switch {
	case r.CompileStatus == "ran" && r.Compile != nil:
		compile.text = fmt.Sprintf("%.2f s (p50 %.2f s, %d runs)", r.Compile.Max, r.Compile.P50, r.Compile.Runs)
		compile.status = map[bool]string{true: "met", false: "FAIL"}[r.Compile.Max < nfr3Target.Seconds()]
	case r.CompileStatus == "failed":
		compile.text, compile.status = "benchmark failed", "FAIL"
	default:
		compile.text, compile.status = "skipped (no compile image)", "skipped"
	}
	rows = append(rows, compile)
	if j := r.Judged; j != nil {
		human := "Human-judged (sheet of " + j.SheetDate + ")"
		for _, lang := range searchLangs {
			if v, ok := j.Search[lang]; ok {
				ref(human, fmt.Sprintf("Search P@%d, %s (%d queries)", v.K, lang, v.Lists), fmt.Sprintf("%.4f", v.Precision))
			}
		}
		if v := j.Venues; v != nil {
			ref(human, fmt.Sprintf("Venues P@%d (%d projects)", v.K, v.Lists), fmt.Sprintf("%.4f", v.Precision))
		}
		if a := j.AI; a != nil {
			area := "AI-judged, not human (sheet of " + j.SheetDate + ")"
			for _, lang := range searchLangs {
				if v, ok := a.Search[lang]; ok {
					ref(area, fmt.Sprintf("Search P@%d, %s (%d queries)", v.K, lang, v.Lists), fmt.Sprintf("%.4f", v.Precision))
				}
			}
			if v := a.Venues; v != nil {
				ref(area, fmt.Sprintf("Venues P@%d (%d projects)", v.K, v.Lists), fmt.Sprintf("%.4f", v.Precision))
			}
		}
		if g := j.Agreement; g != nil {
			kappa := "n/a"
			if g.Kappa != nil {
				kappa = fmt.Sprintf("%.4f", *g.Kappa)
			}
			ref("Human vs AI judge", fmt.Sprintf("Cohen's kappa (%d results)", g.Results), kappa)
		}
	}
	return rows
}

// buildSummary is the make eval summary table: every metric, its baseline and whether it
// passes, then the regression check's failures and notes.
func buildSummary(r Results, base *Results) string {
	var b strings.Builder
	tol := defaultTolerance
	if r.Regression != nil {
		tol = r.Regression.Tolerance
	}
	var was map[string]float64
	if base != nil {
		was = base.qualityMetrics()
	}
	comparable := base != nil && sameDataset(r.Dataset, base.Dataset) == ""
	b.WriteString("| Area | Metric | Value | Baseline | Target / tolerance | Status |\n| --- | --- | ---: | ---: | --- | --- |\n")
	for _, row := range summaryRows(r) {
		value := row.text
		if value == "" {
			value = fmt.Sprintf("%.4f", row.value)
		}
		baseline, target, status := "", row.target, row.status
		if row.key != "" {
			target = fmt.Sprintf("-%.2f", tol)
			v, ok := was[row.key]
			switch {
			case base == nil:
				status = "no baseline"
			case !comparable:
				baseline, status = fmt.Sprintf("%.4f", v), "not comparable"
			case !ok:
				status = "new"
			case row.value < v-tol-floatSlack:
				baseline, status = fmt.Sprintf("%.4f", v), "REGRESSED"
			default:
				baseline, status = fmt.Sprintf("%.4f", v), "ok"
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", row.area, row.metric, value, baseline, target, status)
	}
	if r.Regression != nil {
		if len(r.Regression.Failures) == 0 {
			b.WriteString("\nResult: PASS.\n")
		} else {
			b.WriteString("\nResult: FAIL.\n")
			for _, f := range r.Regression.Failures {
				fmt.Fprintf(&b, "- %s\n", f)
			}
		}
		for _, n := range r.Regression.Notes {
			fmt.Fprintf(&b, "\nNote: %s.\n", n)
		}
	}
	return b.String()
}

// runHeader is the line under each generated block's heading: when, what and on which data.
func runHeader(r Results) string {
	commit := r.Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	if commit == "" {
		commit = "unknown"
	}
	if r.Dirty {
		commit += " (with uncommitted changes)"
	}
	d := r.Dataset
	return fmt.Sprintf("Run %s, commit %s, model `%s`, seeds %d (data) and %d (draws). Data: %d sample profiles (%d tuning, %d test) in %d clusters, %d tuning and %d test sample projects (%d test projects with an abstract), %d sample venues (%d with a deadline ahead), %d search queries.",
		r.RunAt.UTC().Format("2006-01-02 15:04 UTC"), commit, r.Model, r.Seeds.Data, r.Seeds.Draws, d.Profiles, d.ProfilesTuning, d.ProfilesTest,
		d.Clusters, d.ProjectsTuning, d.ProjectsTest, d.TestProjectsWithAbstract, d.SampleVenues, d.LiveSampleVenues, d.SearchQueries)
}

// renderBlocks are the generated sections of docs/evaluation.md for r (venues is the
// eval-venues report, written by evaluateVenues).
func renderBlocks(r Results, base *Results, venues string) map[string]string {
	blocks := map[string]string{
		blockSummary: "**Latest `make eval`.** " + runHeader(r) + "\n\n" + buildSummary(r, base),
		blockSpeed:   renderSpeed(r),
	}
	if p := r.People; p != nil {
		blocks[blockPeople] = renderPeople(r, p)
	}
	if p := r.Projects; p != nil {
		blocks[blockProjects] = renderProjects(r, p)
	}
	if s := r.Search; s != nil {
		blocks[blockSearch] = renderSearch(r, s)
	}
	if venues != "" {
		blocks[blockVenues] = venues
	}
	return blocks
}

func renderPeople(r Results, p *PeopleQuality) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Results (%s, test split, %d queries, %d candidates):**\n\n", r.RunAt.UTC().Format("2006-01-02"), p.Queries, p.Candidates)
	b.WriteString("| Metric | Same main cluster (NFR-6, headline) | Shared main or second cluster |\n| --- | ---: | ---: |\n")
	fmt.Fprintf(&b, "| Mean \\|R(q)\\| | %.1f | %.1f |\n", p.Same.MeanRelevant, p.Related.MeanRelevant)
	fmt.Fprintf(&b, "| **Recall@10 (capped)** | **%.4f** | %.4f |\n", p.Same.RecallCapped, p.Related.RecallCapped)
	fmt.Fprintf(&b, "| Precision@10 | %.4f | %.4f |\n", p.Same.Precision, p.Related.Precision)
	fmt.Fprintf(&b, "| Standard recall@10 (ceiling ≈ 10 / \\|R(q)\\|) | %.4f | %.4f |\n", p.Same.RecallStandard, p.Related.RecallStandard)
	items := p.Queries * evalK
	share := 0.0
	if p.Misses > 0 {
		share = 100 * float64(p.RelatedMisses) / float64(p.Misses)
	}
	fmt.Fprintf(&b, "\nTop-10 items outside the query's main cluster: %d of %d; %d of them (%.1f%%) share the main or second cluster.\n\n",
		p.Misses, items, p.RelatedMisses, share)
	b.WriteString(scoreTableHead)
	for _, st := range p.Scores {
		b.WriteString(st.row() + "\n")
	}
	return b.String()
}

func renderProjects(r Results, p *ProjectQuality) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Results (%s):**\n\n", r.RunAt.UTC().Format("2006-01-02"))
	b.WriteString("| Metric | Profile -> project, same cluster | Profile -> project, main or second | Project -> profile, same cluster | Project -> profile, main or second |\n| --- | ---: | ---: | ---: | ---: |\n")
	cols := []RuleResult{p.ToProjectSame, p.ToProjectRelated, p.ToProfileSame, p.ToProfileRelated}
	row := func(name string, f func(RuleResult) string) {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", name, f(cols[0]), f(cols[1]), f(cols[2]), f(cols[3]))
	}
	row("Queries (test split)", func(x RuleResult) string { return fmt.Sprint(x.Queries) })
	row("Mean relevant candidates, \\|R\\|", func(x RuleResult) string { return fmt.Sprintf("%.1f", x.MeanRelevant) })
	row("Recall@10 (capped)", func(x RuleResult) string { return fmt.Sprintf("%.4f", x.RecallCapped) })
	row("Precision@10", func(x RuleResult) string { return fmt.Sprintf("%.4f", x.Precision) })
	row("Standard recall@10", func(x RuleResult) string { return fmt.Sprintf("%.4f", x.RecallStandard) })
	b.WriteString("\n" + strings.Replace(scoreTableHead, "Score of", "Score of (project map)", 1))
	for _, st := range p.Scores {
		b.WriteString(st.row() + "\n")
	}
	return b.String()
}

func renderSearch(r Results, s *SearchQuality) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Results (%s), per query** (candidates: the %d TEST split sample profiles):\n\n", r.RunAt.UTC().Format("2006-01-02"), s.Candidates)
	b.WriteString("| Cluster | Lang | Query | Hybrid P@10 | Keyword P@10 (results) | Meaning only P@10 |\n| --- | --- | --- | ---: | ---: | ---: |\n")
	for _, q := range s.PerQuery {
		fmt.Fprintf(&b, "| %s | %s | %s | %.1f | %.1f (%d) | %.1f |\n", q.Cluster, q.Lang, q.Text, q.Hybrid, q.Keyword, q.KeywordResults, q.Meaning)
	}
	b.WriteString("\n**Summary:**\n\n| Queries | Hybrid P@10 | Keyword P@10 | Meaning only P@10 |\n| --- | ---: | ---: | ---: |\n")
	for _, lang := range searchLangs {
		if v, ok := s.ByLang[lang]; ok {
			fmt.Fprintf(&b, "| %s (%d) | %.3f | %.3f | %.3f |\n", lang, v.Queries, v.Hybrid, v.Keyword, v.Meaning)
		}
	}
	return b.String()
}

func renderSpeed(r Results) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Results (%s)**, every call the usecase's whole uncached work, one after another, after 10 warm-up calls (seed %d):\n\n", r.RunAt.UTC().Format("2006-01-02"), r.Seeds.Draws)
	b.WriteString("| Measured | Calls | p50 | p95 | max | NFR-1 (p95 under 2 s) |\n| --- | ---: | ---: | ---: | ---: | --- |\n")
	limit := float64(nfr1Target.Milliseconds())
	for _, k := range speedKeys {
		t, ok := r.Speed[k.key]
		if !ok || t.Calls == 0 {
			fmt.Fprintf(&b, "| %s | 0 | | | | not measured |\n", k.name)
			continue
		}
		fmt.Fprintf(&b, "| %s | %d | %.2f ms | %.2f ms | %.2f ms | %s |\n", k.name, t.Calls, t.P50, t.P95, t.Max,
			map[bool]string{true: "met", false: "NOT met"}[t.P95 < limit])
	}
	switch {
	case r.CompileStatus == "ran" && r.Compile != nil:
		fmt.Fprintf(&b, "\nNFR-3 (`compile/cmd/bench`, %d runs of the %d-page sample): p50 %.2f s, slowest %.2f s, target under 20 s: %s.\n",
			r.Compile.Runs, r.Compile.Pages, r.Compile.P50, r.Compile.Max, map[bool]string{true: "met", false: "NOT met"}[r.Compile.Max < nfr3Target.Seconds()])
	case r.CompileStatus == "failed":
		b.WriteString("\nNFR-3: the compile benchmark failed in this run.\n")
	default:
		b.WriteString("\nNFR-3: skipped in this run (no compile image).\n")
	}
	return b.String()
}
