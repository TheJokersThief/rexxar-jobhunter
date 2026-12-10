package cluster

import (
	"cmp"
	"context"
	"math"
	"slices"
)

// distances holds one value for each pair of items, row after row of the upper
// triangle.
type distances struct {
	n      int
	values []float32
}

func (d distances) index(i, j int) int {
	if i > j {
		i, j = j, i
	}
	return i*(2*d.n-i-1)/2 + j - i - 1
}

// tree is the state of an agglomerative clustering. A cluster has the number of
// its first member.
type tree struct {
	distances
	members [][]int
	active  []bool
}

// nearest returns the active cluster closest to top. prefer wins a tie.
func (t *tree) nearest(top, prefer int) (int, float32) {
	best, bestDistance := prefer, float32(math.MaxFloat32)
	if prefer >= 0 {
		bestDistance = t.values[t.index(top, prefer)]
	}
	for k, active := range t.active {
		if !active || k == top {
			continue
		}
		if d := t.values[t.index(top, k)]; d < bestDistance {
			best, bestDistance = k, d
		}
	}
	return best, bestDistance
}

// merge joins b into a. The distance to the result is the mean over all pairs
// of members, which is the average link.
func (t *tree) merge(a, b int) {
	a, b = min(a, b), max(a, b)
	na, nb := float32(len(t.members[a])), float32(len(t.members[b]))
	for k, active := range t.active {
		if !active || k == a || k == b {
			continue
		}
		i := t.index(a, k)
		t.values[i] = (na*t.values[i] + nb*t.values[t.index(b, k)]) / (na + nb)
	}
	t.members[a] = append(t.members[a], t.members[b]...)
	t.members[b] = nil
	t.active[b] = false
}

// group does average-link agglomerative clustering of vectors of length one. It
// joins two clusters while the mean similarity of their members is at least
// minSimilarity, and returns the clusters of at least minSize members, the
// largest first. A cluster holds the indexes of its vectors in order.
//
// It follows chains of nearest neighbors, which gives the same clusters as
// joining the closest pair each time, in quadratic time.
func group(ctx context.Context, vectors [][]float32, minSimilarity float64, minSize int) ([][]int, error) {
	n := len(vectors)
	t, err := newTree(ctx, vectors)
	if err != nil {
		return nil, err
	}
	limit := float32(1 - minSimilarity)
	var chain []int
	for next := 0; next < n; {
		if len(chain) == 0 {
			if !t.active[next] {
				next++
				continue
			}
			chain = append(chain, next)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		top, prev := chain[len(chain)-1], -1
		if len(chain) > 1 {
			prev = chain[len(chain)-2]
		}
		best, distance := t.nearest(top, prev)
		switch {
		// Nothing is close enough, and a merge of others never comes closer
		// than the closest of its parts. So this cluster is complete.
		case best < 0 || distance > limit:
			t.active[top] = false
			chain = chain[:len(chain)-1]
		case best == prev:
			t.merge(top, prev)
			chain = chain[:len(chain)-2]
		default:
			chain = append(chain, best)
		}
	}
	return t.clusters(minSize), nil
}

func newTree(ctx context.Context, vectors [][]float32) (*tree, error) {
	n := len(vectors)
	t := &tree{
		distances: distances{n: n, values: make([]float32, n*max(n-1, 0)/2)},
		members:   make([][]int, n),
		active:    make([]bool, n),
	}
	at := 0
	for i, a := range vectors {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t.members[i], t.active[i] = []int{i}, true
		for _, b := range vectors[i+1:] {
			t.values[at] = 1 - dot(a, b)
			at++
		}
	}
	return t, nil
}

func (t *tree) clusters(minSize int) [][]int {
	var out [][]int
	for _, members := range t.members {
		if len(members) > 0 && len(members) >= minSize {
			slices.Sort(members)
			out = append(out, members)
		}
	}
	slices.SortFunc(out, func(a, b []int) int {
		return cmp.Or(len(b)-len(a), cmp.Compare(a[0], b[0]))
	})
	return out
}

// dot is the cosine similarity of two vectors of length one. It adds four
// products at a time, which is much faster than one at a time.
func dot(a, b []float32) float32 {
	b = b[:min(len(a), len(b))]
	a = a[:len(b)]
	var s0, s1, s2, s3 float32
	for len(a) >= 4 && len(b) >= 4 {
		s0 += a[0] * b[0]
		s1 += a[1] * b[1]
		s2 += a[2] * b[2]
		s3 += a[3] * b[3]
		a, b = a[4:], b[4:]
	}
	for i := range min(len(a), len(b)) {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}
