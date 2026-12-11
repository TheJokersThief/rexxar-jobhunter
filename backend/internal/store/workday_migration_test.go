package store

import (
	"path/filepath"
	"testing"
)

func TestWorkdayMigrationKeepsData(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.provider.DownTo(ctx, 14); err != nil {
		t.Fatalf("down: %v", err)
	}
	company, err := s.CreateCompany(ctx, NewCompany{Name: "Acme", ATSKind: Workable, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	workday := NewCompany{Name: "New", ATSKind: Workday, Slug: "new/wd1/x"}
	if _, err := s.CreateCompany(ctx, workday); err == nil {
		t.Fatal("the old schema accepted workday")
	}

	if _, err := s.provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}

	got, err := s.GetCompany(ctx, company.ID)
	if err != nil || got != company {
		t.Fatalf("company = %+v, %v, want %+v", got, err, company)
	}
	if _, err := s.CreateCompany(ctx, workday); err != nil {
		t.Errorf("create: %v", err)
	}
	if _, err := s.provider.DownTo(ctx, 14); err == nil {
		t.Error("a down migration dropped a Workday Company")
	}
}
