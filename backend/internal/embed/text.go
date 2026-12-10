package embed

import "strings"

// With fewer postings than this, a shared paragraph says little about whether
// it is company text.
const minPostings = 3

// withoutRepeated drops the paragraphs of description that are in more than
// half of the postings of the company. They say the same for every Job and
// would use up the input of the model. A description with nothing else stays
// whole.
func withoutRepeated(description string, postings []string) string {
	if len(postings) < minPostings {
		return description
	}
	own := paragraphs(description)
	count := make(map[string]int, len(own))
	for _, p := range own {
		count[p] = 0
	}
	for _, posting := range postings {
		seen := map[string]bool{}
		for _, p := range paragraphs(posting) {
			if _, wanted := count[p]; wanted && !seen[p] {
				seen[p] = true
				count[p]++
			}
		}
	}
	var kept []string
	for _, p := range own {
		if 2*count[p] <= len(postings) {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		return description
	}
	return strings.Join(kept, "\n")
}

// paragraphs returns the lines of a text that are not empty.
func paragraphs(text string) []string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
