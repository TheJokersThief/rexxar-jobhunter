package assess_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assess"
)

func TestProvidersNameTheApp(t *testing.T) {
	for name, newProvider := range map[string]func(assess.ProviderConfig) assess.Provider{
		"anthropic": assess.NewAnthropic,
		"openai":    assess.NewOpenAI,
	} {
		t.Run(name, func(t *testing.T) {
			var got string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.UserAgent()
				w.WriteHeader(http.StatusBadRequest)
			}))
			t.Cleanup(server.Close)
			provider := newProvider(assess.ProviderConfig{Model: "m", BaseURL: server.URL})
			if _, err := provider.Assess(t.Context(), hostile); err == nil {
				t.Fatal("no error")
			}
			if got != "rexxar-jobhunter" {
				t.Fatalf("User-Agent %q", got)
			}
		})
	}
}
