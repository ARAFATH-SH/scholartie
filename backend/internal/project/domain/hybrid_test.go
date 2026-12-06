package domain

import (
	"fmt"
	"slices"
	"testing"
)

// AI-5.1 for projects: strong title matches first, then reciprocal rank fusion of the keyword
// and meaning lists, ties to the keyword side, the keyword field kept, cut at HybridMax.
func TestFuseProjects(t *testing.T) {
	kw := func(pairs ...string) []KeywordCandidate {
		var out []KeywordCandidate
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, KeywordCandidate{ID: pairs[i], MatchedOn: pairs[i+1]})
		}
		return out
	}
	tests := []struct {
		name    string
		strong  []string
		keyword []KeywordCandidate
		meaning []string
		want    []Fused
	}{
		{name: "nothing found", want: []Fused{}},
		{
			name:    "strong title matches first, once, in their order",
			strong:  []string{"s2", "s1", "s2"},
			keyword: kw("s1", "abstract"),
			meaning: []string{"s1"},
			want:    []Fused{{"s2", "title"}, {"s1", "title"}},
		},
		{
			// b: keyword rank 3 and meaning rank 2 (1/63 + 1/62) beats k1 (1/62) and m1 (1/63).
			name:    "found both ways ranks above either side alone",
			strong:  []string{"s"},
			keyword: kw("s", "title", "k1", "abstract", "b", "keywords"),
			meaning: []string{"s", "b", "m1"},
			want:    []Fused{{"s", "title"}, {"b", "keywords"}, {"k1", "abstract"}, {"m1", MatchMeaning}},
		},
		{
			name:    "equal scores go to the keyword side",
			keyword: kw("k", "abstract"),
			meaning: []string{"m"},
			want:    []Fused{{"k", "abstract"}, {"m", MatchMeaning}},
		},
		{
			name:    "a repeat counts once, with its first field",
			keyword: kw("a", "title", "a", "abstract", "b", "abstract"),
			meaning: []string{"c", "c"},
			want:    []Fused{{"a", "title"}, {"c", MatchMeaning}, {"b", "abstract"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FuseProjects(tt.strong, tt.keyword, tt.meaning); !slices.Equal(got, tt.want) {
				t.Errorf("FuseProjects = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("cut at HybridMax", func(t *testing.T) {
		var strong, meaning []string
		for i := range HybridMax {
			strong = append(strong, fmt.Sprintf("s%03d", i))
			meaning = append(meaning, fmt.Sprintf("m%03d", i))
		}
		got := FuseProjects(strong[:60], kw("k", "title"), meaning)
		if len(got) != HybridMax || got[59].ID != "s059" || got[60].ID != "k" || got[61].ID != "m000" {
			t.Errorf("%d results; 59..61 = %v", len(got), got[59:62])
		}
	})
}
