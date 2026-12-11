package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/config"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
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

// TestEveryCallNeedsTheToken reads the services from the registered protos, so
// that a service which is added later is tested too.
func TestEveryCallNeedsTheToken(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	local, err := store.OpenTelemetry(t.Context(), filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = local.Close() })
	handler := routes(config.Config{AccessToken: "s3cret"}, db, &ats.Client{BaseURL: "http://127.0.0.1:0"}, nil, nil, local)

	send := func(method, target, token string) (int, string) {
		req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res.Code, res.Body.String()
	}
	check := func(method, target string) {
		t.Helper()
		for _, token := range []string{"", "wrong"} {
			status, body := send(method, target, token)
			if status != http.StatusUnauthorized || !strings.Contains(body, `"unauthenticated"`) {
				t.Errorf("%s %s with token %q = %d %s, want unauthenticated", method, target, token, status, body)
			}
		}
		if status, body := send(method, target, "s3cret"); status == http.StatusUnauthorized {
			t.Errorf("%s %s with the token = %d %s", method, target, status, body)
		}
	}

	services := 0
	protoregistry.GlobalFiles.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(file.Package()), "rexxar.") {
			return true
		}
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			services++
			for j := range service.Methods().Len() {
				method := service.Methods().Get(j)
				path := fmt.Sprintf("/%s/%s", service.FullName(), method.Name())
				check(http.MethodPost, path)
				options, _ := method.Options().(*descriptorpb.MethodOptions)
				if options.GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS {
					check(http.MethodGet, path+"?connect=v1&encoding=json&message=%7B%7D")
				}
			}
		}
		return true
	})
	if services != 7 {
		t.Errorf("tested %d services, want 7", services)
	}
}

// TestBinaryNeedsTheToken starts the server with a token from a file.
func TestBinaryNeedsTheToken(t *testing.T) {
	if os.Getenv("SERVER_BINARY") == "" {
		t.Skip("needs the Bazel build")
	}
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REXXAR_ACCESS_TOKEN_FILE", tokenFile)
	// The variable overrides the flag, which would not let the server listen.
	t.Setenv("REXXAR_ADDR", "127.0.0.1:0")
	binary := filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), os.Getenv("SERVER_BINARY"))
	base := start(t, binary, "-addr", "192.0.2.1:1", "-db", filepath.Join(t.TempDir(), "test.db"))

	for token, want := range map[string]int{"": http.StatusUnauthorized, "s3cret": http.StatusOK} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			base+"/rexxar.system.v1.SystemService/GetStatus", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("GetStatus with token %q = %d, want %d", token, res.StatusCode, want)
		}
	}
}

// start runs the server until the test ends, and returns its base URL.
func start(t *testing.T, binary string, args ...string) string {
	t.Helper()
	// The Polls of the starting list would call the real job boards.
	args = append([]string{"-seed-companies=false"}, args...)
	cmd := exec.CommandContext(t.Context(), binary, args...) //nolint:gosec // The test names the binary.
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })

	// Each line of the log is one JSON object.
	lines := bufio.NewScanner(output)
	for lines.Scan() {
		var entry struct{ Msg, Addr string }
		if err := json.Unmarshal(lines.Bytes(), &entry); err != nil {
			t.Fatalf("log line %q: %v", lines.Text(), err)
		}
		if entry.Msg == "listening" {
			go func() { _, _ = io.Copy(io.Discard, output) }()
			return "http://" + entry.Addr
		}
	}
	t.Fatal("the server stopped before it listened")
	return ""
}
