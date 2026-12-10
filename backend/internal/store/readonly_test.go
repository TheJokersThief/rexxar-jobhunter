package store_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const series = "WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c) "

func openReadOnlyTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(t.Context(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, dir
}

func TestQueryReadOnlyReturnsColumnsAndRows(t *testing.T) {
	s, _ := openReadOnlyTestStore(t)
	got, err := s.QueryReadOnly(t.Context(), "SELECT 1 AS n")
	if err != nil {
		t.Fatal(err)
	}
	want := store.QueryResult{Columns: []string{"n"}, Rows: [][]any{{int64(1)}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestQueryReadOnlyChangesNothing(t *testing.T) {
	s, dir := openReadOnlyTestStore(t)
	other := filepath.Join(dir, "other.db")
	const count = "SELECT count(*) FROM app_metadata"
	before, err := s.QueryReadOnly(t.Context(), count)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"DELETE FROM app_metadata",
		"ATTACH '" + other + "' AS o",
		"VACUUM INTO '" + other + "'",
		"PRAGMA query_only=0; DELETE FROM app_metadata",
		"SELECT randomblob(100000000)",
	} {
		if _, err := s.QueryReadOnly(t.Context(), statement); err == nil {
			t.Errorf("%s: no error", statement)
		}
	}
	after, err := s.QueryReadOnly(t.Context(), count)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, before) {
		t.Errorf("rows changed from %v to %v", before.Rows, after.Rows)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Errorf("a statement made a file: %v", err)
	}
}

func TestQueryReadOnlyRefusesSideEffects(t *testing.T) {
	s, dir := openReadOnlyTestStore(t)
	for _, statement := range []string{
		"PRAGMA temp_store_directory='" + dir + "'",
		"PRAGMA hard_heap_limit=1000",
		"PRAGMA soft_heap_limit=1000",
		"PRAGMA temp_store=2",
		"PRAGMA query_only=0; CREATE TEMP TABLE t(x); SELECT 1",
		"CREATE TEMP VIEW v AS SELECT 1",
		"BEGIN",
		"SELECT 1 WHERE 'a' LIKE printf('%.*c', 101, '%')",
		"SELECT " + strings.Repeat("1,", 100) + "1",
	} {
		if _, err := s.QueryReadOnly(t.Context(), statement); err == nil {
			t.Errorf("%.80s: no error", statement)
		}
	}
	for _, statement := range []string{
		"PRAGMA table_info(app_metadata)",
		"SELECT name FROM pragma_table_info('app_metadata')",
		"SELECT value FROM json_each('[1]')",
		series + "SELECT count(*) FROM (SELECT x FROM c LIMIT 3)",
		"SELECT name FROM sqlite_master WHERE name LIKE 'app%'",
	} {
		if got, err := s.QueryReadOnly(t.Context(), statement); err != nil || len(got.Rows) == 0 {
			t.Errorf("%s: %v, %v", statement, got.Rows, err)
		}
	}
}

func TestQueryReadOnlyLimits(t *testing.T) {
	s, _ := openReadOnlyTestStore(t)
	for _, tc := range []struct {
		name, statement string
		rows            int
		truncated       bool
	}{
		{"at row limit", series + "SELECT x FROM c LIMIT 1000", 1000, false},
		{"over row limit", series + "SELECT x FROM c", 1000, true},
		{"over byte limit", series + "SELECT printf('%.*c', 300000, 'a') FROM c LIMIT 10", 3, true},
		{"one value over byte limit", "SELECT zeroblob(2000000)", 0, true},
	} {
		got, err := s.QueryReadOnly(t.Context(), tc.statement)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(got.Rows) != tc.rows || got.Truncated != tc.truncated {
			t.Errorf("%s: %d rows, truncated %v; want %d, %v", tc.name, len(got.Rows), got.Truncated, tc.rows, tc.truncated)
		}
	}
}

func TestQueryReadOnlyStopsAtDeadline(t *testing.T) {
	s, _ := openReadOnlyTestStore(t)
	for _, statement := range []string{
		series + "SELECT count(*) FROM c",
		// The first row comes at once; the search for the second never ends.
		series + "SELECT x FROM c WHERE x = 1",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		start := time.Now()
		_, err := s.QueryReadOnly(ctx, statement)
		cancel()
		if err == nil {
			t.Errorf("%s: no error", statement)
		}
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Errorf("%s: took %v", statement, elapsed)
		}
	}
}

func TestSchema(t *testing.T) {
	s, _ := openReadOnlyTestStore(t)
	got, err := s.Schema(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].Name != "app_metadata" || !strings.HasPrefix(got[0].SQL, "CREATE TABLE app_metadata (") {
		t.Fatalf("first table = %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Name >= got[i].Name {
			t.Errorf("not sorted: %s before %s", got[i-1].Name, got[i].Name)
		}
	}
}
