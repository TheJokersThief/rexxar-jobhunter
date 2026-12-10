package embed

import "testing"

func TestWithoutRepeated(t *testing.T) {
	postings := []string{"About us\nBuild\nBenefits", "About us\nSell\nBenefits", "About us\nDraw\nDraw"}
	for name, test := range map[string]struct {
		description string
		postings    []string
		want        string
	}{
		"company text":     {"About us\n\nBuild\nBenefits", postings, "Build"},
		"few postings":     {"About us\nBuild", postings[:2], "About us\nBuild"},
		"nothing else":     {"About us\nBenefits", postings, "About us\nBenefits"},
		"counted one time": {"About us\nDraw", postings, "Draw"},
	} {
		if got := withoutRepeated(test.description, test.postings); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
