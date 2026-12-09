package main

import (
	"bufio"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// TestBinaryServesTheApp runs the server that Bazel builds and compares what it
// serves with the frontend build. Plain `go test` has neither, so it skips.
func TestBinaryServesTheApp(t *testing.T) {
	if os.Getenv("SERVER_BINARY") == "" {
		t.Skip("needs the Bazel build")
	}
	runfile := func(name string) string {
		return filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), os.Getenv(name))
	}
	base := start(t, runfile("SERVER_BINARY"), "-addr", "127.0.0.1:0", "-db", filepath.Join(t.TempDir(), "test.db"))

	get := func(path, host string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(body)
	}
	check := func(path, file string) string {
		t.Helper()
		want, err := fs.ReadFile(os.DirFS(runfile("FRONTEND_DIST")), file)
		if err != nil {
			t.Fatal(err)
		}
		if status, body := get(path, "localhost"); status != http.StatusOK || body != string(want) {
			t.Errorf("GET %s = %d with %d bytes, want 200 and %s", path, status, len(body), file)
		}
		return string(want)
	}

	index := check("/", "index.html")
	check("/jobs/5", "index.html")
	assets := regexp.MustCompile(`/(assets/[^"]+)`).FindAllStringSubmatch(index, -1)
	if len(assets) == 0 {
		t.Fatalf("index.html names no asset: %s", index)
	}
	for _, asset := range assets {
		check("/"+asset[1], asset[1])
	}
	if status, _ := get("/", "attacker.example"); status != http.StatusForbidden {
		t.Errorf("GET / with a foreign Host = %d, want 403", status)
	}
}

// start runs the server until the test ends, and returns its base URL.
func start(t *testing.T, binary string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...) //nolint:gosec // The test names the binary.
	output, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })

	listening := regexp.MustCompile(`listening addr=(\S+)`)
	lines := bufio.NewScanner(output)
	for lines.Scan() {
		if match := listening.FindStringSubmatch(lines.Text()); match != nil {
			go func() { _, _ = io.Copy(io.Discard, output) }()
			return "http://" + match[1]
		}
	}
	t.Fatal("the server stopped before it listened")
	return ""
}
