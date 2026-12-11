package bge

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

var content = bytes.Repeat([]byte("model bytes "), 1000)

func pinned() file {
	sum := sha256.Sum256(content)
	return file{name: "onnx/model.onnx", size: int64(len(content)), sha256: hex.EncodeToString(sum[:])}
}

type server struct {
	*httptest.Server
	ranges []string
}

// serve answers every request with handle and records the Range headers.
func serve(t *testing.T, handle http.HandlerFunc) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.ranges = append(s.ranges, r.Header.Get("Range"))
		handle(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func whole(w http.ResponseWriter, r *http.Request) {
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

func pull(t *testing.T, s *server, dir string) error {
	t.Helper()
	return download(t.Context(), s.Client(), s.URL, dir, []file{pinned()})
}

func final(dir string) string { return filepath.Join(dir, "onnx", "model.onnx") }

func wantFile(t *testing.T, dir string) {
	t.Helper()
	got, err := os.ReadFile(final(dir))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("file = %d bytes, %v", len(got), err)
	}
	if _, err := os.Stat(final(dir) + ".part"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a partial file is left: %v", err)
	}
}

func TestDownloadOnce(t *testing.T) {
	s, dir := serve(t, whole), t.TempDir()
	for range 2 {
		if err := pull(t, s, dir); err != nil {
			t.Fatal(err)
		}
	}
	wantFile(t, dir)
	if len(s.ranges) != 1 {
		t.Errorf("%d requests, want 1", len(s.ranges))
	}
}

func TestDownloadResumes(t *testing.T) {
	broken := true
	s := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if broken {
			// The connection drops after the first 100 bytes.
			w.Header().Set("Content-Length", strconv.Itoa(len(content)))
			_, _ = w.Write(content[:100])
			return
		}
		whole(w, r)
	})
	dir := t.TempDir()
	if pull(t, s, dir) == nil {
		t.Fatal("a broken download succeeded")
	}
	if _, err := os.Stat(final(dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the final file is there too early: %v", err)
	}
	broken = false
	// A new call is what a restart does.
	if err := pull(t, s, dir); err != nil {
		t.Fatal(err)
	}
	wantFile(t, dir)
	if s.ranges[1] != "bytes=100-" {
		t.Errorf("Range = %q", s.ranges[1])
	}
}

func TestDownloadRejects(t *testing.T) {
	for name, body := range map[string][]byte{
		"wrong content": bytes.ToUpper(content),
		"too large":     append(bytes.Clone(content), 'x'),
	} {
		s := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) })
		dir := t.TempDir()
		if pull(t, s, dir) == nil {
			t.Errorf("%s: accepted", name)
		}
		for _, path := range []string{final(dir), final(dir) + ".part"} {
			if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s: %s is left", name, path)
			}
		}
	}
}

func TestDownloadReplacesADamagedFile(t *testing.T) {
	s, dir := serve(t, whole), t.TempDir()
	if err := os.MkdirAll(filepath.Dir(final(dir)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(final(dir), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := pull(t, s, dir); err != nil {
		t.Fatal(err)
	}
	wantFile(t, dir)
}

func TestDownloadReportsStatus(t *testing.T) {
	s := serve(t, http.NotFound)
	if pull(t, s, t.TempDir()) == nil {
		t.Error("a missing file is accepted")
	}
}

func TestDownloadNamesTheApp(t *testing.T) {
	var got string
	s := serve(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.UserAgent()
		whole(w, r)
	})
	if err := pull(t, s, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got != "rexxar-jobhunter" {
		t.Errorf("User-Agent %q", got)
	}
}
