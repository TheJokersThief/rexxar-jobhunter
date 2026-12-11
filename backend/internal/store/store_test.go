package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestOpenMigratesAndReopens(t *testing.T) {
	// The odd directory name guards against the path being parsed as URI options.
	path := filepath.Join(t.TempDir(), "new dir?#%", "test.db")

	for _, attempt := range []string{"first open", "reopen"} {
		s, err := store.Open(t.Context(), path)
		if err != nil {
			t.Fatalf("%s: Open: %v", attempt, err)
		}
		version, err := s.Check(t.Context())
		if err != nil {
			t.Fatalf("%s: Check: %v", attempt, err)
		}
		if version != 13 {
			t.Errorf("%s: schema version = %d, want 13", attempt, version)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("%s: Close: %v", attempt, err)
		}
	}

	if _, err := os.Stat(path); err != nil {
		t.Errorf("database is not at the requested path: %v", err)
	}
}
