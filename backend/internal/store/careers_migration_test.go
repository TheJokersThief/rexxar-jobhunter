package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCareersMigrationKeepsData(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.provider.DownTo(ctx, 15); err != nil {
		t.Fatalf("down: %v", err)
	}
	company, err := s.CreateCompany(ctx, NewCompany{Name: "Acme", ATSKind: Teamtailor, Slug: "jobs.acme.com"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPoll(ctx, company.ID, time.Now(), 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyPoll(ctx, company.ID, []FetchedJob{{ExternalID: "1", Payload: []byte(`{}`)}}, time.Now(), true, false); err != nil {
		t.Fatal(err)
	}

	if _, err := s.provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}

	if got, err := s.GetCompany(ctx, company.ID); err != nil || got != company {
		t.Fatalf("company = %+v, %v, want %+v", got, err, company)
	}
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM jobs":                                                       1,
		"SELECT COUNT(*) FROM company_poll_status":                                        1,
		"SELECT COUNT(*) FROM pragma_foreign_key_check":                                   0,
		"SELECT COUNT(*) FROM sqlite_schema WHERE name = 'data_version_companies_update'": 1,
		"SELECT COUNT(*) FROM sqlite_schema WHERE sql LIKE '%companies_copy%'":            0,
		"PRAGMA foreign_keys":                                                             1,
	} {
		var n int
		if err := s.conn.QueryRowContext(ctx, query).Scan(&n); err != nil || n != want {
			t.Errorf("%s = %d, %v, want %d", query, n, err, want)
		}
	}
	if _, err := s.CreateCompany(ctx, NewCompany{Name: "New", ATSKind: Careers, Slug: "careers.acme.com/sitemap.xml"}); err != nil {
		t.Errorf("create: %v", err)
	}
	if _, err := s.provider.DownTo(ctx, 15); err == nil {
		t.Error("the down migration dropped a careers Company")
	}
}
