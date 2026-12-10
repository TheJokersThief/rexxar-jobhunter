package access_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/access"
)

func TestHandler(t *testing.T) {
	api := http.NewServeMux()
	api.HandleFunc("/rexxar.x.v1.XService/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	ui := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	const call = "/rexxar.x.v1.XService/Do"

	cases := []struct {
		name, token, path, authorization string
		want                             int
	}{
		{"no token set", "", call, "", http.StatusTeapot},
		{"right token", "s3cret", call, "Bearer s3cret", http.StatusTeapot},
		{"scheme in lower case", "s3cret", call, "bearer s3cret", http.StatusTeapot},
		{"no header", "s3cret", call, "", http.StatusUnauthorized},
		{"wrong token", "s3cret", call, "Bearer other", http.StatusUnauthorized},
		{"prefix of the token", "s3cret", call, "Bearer s3cre", http.StatusUnauthorized},
		{"no scheme", "s3cret", call, "s3cret", http.StatusUnauthorized},
		{"token in the URL", "s3cret", call + "?access_token=s3cret", "", http.StatusUnauthorized},
		{"path that the mux cleans", "s3cret", "/" + call, "", http.StatusUnauthorized},
		{"path without final slash", "s3cret", "/rexxar.x.v1.XService", "", http.StatusUnauthorized},
		{"UI needs no token", "s3cret", "/", "", http.StatusOK},
		{"asset needs no token", "s3cret", "/assets/app.js", "", http.StatusOK},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "http://localhost"+c.path, nil)
		req.Header.Set("Content-Type", "application/json")
		if c.authorization != "" {
			req.Header.Set("Authorization", c.authorization)
		}
		res := httptest.NewRecorder()
		access.Handler(c.token, api, ui).ServeHTTP(res, req)
		if res.Code != c.want {
			t.Errorf("%s: status = %d, want %d", c.name, res.Code, c.want)
		}
	}
}
