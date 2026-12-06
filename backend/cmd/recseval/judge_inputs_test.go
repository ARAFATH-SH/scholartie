package main

import (
	"testing"
	"unicode/utf8"
)

// The hand-written judgement inputs: 20 queries, 10 English and 10 Bangla, and 10 projects
// with a title and an abstract, all with unique IDs, within the search's length limits.
func TestJudgeInputs(t *testing.T) {
	qs, ps, err := loadJudgeInputs()
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 20 {
		t.Errorf("%d queries, want 20", len(qs))
	}
	langs := map[string]int{}
	ids := map[string]bool{}
	texts := map[string]bool{}
	for _, q := range qs {
		langs[q.Lang]++
		if ids[q.ID] || texts[q.Text] {
			t.Errorf("query %s repeats an ID or a text", q.ID)
		}
		ids[q.ID], texts[q.Text] = true, true
		if n := utf8.RuneCountInString(q.Text); n < 2 || n > 300 {
			t.Errorf("query %s has %d characters, want 2 to 300 (auto mode)", q.ID, n)
		}
	}
	if langs["en"] != 10 || langs["bn"] != 10 || len(langs) != 2 {
		t.Errorf("languages %v, want 10 en and 10 bn", langs)
	}
	if len(ps) != 10 {
		t.Errorf("%d projects, want 10", len(ps))
	}
	for _, p := range ps {
		if ids[p.ID] {
			t.Errorf("project %s repeats an ID", p.ID)
		}
		ids[p.ID] = true
		if p.Title == "" || utf8.RuneCountInString(p.Abstract) < 300 {
			t.Errorf("project %s needs a title and an abstract of some length", p.ID)
		}
	}
}
