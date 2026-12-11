package cluster_test

import (
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/cluster"
)

func TestIntroLines(t *testing.T) {
	postings := []string{
		"About us\nWe build\nRole A\nBenefits",
		"About us\nWe build\nRole B\nBenefits",
		"About us\nWe build\nRole C\nBenefits",
	}
	for _, tt := range []struct {
		name, description string
		postings          []string
		want              int32
	}{
		{"leading repeats only", postings[0], postings, 2},
		{"apostrophes and spaces differ", "It’s us\nRole", []string{"It's  us\nA", "It’s us\nB", "It's\u00a0us\nC"}, 1},
		{"no repeated intro", "Role A\nAbout us", postings, 0},
		{"too few Jobs", postings[0], postings[:2], 0},
		{"nothing but repeats", "About us\nWe build", postings, 0},
	} {
		if got := cluster.IntroLines(tt.description, tt.postings); got != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, got, tt.want)
		}
	}
}
