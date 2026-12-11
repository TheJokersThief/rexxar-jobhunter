package bge

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/knights-analytics/hugot/backends"
)

// letters is a tokenizer with one token for each byte, and [CLS] and [SEP].
func letters(text string) []int {
	ends := []int{0}
	for i := range len(text) {
		ends = append(ends, i+1)
	}
	return append(ends, 0)
}

func TestTruncate(t *testing.T) {
	short := strings.Repeat("a", maxTokens-2)
	for name, text := range map[string]string{
		"fits":      short,
		"one more":  short + "b",
		"very long": strings.Repeat("a", 3*maxBytes),
	} {
		if got := truncate(text, letters); got != short {
			t.Errorf("%s: %d bytes, want %d", name, len(got), len(short))
		}
	}
	// A cut inside a character does not leave a part of it.
	if got := truncate(strings.Repeat("é", maxTokens), letters); !strings.HasSuffix(got, "é") || len(letters(got)) > maxTokens {
		t.Errorf("got %d bytes", len(got))
	}
}

func TestPoolTakesTheFirstToken(t *testing.T) {
	got, err := pool([][]float32{{3, 4}, {100, 100}})
	if err != nil || math.Abs(float64(got[0])-0.6) > 1e-6 || math.Abs(float64(got[1])-0.8) > 1e-6 {
		t.Errorf("pool = %v, %v", got, err)
	}
	if _, err := pool([][]float32{{0, 0}}); err == nil {
		t.Error("a zero vector is accepted")
	}
}

// The tokenizer takes much longer on a long text, so a text that has enough
// tokens near its start is not read to its end.
func TestTruncateReadsOnlyTheStartOfALongText(t *testing.T) {
	longest := 0
	got := truncate(strings.Repeat("a", maxBytes), func(text string) []int {
		longest = max(longest, len(text))
		return letters(text)
	})
	if len(got) != maxTokens-2 || longest > firstBytes {
		t.Errorf("%d bytes, from a read of %d", len(got), longest)
	}
	// Few tokens in many bytes: the text is read until the model is full.
	words := func(text string) []int {
		ends := []int{0}
		for end := 10; end <= len(text); end += 10 {
			ends = append(ends, end)
		}
		return append(ends, 0)
	}
	if got := truncate(strings.Repeat("a", maxBytes), words); len(words(got)) != maxTokens {
		t.Errorf("%d tokens", len(words(got)))
	}
}

// An input of another length can stop the process, so every input is filled up.
func TestPadFillsEveryInput(t *testing.T) {
	for _, n := range []int{0, 2, maxTokens} {
		in := backends.TokenizedInput{
			TokenIDs: make([]uint32, n), TypeIDs: make([]uint32, n), AttentionMask: make([]uint32, n),
		}
		pad(&in)
		if len(in.TokenIDs) != maxTokens || len(in.TypeIDs) != maxTokens || len(in.AttentionMask) != maxTokens {
			t.Errorf("%d tokens: %d, %d, %d", n, len(in.TokenIDs), len(in.TypeIDs), len(in.AttentionMask))
		}
	}
}

// TestRealModel runs only when REXXAR_TEST_MODEL names a directory that holds
// the model, so that no test downloads it.
func TestRealModel(t *testing.T) {
	dir := os.Getenv("REXXAR_TEST_MODEL")
	if dir == "" {
		t.Skip("set REXXAR_TEST_MODEL")
	}
	for _, f := range files {
		if err := verify(dir+"/"+f.name, f); err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
	}
	m, err := open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Close() }()
	embed := func(text string) []float32 {
		v, err := m.Embed(t.Context(), text)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	dot := func(a, b []float32) (s float64) {
		for i := range a {
			s += float64(a[i]) * float64(b[i])
		}
		return s
	}
	backend := embed("Backend Engineer\nBuild APIs and services in Go on Kubernetes.")
	server := embed("Server Developer\nWrite distributed systems in Go and tune database queries.")
	chef := embed("Pastry Chef\nPrepare breads and desserts and keep food hygiene standards.")
	long := embed(strings.Repeat("software engineer ", 2000))
	// The kernels of GoMLX can stop the process on some input shapes, so every
	// length must go through.
	for n := 1; n <= maxTokens; n += 7 {
		embed(strings.Repeat("go ", n))
	}
	for _, text := range []string{
		"", " \n\t", "a", "\xff\xfe", strings.Repeat("軟件工程師", 3000), strings.Repeat("👩‍💻 ", 3000),
		strings.Repeat("x", 4*maxBytes), strings.Repeat("[SEP] ", 1000), strings.Repeat("!", maxBytes),
	} {
		embed(text)
	}
	t.Logf("dimension %d, alike %.3f, other %.3f, long %d", len(backend), dot(backend, server), dot(backend, chef), len(long))
	if len(backend) != 384 || dot(backend, server) <= dot(backend, chef) {
		t.Error("the vectors do not separate the roles")
	}
}
