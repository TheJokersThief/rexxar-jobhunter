package cluster

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

const (
	maxTerms = 4
	// A posting says what it is about early. The rest costs memory and time.
	maxTextBytes = 8 << 10
	maxWordBytes = 30
)

// Words that every posting uses, which a small corpus would not rate low.
var stopWords = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(`a about across all also an and any are as at be been
		being both but by can do each for from has have he her his how if in into is it its
		more most must new no not of on one or other our out over own she so some such than
		that the their them then there these they this those through to up us very was we
		well were what when where which while who will with within work working would you
		your role team job company including looking join help us experience years`) {
		out[w] = true
	}
	return out
}()

// labeler finds the words of each cluster by TF-IDF: how many of its Jobs use a
// word, weighted down by how many of all Jobs use it. A word in the title
// counts twice. It reads the Jobs one at a time and keeps no text.
type labeler struct {
	ids   map[string]int
	words []string
	// jobs is the number of Jobs that use each word.
	jobs  []int
	total int
	// members and titles count the Jobs of each cluster that use a word.
	members []map[int]int
	titles  []map[int]int
}

func newLabeler(clusters int) *labeler {
	l := &labeler{ids: map[string]int{}}
	for range clusters {
		l.members = append(l.members, map[int]int{})
		l.titles = append(l.titles, map[int]int{})
	}
	return l
}

// add reads one Job. cluster is -1 for a Job of no cluster.
func (l *labeler) add(cluster int, title, description string) {
	l.total++
	inTitle := map[int]bool{}
	l.each(title, func(id int) { inTitle[id] = true })
	all := map[int]bool{}
	for id := range inTitle {
		all[id] = true
	}
	l.each(description[:min(len(description), maxTextBytes)], func(id int) { all[id] = true })
	for id := range all {
		l.jobs[id]++
		if cluster >= 0 {
			l.members[cluster][id]++
		}
	}
	if cluster >= 0 {
		for id := range inTitle {
			l.titles[cluster][id]++
		}
	}
}

// each calls visit with the number of each word of text.
func (l *labeler) each(text string, visit func(int)) {
	separator := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '+' && r != '#'
	}
	for field := range strings.FieldsFuncSeq(text, separator) {
		word := strings.ToLower(field)
		if len(word) < 2 || len(word) > maxWordBytes || stopWords[word] ||
			!strings.ContainsFunc(word, unicode.IsLetter) {
			continue
		}
		id, ok := l.ids[word]
		if !ok {
			// A part of the text would keep all of it in memory.
			word = strings.Clone(word)
			id = len(l.words)
			l.ids[word] = id
			l.words = append(l.words, word)
			l.jobs = append(l.jobs, 0)
		}
		visit(id)
	}
}

// terms returns the most distinctive words of a cluster of size Jobs. A word of
// one Job only says nothing about a larger cluster.
func (l *labeler) terms(cluster, size int) []string {
	type term struct {
		word  string
		score float64
	}
	var found []term
	for id, n := range l.members[cluster] {
		if n < min(2, size) {
			continue
		}
		weight := float64(n+l.titles[cluster][id]) / float64(size)
		rarity := math.Log(float64(1+l.total) / float64(l.jobs[id]))
		found = append(found, term{word: l.words[id], score: weight * rarity})
	}
	slices.SortFunc(found, func(a, b term) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.word, b.word))
	})
	var out []string
	for _, t := range found[:min(maxTerms, len(found))] {
		out = append(out, t.word)
	}
	return out
}
