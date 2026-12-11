package bge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/gomlx/go-huggingface/tokenizers/api"
	"github.com/gomlx/go-huggingface/tokenizers/hftokenizer"
	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/backends"
	"github.com/knights-analytics/hugot/pipelines"
)

const (
	// maxTokens is the number of positions of the model, with [CLS] and [SEP].
	maxTokens = 512
	// A text of 512 tokens needs fewer bytes than this, and the tokenizer is
	// slow on a long text.
	maxBytes = 16 << 10
	// Most texts have maxTokens tokens in their first bytes.
	firstBytes = 3 << 10
)

// Model is the loaded embedder. Use it from one goroutine at a time.
type Model struct {
	tokenizer *hftokenizer.Tokenizer
	session   *hugot.Session
	pipeline  *pipelines.FeatureExtractionPipeline
}

// Load downloads what dir lacks, checks every file and loads the model.
func Load(ctx context.Context, dir string) (*Model, error) {
	if err := download(ctx, &http.Client{Transport: telemetry.Transport(nil)}, baseURL, dir, files); err != nil {
		return nil, err
	}
	return open(ctx, dir)
}

func open(ctx context.Context, dir string) (*Model, error) {
	content, err := fs.ReadFile(os.DirFS(dir), "tokenizer.json")
	if err != nil {
		return nil, err
	}
	tokenizer, err := hftokenizer.NewFromContent(nil, content)
	if err != nil {
		return nil, fmt.Errorf("load the tokenizer: %w", err)
	}
	if err := tokenizer.With(api.EncodeOptions{AddSpecialTokens: true, IncludeSpans: true}); err != nil {
		return nil, fmt.Errorf("load the tokenizer: %w", err)
	}
	session, err := hugot.NewGoSession(ctx)
	if err != nil {
		return nil, fmt.Errorf("start the model session: %w", err)
	}
	pipeline, err := session.NewPipeline(hugot.FeatureExtractionConfig{
		ModelPath: dir, Name: "bge", OnnxFilename: "onnx/model.onnx",
	})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("load the model: %w", err), session.Destroy())
	}
	return &Model{tokenizer: tokenizer, session: session, pipeline: pipeline}, nil
}

// Embed returns the vector of length one of text, cut to what the model reads.
func (m *Model) Embed(ctx context.Context, text string) ([]float32, error) {
	text = truncate(text, func(t string) []int {
		encoding := m.tokenizer.EncodeWithAnnotations(t)
		ends := make([]int, len(encoding.IDs))
		for i := range ends {
			ends[i] = encoding.Spans[i].End
		}
		return ends
	})
	states, err := m.run(ctx, text)
	if err != nil {
		return nil, fmt.Errorf("run the model: %w", err)
	}
	return pool(states)
}

// run returns the state of each token of text. The pipeline of hugot takes the
// mean of the tokens, but bge is made for the first ([CLS]) token, so the raw
// states are read. One text at a time keeps the memory low.
//
// Every input is padded to maxTokens. With the SIMD kernels, GoMLX 0.1.41 stops
// the whole process on some other lengths ("slice bounds out of range"), in a
// goroutine where recover cannot catch it. The attention mask keeps the padding
// out of the vector.
func (m *Model) run(ctx context.Context, text string) (states [][]float32, err error) {
	batch := backends.NewBatch(1)
	defer func() { err = errors.Join(err, batch.Destroy()) }()
	backends.TokenizeInputs(batch, m.pipeline.Model.Tokenizer, []string{text})
	pad(&batch.Input[0])
	batch.MaxSequenceLength = maxTokens
	if err := backends.CreateInputTensors(batch, m.pipeline.Model); err != nil {
		return nil, err
	}
	// The states are wanted as they are, not cut at the padding.
	batch.PaddingMask = nil
	if err := backends.RunSessionOnBatch(ctx, batch, m.pipeline.BasePipeline); err != nil {
		return nil, err
	}
	out, ok := batch.OutputValues[m.pipeline.OutputIndex].([][][]float32)
	if !ok || len(out) != 1 {
		return nil, errors.New("no output")
	}
	return out[0], nil
}

// pad adds the [PAD] token, which is 0, with no attention until in has
// maxTokens tokens.
func pad(in *backends.TokenizedInput) {
	for _, ids := range []*[]uint32{&in.TokenIDs, &in.TypeIDs, &in.AttentionMask} {
		*ids = append(*ids, make([]uint32, max(0, maxTokens-len(*ids)))...)
	}
}

// Close releases the model.
func (m *Model) Close() error {
	return m.session.Destroy()
}

// truncate cuts text so that it has at most maxTokens tokens. The Go tokenizer
// of hugot does not do this, and the model then gives a vector that is not
// right, without an error. ends gives the byte offset after each token.
func truncate(text string, ends func(string) []int) string {
	if len(text) > maxBytes {
		text = strings.ToValidUTF8(text[:maxBytes], "")
	}
	// Read a longer start until it has more tokens than fit, or is the whole text.
	for n := firstBytes; n < len(text); n *= 2 {
		if start := strings.ToValidUTF8(text[:n], ""); len(ends(start)) > maxTokens {
			text = start
			break
		}
	}
	for {
		tokens := ends(text)
		if len(tokens) <= maxTokens {
			return text
		}
		// The last token is [SEP], so this is the last token of the text that fits.
		end := tokens[maxTokens-2]
		if end <= 0 || end >= len(text) {
			end = len(text) * 9 / 10
		}
		text = strings.ToValidUTF8(text[:end], "")
	}
}

// pool takes the state of the first token and scales it to length one.
func pool(states [][]float32) ([]float32, error) {
	if len(states) == 0 {
		return nil, errors.New("run the model: no tokens")
	}
	var sum float64
	for _, x := range states[0] {
		sum += float64(x) * float64(x)
	}
	norm := math.Sqrt(sum)
	if norm == 0 || math.IsNaN(norm) || math.IsInf(norm, 0) {
		return nil, errors.New("run the model: the vector has no direction")
	}
	out := make([]float32, len(states[0]))
	for i, x := range states[0] {
		out[i] = float32(float64(x) / norm)
	}
	return out, nil
}
