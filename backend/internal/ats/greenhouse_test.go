package ats_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

func serve(t *testing.T, h http.HandlerFunc) *ats.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &ats.Client{BaseURL: srv.URL}
}

func body(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(s)) }
}

func TestPayloadIsVerbatim(t *testing.T) {
	job := `{"id":4001,  "absolute_url":"https://x/4001","updated_at":"2026-01-02T00:00:00Z","title":"A"}`
	c := serve(t, body(`{"jobs":[`+job+`],"meta":{"total":1}}`))
	got, err := c.GreenhouseJobs(context.Background(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ExternalID != "4001" || got[0].URL != "https://x/4001" ||
		got[0].UpdatedAt != "2026-01-02T00:00:00Z" || string(got[0].Payload) != job {
		t.Fatalf("got %+v", got)
	}
}

func TestTotalMismatch(t *testing.T) {
	c := serve(t, body(`{"jobs":[{"id":1}],"meta":{"total":2}}`))
	if _, err := c.GreenhouseJobs(context.Background(), "a"); !errors.Is(err, ats.ErrIncomplete) {
		t.Fatalf("err %v", err)
	}
}

func TestNoMetaOK(t *testing.T) {
	c := serve(t, body(`{"jobs":[{"id":1}]}`))
	got, err := c.GreenhouseJobs(context.Background(), "a")
	if err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestMissingJobsIsIncomplete(t *testing.T) {
	for _, b := range []string{`{}`, `{"jobs":null}`, `{"error":"x"}`} {
		c := serve(t, body(b))
		if _, err := c.GreenhouseJobs(context.Background(), "a"); !errors.Is(err, ats.ErrIncomplete) {
			t.Fatalf("body %s: err %v", b, err)
		}
	}
}

func TestJobWithoutIDIsIncomplete(t *testing.T) {
	c := serve(t, body(`{"jobs":[{"absolute_url":"https://x/1"}]}`))
	if _, err := c.GreenhouseJobs(context.Background(), "a"); !errors.Is(err, ats.ErrIncomplete) {
		t.Fatalf("err %v", err)
	}
}

func TestEmptyBoardOK(t *testing.T) {
	c := serve(t, body(`{"jobs":[]}`))
	got, err := c.GreenhouseJobs(context.Background(), "a")
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestOverCap(t *testing.T) {
	c := serve(t, body(`{"jobs":[{"id":1,"title":"`+strings.Repeat("x", 100)+`"}]}`))
	c.MaxBytes = 50
	if _, err := c.GreenhouseJobs(context.Background(), "a"); !errors.Is(err, ats.ErrTooLarge) {
		t.Fatalf("err %v", err)
	}
}

func Test500IsError(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	if _, err := c.GreenhouseJobs(context.Background(), "a"); err == nil {
		t.Fatal("want error")
	}
}

func TestTruncatedJSONIsError(t *testing.T) {
	c := serve(t, body(`{"jobs":[{"id":1},`))
	if _, err := c.GreenhouseJobs(context.Background(), "a"); err == nil {
		t.Fatal("want error")
	}
}

func TestRateLimited(t *testing.T) {
	for hdr, want := range map[string]time.Duration{"30": 30 * time.Second, "": 60 * time.Second} {
		c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			if hdr != "" {
				w.Header().Set("Retry-After", hdr)
			}
			w.WriteHeader(429)
		})
		_, err := c.GreenhouseJobs(context.Background(), "a")
		var rl *ats.RateLimitedError
		if !errors.As(err, &rl) || rl.After != want {
			t.Fatalf("hdr %q: err %v", hdr, err)
		}
	}
}

func TestDetailUsesPayTransparency(t *testing.T) {
	var gotPath, gotQuery string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		_, _ = w.Write([]byte(`{"id":7}`))
	})
	b, err := c.GreenhouseJobDetail(context.Background(), "acme", "7")
	if err != nil || string(b) != `{"id":7}` {
		t.Fatalf("%s %v", b, err)
	}
	if gotPath != "/v1/boards/acme/jobs/7" || gotQuery != "pay_transparency=true" {
		t.Fatalf("%s?%s", gotPath, gotQuery)
	}
}

func TestTokenEscaped(t *testing.T) {
	var raw string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		raw = r.URL.EscapedPath()
		_, _ = w.Write([]byte(`{"jobs":[]}`))
	})
	if _, err := c.GreenhouseJobs(context.Background(), "a/b c"); err != nil {
		t.Fatal(err)
	}
	if raw != "/v1/boards/a%2Fb%20c/jobs" {
		t.Fatal(raw)
	}
}

func Test404IsNotFound(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	if _, err := c.GreenhouseJobDetail(context.Background(), "acme", "7"); !errors.Is(err, ats.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}
