package embed

// Cosine returns the cosine similarity of two vectors of length one, which is
// their dot product.
func Cosine(a, b []float32) float64 {
	var sum float64
	for i := range min(len(a), len(b)) {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}
