package cluster

import (
	"hash/maphash"
	"strings"
)

// A Company with fewer Jobs than this shows too little to tell what it repeats.
const minRepeatJobs = 3

// boilerplate finds the paragraphs that most Jobs of one Company share, such as
// a text about the Company or its benefits. They say nothing about what sets a
// Job apart. It keeps a hash of each paragraph and no text.
type boilerplate struct {
	seed maphash.Seed
	// jobs is the number of Jobs of each Company.
	jobs map[int64]int
	// uses is the number of Jobs that have a paragraph.
	uses map[paragraph]int
}

type paragraph struct {
	company int64
	hash    uint64
}

func newBoilerplate() *boilerplate {
	return &boilerplate{seed: maphash.MakeSeed(), jobs: map[int64]int{}, uses: map[paragraph]int{}}
}

func (b *boilerplate) key(company int64, line string) paragraph {
	return paragraph{company, maphash.String(b.seed, strings.TrimSpace(line))}
}

// count reads the description of one Job.
func (b *boilerplate) count(company int64, description string) {
	b.jobs[company]++
	seen := map[paragraph]bool{}
	for line := range strings.SplitSeq(description, "\n") {
		if k := b.key(company, line); !seen[k] {
			seen[k] = true
			b.uses[k]++
		}
	}
}

// strip returns the description without the paragraphs that more than half of
// the Jobs of the Company have. Call it after count has read every Job.
func (b *boilerplate) strip(company int64, description string) string {
	total := b.jobs[company]
	if total < minRepeatJobs {
		return description
	}
	var kept strings.Builder
	for line := range strings.SplitSeq(description, "\n") {
		if b.uses[b.key(company, line)]*2 <= total {
			kept.WriteString(line)
			kept.WriteByte('\n')
		}
	}
	return kept.String()
}

// IntroLines returns how many lines at the start of description are paragraphs
// that more than half of postings have: the text of a Company about itself. It
// is 0 when that is all of the description. postings are the descriptions of
// the Jobs of the Company.
func IntroLines(description string, postings []string) int32 {
	if len(postings) < minRepeatJobs {
		return 0
	}
	b := newBoilerplate()
	for _, p := range postings {
		b.count(0, evenOut(p))
	}
	var n int32
	for line := range strings.SplitSeq(evenOut(description), "\n") {
		if b.uses[b.key(0, line)]*2 <= len(postings) {
			return n
		}
		n++
	}
	return 0
}

// One text can come with either apostrophe, and with other spaces.
var even = strings.NewReplacer("’", "'", "\u00a0", " ", "  ", " ")

func evenOut(s string) string { return even.Replace(s) }
