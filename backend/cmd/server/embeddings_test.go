package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/config"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// seed makes a database that has everything which could tempt the server to
// turn embeddings on: a Job with text, and a Rule Set with the similarity Rule.
func seed(t *testing.T, path string) (jobID string) {
	t.Helper()
	db, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	company, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	// A disabled Company is not polled, so the test makes no call to a board.
	if err := db.SetCompanyEnabled(t.Context(), company.ID, false); err != nil {
		t.Fatal(err)
	}
	job, err := db.UpsertJob(t.Context(), company.ID,
		store.FetchedJob{ExternalID: "1", Payload: []byte(`{}`)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	err = db.SaveNormalized(t.Context(), job.JobID, normalize.Version, "in",
		store.NormalizedJob{Title: "Engineer", Description: "Build things", EmploymentType: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.CreateRuleSet(t.Context(), &rulesv1.RuleSet{Name: "similar", SchemaVersion: 1, Rules: []*rulesv1.Rule{{
		Kind: rulesv1.RuleKind_RULE_KIND_REQUIRE,
		Criterion: &rulesv1.Rule_SimilarToStarred{
			SimilarToStarred: &rulesv1.SimilarityCriterion{MinSimilarity: 0.8},
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	// An item that a run with embeddings on left behind.
	if _, err := db.Enqueue(t.Context(), store.EmbedKind, `{"job_id":1}`, "embed:1", time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	return "1"
}

// proxy counts the connections that the server tries to make to the model host.
// It refuses them, so no test downloads from the network.
func proxy(t *testing.T) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Host, "huggingface.co") {
			calls.Add(1)
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(server.Close)
	t.Setenv("HTTPS_PROXY", server.URL)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	return &calls
}

func post(t *testing.T, url, body string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func queuedEmbeds(t *testing.T, path string) bool {
	t.Helper()
	db, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	_, err = db.ClaimWorkItem(t.Context(), []string{store.EmbedKind}, time.Now().Add(time.Hour), time.Minute)
	return err == nil
}

func TestNoClusteringWithoutTheSwitch(t *testing.T) {
	if clusterService(config.Config{ModelPath: "dir"}, nil) != nil {
		t.Error("a cluster service without embeddings")
	}
	if clusterService(config.Config{Embeddings: true}, nil) == nil {
		t.Error("no cluster service with embeddings")
	}
}

// TestBinaryKeepsEmbeddingsOffByDefault gives the server a model directory but
// not the switch. Nothing of the embeddings may happen.
func TestBinaryKeepsEmbeddingsOffByDefault(t *testing.T) {
	if os.Getenv("SERVER_BINARY") == "" {
		t.Skip("needs the Bazel build")
	}
	binary := filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), os.Getenv("SERVER_BINARY"))
	calls := proxy(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	job := seed(t, path)
	modelDir := t.TempDir()
	t.Setenv("REXXAR_MODEL_PATH", modelDir)

	base := start(t, binary, "-addr", "127.0.0.1:0", "-db", path, "-model-path", modelDir)

	if status := post(t, base+"/rexxar.system.v1.SystemService/GetStatus", "{}"); strings.Contains(status, "embeddingsEnabled") {
		t.Errorf("GetStatus = %s, want embeddings off", status)
	}
	for method, body := range map[string]string{
		"SetJobStarred":   `{"id":"` + job + `","starred":true}`,
		"ListSimilarJobs": `{"id":"` + job + `"}`,
		"ListClusters":    `{}`,
	} {
		if got := post(t, base+"/rexxar.job.v1.JobService/"+method, body); !strings.Contains(got, `"failed_precondition"`) {
			t.Errorf("%s = %s, want failed_precondition", method, got)
		}
	}
	// With embeddings on, the download starts and the items are queued at once
	// after the model loads, so a second is enough to see an attempt.
	time.Sleep(time.Second)
	if n := calls.Load(); n != 0 {
		t.Errorf("%d connections to the model host, want none", n)
	}
	if queuedEmbeds(t, path) {
		t.Error("an embed item waits")
	}
	for _, empty := range []string{modelDir, filepath.Join(dir, "models")} {
		if entries, err := os.ReadDir(empty); err == nil && len(entries) > 0 {
			t.Errorf("%s holds %d entries, want no download", empty, len(entries))
		}
	}
}

// TestBinaryDownloadsOnlyWithTheSwitch shows that the check above can see a
// download, and that a download which fails does not stop the server.
func TestBinaryDownloadsOnlyWithTheSwitch(t *testing.T) {
	if os.Getenv("SERVER_BINARY") == "" {
		t.Skip("needs the Bazel build")
	}
	binary := filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), os.Getenv("SERVER_BINARY"))
	calls := proxy(t)
	path := filepath.Join(t.TempDir(), "test.db")
	seed(t, path)
	t.Setenv("REXXAR_EMBEDDINGS", "true")

	base := start(t, binary, "-addr", "127.0.0.1:0", "-db", path)

	for deadline := time.Now().Add(30 * time.Second); calls.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no connection to the model host")
		}
	}
	if status := post(t, base+"/rexxar.system.v1.SystemService/GetStatus", "{}"); !strings.Contains(status, `"embeddingsEnabled":true`) {
		t.Errorf("GetStatus = %s, want embeddings on", status)
	}
}
