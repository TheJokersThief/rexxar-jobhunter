package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/config"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestNoAssessorWithoutAProviderAndAModel(t *testing.T) {
	for _, cfg := range []config.Config{{}, {LLMAPIKey: "k"}, {LLMProvider: "anthropic"}, {LLMModel: "m"}} {
		if service, err := assessService(cfg, nil); service != nil || err != nil {
			t.Error("an assessor without a provider and a model")
		}
	}
	if service, err := assessService(config.Config{LLMProvider: "openai", LLMModel: "m"}, nil); service == nil || err != nil {
		t.Error("no assessor with a provider and a model")
	}
}

func TestClaudeCLIMustBeInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := assessService(config.Config{LLMProvider: "claude-cli", LLMModel: "m"}, nil); err == nil {
		t.Error("no error without claude")
	}
}

// llm counts the calls that reach it.
func llm(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(server.Close)
	return server.URL, &calls
}

// seedAssess leaves an item behind, as a run with an LLM does.
func seedAssess(t *testing.T, path string) {
	t.Helper()
	seed(t, path)
	db, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := db.SetGoals(t.Context(), "remote"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.EnqueueAssess(t.Context(), 1, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
}

// TestBinaryKeepsAssessmentOffByDefault gives the server a key but no provider.
func TestBinaryKeepsAssessmentOffByDefault(t *testing.T) {
	if os.Getenv("SERVER_BINARY") == "" {
		t.Skip("needs the Bazel build")
	}
	binary := filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), os.Getenv("SERVER_BINARY"))
	path := filepath.Join(t.TempDir(), "test.db")
	seedAssess(t, path)
	t.Setenv("REXXAR_LLM_API_KEY", "key")

	base := start(t, binary, "-addr", "127.0.0.1:0", "-db", path)

	if status := post(t, base+"/rexxar.system.v1.SystemService/GetStatus", "{}"); strings.Contains(status, "assessmentEnabled") {
		t.Errorf("GetStatus = %s, want assessment off", status)
	}
	for method, body := range map[string]string{
		"GetOverview":   `{}`,
		"SetGoals":      `{"goals":"g"}`,
		"GetAssessment": `{"jobId":"1"}`,
		"AssessJob":     `{"jobId":"1"}`,
		"AssessRuleSet": `{}`,
	} {
		if got := post(t, base+"/rexxar.assess.v1.AssessService/"+method, body); !strings.Contains(got, `"failed_precondition"`) {
			t.Errorf("%s = %s, want failed_precondition", method, got)
		}
	}
	db, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if n, err := db.AssessWaiting(t.Context()); err != nil || n != 0 {
		t.Errorf("%d assess items wait (%v)", n, err)
	}
}

// TestBinaryCallsTheLLMWhenItIsSet shows that the server can reach the LLM, so
// the test above could see a call.
func TestBinaryCallsTheLLMWhenItIsSet(t *testing.T) {
	if os.Getenv("SERVER_BINARY") == "" {
		t.Skip("needs the Bazel build")
	}
	binary := filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), os.Getenv("SERVER_BINARY"))
	url, calls := llm(t)
	path := filepath.Join(t.TempDir(), "test.db")
	seedAssess(t, path)

	base := start(t, binary, "-addr", "127.0.0.1:0", "-db", path,
		"-llm-provider", "openai", "-llm-model", "m", "-llm-base-url", url)

	for deadline := time.Now().Add(30 * time.Second); calls.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no call to the LLM")
		}
	}
	if status := post(t, base+"/rexxar.system.v1.SystemService/GetStatus", "{}"); !strings.Contains(status, `"assessmentEnabled":true`) {
		t.Errorf("GetStatus = %s, want assessment on", status)
	}
}
