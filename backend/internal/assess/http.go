package assess

import (
	"errors"
	"io"
	"net/http"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

const (
	// An answer of ten flags is far smaller.
	maxResponseBytes = 1 << 20
	// The largest answer that a model can give, thinking included.
	maxOutputTokens = 16000
)

// ProviderConfig is how to reach one LLM.
type ProviderConfig struct {
	APIKey string
	Model  string
	// BaseURL is empty for the Anthropic API itself.
	BaseURL string
	// Transport is nil outside tests.
	Transport http.RoundTripper
}

var errTooLarge = errors.New("the answer of the provider is too large")

// httpClient follows no redirect, so that the key and the texts go only to the
// configured host, and reads no response without bound.
func httpClient(transport http.RoundTripper) *http.Client {
	if transport == nil {
		transport = http.DefaultTransport
	}
	return &http.Client{
		Transport:     limited{telemetry.Transport(transport)},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type limited struct{ next http.RoundTripper }

func (l limited) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := l.next.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	res.Body = &body{ReadCloser: res.Body, left: maxResponseBytes}
	return res, nil
}

type body struct {
	io.ReadCloser
	left int
}

func (b *body) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if b.left -= n; b.left < 0 {
		return 0, errTooLarge
	}
	return n, err
}
