package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestMoreBoardsMigrationKeepsData(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.provider.DownTo(ctx, 13); err != nil {
		t.Fatalf("down: %v", err)
	}
	company, err := s.CreateCompany(ctx, NewCompany{Name: "Acme", ATSKind: Personio, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPoll(ctx, company.ID, time.Now(), 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyPoll(ctx, company.ID, []FetchedJob{{ExternalID: "1", Payload: []byte(`{}`)}}, time.Now(), true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCompany(ctx, NewCompany{Name: "No", ATSKind: Workday, Slug: "no"}); err == nil {
		t.Fatal("the old schema accepted workday")
	}

	if _, err := s.provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}

	got, err := s.GetCompany(ctx, company.ID)
	if err != nil || got != company {
		t.Fatalf("company = %+v, %v, want %+v", got, err, company)
	}
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM jobs": 1,
		"SELECT COUNT(*) FROM sqlite_schema WHERE sql LIKE 'CREATE TABLE companies (%'":          1,
		"SELECT COUNT(*) FROM company_poll_status":                                               1,
		"SELECT COUNT(*) FROM pragma_foreign_key_check":                                          0,
		"SELECT COUNT(*) FROM sqlite_schema WHERE name = 'data_version_companies_update'":        1,
		"SELECT COUNT(*) FROM sqlite_schema WHERE sql LIKE '%companies_copy%'":                   0,
		"SELECT COUNT(*) FROM sqlite_schema WHERE name IN ('jobs') AND sql LIKE '%companies (%'": 1,
	} {
		var n int
		if err := s.conn.QueryRowContext(ctx, query).Scan(&n); err != nil || n != want {
			t.Errorf("%s = %d, %v, want %d", query, n, err, want)
		}
	}
	// The connection that ran the migration enforces foreign keys again.
	var on int
	if err := s.conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&on); err != nil || on != 1 {
		t.Errorf("foreign_keys = %d, %v", on, err)
	}
	if _, err := s.conn.ExecContext(ctx, "DELETE FROM companies"); err == nil {
		t.Error("a Company with Jobs was deleted")
	}
	for _, kind := range []ATSKind{Workable, SmartRecruiters, Workday} {
		if _, err := s.CreateCompany(ctx, NewCompany{Name: "New", ATSKind: kind, Slug: "new"}); err != nil {
			t.Errorf("create %s: %v", kind, err)
		}
	}
	if _, err := s.CreateCompany(ctx, NewCompany{Name: "Again", ATSKind: Personio, Slug: "acme"}); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate = %v", err)
	}
}
