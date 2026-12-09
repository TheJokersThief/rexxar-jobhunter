package localonly_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/localonly"
)

func TestHandler(t *testing.T) {
	cases := []struct {
		addr, host string
		want       int
	}{
		{"127.0.0.1:8080", "127.0.0.1:8080", http.StatusOK},
		{"127.0.0.1:8080", "localhost:8080", http.StatusOK},
		{"127.0.0.1:8080", "LOCALHOST", http.StatusOK},
		{"127.0.0.1:8080", "[::1]:8080", http.StatusOK},
		{"127.0.0.1:8080", "[::1]", http.StatusOK},
		{"127.0.0.1:8080", "evil.example:8080", http.StatusForbidden},
		{"localhost:8080", "127.0.0.1.evil.example", http.StatusForbidden},
		{"[::1]:8080", "192.168.1.2:8080", http.StatusForbidden},
		{"127.0.0.1:8080", "", http.StatusForbidden},
		{":8080", "jobs.lan:8080", http.StatusOK},
		{"0.0.0.0:8080", "jobs.lan:8080", http.StatusOK},
	}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Host = c.host
		res := httptest.NewRecorder()
		localonly.Handler(c.addr, next).ServeHTTP(res, req)
		if res.Code != c.want {
			t.Errorf("addr %q, host %q: status = %d, want %d", c.addr, c.host, res.Code, c.want)
		}
	}
}
