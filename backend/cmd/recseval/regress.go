package main

import (
	"fmt"
	"math"
)

// defaultTolerance is how far below the baseline a quality metric may fall before make eval
// fails: an absolute 0.02 (two hits in a hundred top-10 items). docs/decisions.md, 2026-12-03.
const defaultTolerance = 0.02

// floatSlack absorbs rounding, so a metric exactly at baseline - tolerance passes.
const floatSlack = 1e-9

// targetFailures are the targets cur misses: an NFR-1 p95 of 2 s or more, a timing that was
// not measured, and NFR-3 when it ran (or failed). Timings are checked against their targets
// only, never against the baseline: they depend on the machine.
func targetFailures(cur Results) []string {
	var out []string
	limit := float64(nfr1Target.Milliseconds())
	for _, k := range speedKeys {
		t, ok := cur.Speed[k.key]
		switch {
		case !ok || t.Calls == 0:
			out = append(out, fmt.Sprintf("NFR-1: %s was not measured", k.name))
		case t.P95 >= limit:
			out = append(out, fmt.Sprintf("NFR-1: %s p95 %.2f ms, target under %.0f ms", k.name, t.P95, limit))
		}
	}
	switch cur.CompileStatus {
	case "ran":
		if cur.Compile == nil {
			out = append(out, "NFR-3: the compile benchmark ran but left no result")
		} else if cur.Compile.Max >= nfr3Target.Seconds() {
			out = append(out, fmt.Sprintf("NFR-3: slowest 10-page compile %.2f s, target under %.0f s", cur.Compile.Max, nfr3Target.Seconds()))
		}
	case "failed":
		out = append(out, "NFR-3: the compile benchmark failed (see its output above)")
	}
	return out
}

// checkRegression compares cur with the baseline (nil when there is none yet) and returns
// what fails make eval and notes that do not. A quality metric fails when it is more than tol
// below the baseline's or missing from cur; runs on other dataset sizes are not comparable
// and fail as such.
func checkRegression(cur Results, base *Results, tol float64) Regression {
	reg := Regression{Tolerance: tol, Failures: targetFailures(cur)}
	switch cur.CompileStatus {
	case "", "no image":
		reg.Notes = append(reg.Notes, "NFR-3 compile benchmark skipped: no compile image (make compile-image)")
	}
	if base == nil {
		reg.Notes = append(reg.Notes, "no baseline yet: run make eval baseline=1 to keep this run as the baseline")
		return reg
	}
	reg.Baseline = base.RunAt.UTC().Format("2006-01-02 15:04 UTC")
	if base.Model != cur.Model {
		reg.Notes = append(reg.Notes, fmt.Sprintf("the baseline was measured with %s, this run with %s", base.Model, cur.Model))
	}
	if diff := sameDataset(cur.Dataset, base.Dataset); diff != "" {
		reg.Failures = append(reg.Failures, fmt.Sprintf(
			"not comparable with the baseline (%s): rebuild with make sample-data n=10000 projects=1, or keep a new baseline with baseline=1", diff))
		return reg
	}
	now, was := cur.qualityMetrics(), base.qualityMetrics()
	for _, k := range sortedKeys(was) {
		v, ok := now[k]
		switch {
		case !ok:
			reg.Failures = append(reg.Failures, fmt.Sprintf("%s: in the baseline (%.4f) but not measured", k, was[k]))
		case math.IsNaN(v) || v < was[k]-tol-floatSlack:
			reg.Failures = append(reg.Failures, fmt.Sprintf("%s: %.4f, more than %.2f below the baseline %.4f", k, v, tol, was[k]))
		}
	}
	return reg
}
