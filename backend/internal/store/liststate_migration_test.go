package store

import (
	"path/filepath"
	"testing"
)

func TestListStateMigrationOnExistingDatabase(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.provider.DownTo(ctx, 6); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := s.conn.ExecContext(ctx,
		`INSERT INTO rule_sets (name, document, is_default) VALUES ('old', '{"name":"old","schemaVersion":1}', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	set, err := s.GetDefaultRuleSet(ctx)
	if err != nil || set.LastViewed.IsZero() {
		t.Fatalf("set = %+v, %v", set, err)
	}
}
