package main

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// Sample posts depend on (seed, seq) alone, fit the posts table and stay within postSpan.
func TestSamplePosts(t *testing.T) {
	g := testGenerator(t, defaultSeed)
	total := 0
	counts := make([]int, maxPostsPer+1)
	for seq := range 2000 {
		ps := g.posts(seq)
		if len(ps) > maxPostsPer {
			t.Fatalf("profile %d has %d posts, want at most %d", seq, len(ps), maxPostsPer)
		}
		counts[len(ps)]++
		total += len(ps)
		again := g.posts(seq)
		if !slices.Equal(ps, again) {
			t.Fatalf("profile %d: posts differ between two calls", seq)
		}
		for _, p := range ps {
			if n := utf8.RuneCountInString(strings.TrimSpace(p.body)); n < 1 || n > 5000 {
				t.Errorf("profile %d: post of %d characters", seq, n)
			}
			if strings.ContainsAny(p.body, "{}") {
				t.Errorf("profile %d: unfilled template slot in %q", seq, p.body)
			}
			if p.age < 0 || p.age >= postSpan {
				t.Errorf("profile %d: age %s outside [0, %s)", seq, p.age, postSpan)
			}
		}
	}
	for n, c := range counts {
		if c == 0 {
			t.Errorf("no profile has %d posts", n)
		}
	}
	// About 1.5 a profile on average.
	if avg := float64(total) / 2000; avg < 1.2 || avg > 1.8 {
		t.Errorf("average %.2f posts a profile, want about 1.5", avg)
	}
	// Another seed makes other posts; posts change no profile.
	other := testGenerator(t, defaultSeed+1)
	same := 0
	for seq := range 200 {
		if slices.Equal(g.posts(seq), other.posts(seq)) {
			same++
		}
	}
	if same > 60 { // a profile with no post under both seeds counts as equal
		t.Errorf("%d of 200 profiles have the same posts under another seed", same)
	}
}

// Only profiles with no post yet are planned, in seq order.
func TestPostPlan(t *testing.T) {
	profiles := map[int]string{0: "a", 1: "b", 2: "c", 5: "d"}
	got := postPlan(profiles, map[int]bool{1: true, 9: true})
	if want := []int{0, 2, 5}; !slices.Equal(got, want) {
		t.Errorf("postPlan() = %v, want %v", got, want)
	}
	if got := postPlan(profiles, map[int]bool{0: true, 1: true, 2: true, 5: true}); len(got) != 0 {
		t.Errorf("postPlan() with every profile posted = %v, want none", got)
	}
}
