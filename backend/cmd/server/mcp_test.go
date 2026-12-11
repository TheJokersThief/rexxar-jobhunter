package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/config"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestMCPEndpoint(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	send := func(cfg config.Config, token string) (int, string) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		routes(cfg, db, &ats.Client{BaseURL: "http://127.0.0.1:0"}, nil, nil, nil).ServeHTTP(res, req)
		return res.Code, res.Body.String()
	}

	if status, body := send(config.Config{}, ""); strings.Contains(body, "jsonrpc") {
		t.Errorf("without -mcp, /mcp = %d %s", status, body)
	}
	on := config.Config{MCP: true, AccessToken: "s3cret"}
	if status, body := send(on, ""); status != http.StatusUnauthorized {
		t.Errorf("without the token, /mcp = %d %s, want 401", status, body)
	}
	if status, body := send(on, "s3cret"); status != http.StatusOK || !strings.Contains(body, `"list_jobs"`) {
		t.Errorf("with the token, /mcp = %d %s", status, body)
	}
}
