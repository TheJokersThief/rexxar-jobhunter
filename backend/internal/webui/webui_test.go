package webui_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/webui"
)

const (
	index     = "<!doctype html><title>app</title>"
	immutable = "public, max-age=31536000, immutable"
)

var files = fstest.MapFS{
	"index.html":           {Data: []byte(index)},
	"assets/index-abc.js":  {Data: []byte("console.log(1)")},
	"assets/index-abc.css": {Data: []byte("body{}")},
}

func serve(method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	webui.Handler(files).ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestServes(t *testing.T) {
	tests := []struct {
		path, body, contentType, cache string
	}{
		{"/", index, "text/html; charset=utf-8", "no-cache"},
		{"/index.html", index, "text/html; charset=utf-8", "no-cache"},
		{"/jobs/5", index, "text/html; charset=utf-8", "no-cache"},
		{"/companies", index, "text/html; charset=utf-8", "no-cache"},
		{"/companies/", index, "text/html; charset=utf-8", "no-cache"},
		{"/assets/index-abc.js", "console.log(1)", "text/javascript; charset=utf-8", immutable},
		{"/assets/index-abc.css", "body{}", "text/css; charset=utf-8", immutable},
	}
	for _, tt := range tests {
		rec := serve(http.MethodGet, tt.path)
		if rec.Code != http.StatusOK || rec.Body.String() != tt.body {
			t.Errorf("GET %s = %d %q, want 200 %q", tt.path, rec.Code, rec.Body, tt.body)
		}
		if got := rec.Header().Get("Content-Type"); got != tt.contentType {
			t.Errorf("GET %s Content-Type = %q, want %q", tt.path, got, tt.contentType)
		}
		if got := rec.Header().Get("Cache-Control"); got != tt.cache {
			t.Errorf("GET %s Cache-Control = %q, want %q", tt.path, got, tt.cache)
		}
	}
}

func TestNotFound(t *testing.T) {
	for _, path := range []string{
		"/rexxar.nothing.v1.Service/Method",
		"/rexxar.nothing",
		"/assets",
		"/assets/",
		"/assets/missing.js",
		"/assets/missing",
		"/favicon.ico",
		"/../webui.go",
		"/assets/../../webui.go",
		"/%2e%2e/%2e%2e/etc/passwd.txt",
	} {
		rec := serve(http.MethodGet, path)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "index-abc") {
			t.Errorf("GET %s lists files: %q", path, rec.Body)
		}
		if got := rec.Header().Get("Cache-Control"); got == immutable {
			t.Errorf("GET %s may be cached for a year", path)
		}
	}
}

func TestMethods(t *testing.T) {
	if rec := serve(http.MethodHead, "/"); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("HEAD / = %d with %d bytes, want 200 and none", rec.Code, rec.Body.Len())
	}
	rec := serve(http.MethodPost, "/companies")
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST /companies = %d Allow %q, want 405", rec.Code, rec.Header().Get("Allow"))
	}
}

// A Connect client calls with POST. It reads 404 as "unimplemented", which is
// the truth for a service that this server does not have.
func TestUnknownCallIsNotFound(t *testing.T) {
	if rec := serve(http.MethodPost, "/rexxar.nothing.v1.Service/Method"); rec.Code != http.StatusNotFound {
		t.Errorf("POST of an unknown call = %d, want 404", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	for _, path := range []string{"/", "/assets/index-abc.js", "/assets/missing.js"} {
		header := serve(http.MethodGet, path).Header()
		for name, want := range map[string]string{
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "DENY",
			"Referrer-Policy":        "no-referrer",
		} {
			if got := header.Get(name); got != want {
				t.Errorf("GET %s %s = %q, want %q", path, name, got, want)
			}
		}
		csp := header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("GET %s Content-Security-Policy = %q", path, csp)
		}
	}
}

// A build with plain Go has no frontend, but it still has a page to serve.
func TestFilesHasAnIndex(t *testing.T) {
	rec := httptest.NewRecorder()
	webui.Handler(webui.Files()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET / = %d, want 200", rec.Code)
	}
}
