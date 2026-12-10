package cluster

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
)

// noise returns a number from -0.5 to 0.5 that depends only on its arguments,
// so that each run has the same data.
func noise(seed, i, k int) float64 {
	x := math.Sin(float64(seed)*3.71+float64(i)*12.9898+float64(k)*78.233) * 43758.5453
	return x - math.Floor(x) - 0.5
}

// scattered returns n vectors of length one around a number of topics.
func scattered(seed, n, dimension, topics int) [][]float32 {
	out := make([][]float32, n)
	for i := range out {
		topic := int((noise(seed, i, -1) + 0.5) * float64(topics))
		v := make([]float64, dimension)
		var length float64
		for k := range v {
			v[k] = noise(seed+1, topic, k) + 0.4*noise(seed+2, i, k)
			length += v[k] * v[k]
		}
		out[i] = make([]float32, dimension)
		for k := range v {
			out[i][k] = float32(v[k] / math.Sqrt(length))
		}
	}
	return out
}

// textbook merges the closest pair while it is close enough, with the distance
// of two clusters computed from all their pairs.
func textbook(vectors [][]float32, similarity float64) [][]int {
	var clusters [][]int
	for i := range vectors {
		clusters = append(clusters, []int{i})
	}
	for {
		best, a, b := math.Inf(-1), 0, 0
		for i := range clusters {
			for j := i + 1; j < len(clusters); j++ {
				var sum float64
				for _, x := range clusters[i] {
					for _, y := range clusters[j] {
						sum += float64(dot(vectors[x], vectors[y]))
					}
				}
				if mean := sum / float64(len(clusters[i])*len(clusters[j])); mean > best {
					best, a, b = mean, i, j
				}
			}
		}
		if best < similarity {
			return clusters
		}
		clusters[a] = append(clusters[a], clusters[b]...)
		clusters = slices.Delete(clusters, b, b+1)
	}
}

// together returns the pairs of vectors that share a cluster.
func together(clusters [][]int) map[[2]int]bool {
	out := map[[2]int]bool{}
	for _, c := range clusters {
		for _, x := range c {
			for _, y := range c {
				if x < y {
					out[[2]int{x, y}] = true
				}
			}
		}
	}
	return out
}

func TestGroupAgreesWithTheTextbookAlgorithm(t *testing.T) {
	for seed := range 20 {
		vectors := scattered(seed*10, 60, 8, 6)
		got, err := group(t.Context(), vectors, 0.7, 1)
		if err != nil {
			t.Fatal(err)
		}
		if want := textbook(vectors, 0.7); !reflect.DeepEqual(together(got), together(want)) {
			t.Fatalf("seed %d: %d clusters, want %d", seed, len(got), len(want))
		}
	}
}

func TestGroupStopsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := group(ctx, scattered(1, 3, 4, 1), 0.8, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want canceled", err)
	}
}

// BenchmarkGroupAtTheCap gives the cost at the cap:
// go test -run '^$' -bench AtTheCap -benchmem ./backend/internal/cluster
func BenchmarkGroupAtTheCap(b *testing.B) {
	vectors := scattered(1, Cap, 384, 200)
	for b.Loop() {
		if _, err := group(b.Context(), vectors, 0.8, 3); err != nil {
			b.Fatal(err)
		}
	}
}
