package main

import (
	"errors"
	"strings"
	"testing"
)

// Each missing piece of the sample data names the command that makes it.
func TestPreflightProblems(t *testing.T) {
	ready := preflightCounts{profilesTuning: 8012, profilesTest: 1988, embedded: 10000, models: 1, sampleModel: "e5@a",
		projectsTest: 222, testWithAbstract: 107, testAbstractVectors: 107, aiModel: "e5@a"}
	if p := preflightProblems(ready); len(p) != 0 {
		t.Fatalf("ready data: %q", p)
	}
	tests := []struct {
		name   string
		change func(*preflightCounts)
		want   []string
	}{
		{"no sample profiles", func(c *preflightCounts) { c.profilesTuning, c.profilesTest, c.embedded = 0, 0, 0 }, []string{"make sample-data n=10000 wait=1"}},
		{"no test split", func(c *preflightCounts) { c.profilesTest = 0 }, []string{"tuning/test split labels"}},
		{"not embedded", func(c *preflightCounts) { c.embedded = 9000 }, []string{"1000 of 10000 sample profiles have no embedding yet: run make api"}},
		{"two models", func(c *preflightCounts) { c.models = 2 }, []string{"embeddings of 2 models"}},
		{"no projects", func(c *preflightCounts) { c.projectsTest = 0 }, []string{"make sample-data n=10000 projects=1"}},
		{"no abstracts", func(c *preflightCounts) { c.testWithAbstract, c.testAbstractVectors = 0, 0 }, []string{"no test sample project has an abstract"}},
		{"abstracts not embedded", func(c *preflightCounts) { c.testAbstractVectors = 100 }, []string{"7 of 107 test sample projects", "make embed-backfill"}},
		{"AI down", func(c *preflightCounts) { c.aiErr, c.aiModel = errors.New("connection refused"), "" }, []string{"the AI service does not answer (connection refused): run make ai-up"}},
		{"AI other model", func(c *preflightCounts) { c.aiModel = "e5@b" }, []string{"runs e5@b but the sample embeddings are of e5@a"}},
	}
	for _, tt := range tests {
		c := ready
		tt.change(&c)
		got := strings.Join(preflightProblems(c), "\n")
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", tt.name, got, w)
			}
		}
	}
	all := preflightProblems(preflightCounts{aiErr: errors.New("down")})
	if len(all) != 3 {
		t.Errorf("nothing ready: %d problems, want 3 (profiles, projects, AI): %q", len(all), all)
	}
}

func TestFictional(t *testing.T) {
	for email, want := range map[string]bool{
		"sample-00001@sample.researchsphere.local": true,
		"alpha@compare.researchsphere.local":       true,
		"test1@example.com":                        true,
		" Test1@EXAMPLE.ORG ":                      true,
		"x@example.net":                            true,
		"someone@gmail.com":                        false,
		"a@university.edu.bd":                      false,
		"a@compare.local":                          false,
		"a@example.com.evil.org":                   false,
		"a@sub.example.com":                        false,
		"example.com":                              false,
		"":                                         false,
	} {
		if got := fictional(email); got != want {
			t.Errorf("fictional(%q) = %v, want %v", email, got, want)
		}
	}
}
