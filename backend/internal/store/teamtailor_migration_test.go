package store

import (
	"path/filepath"
	"testing"
)

func TestTeamtailorMigrationKeepsData(t *testing.T) {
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
	if _, err := s.CreateCompany(ctx, NewCompany{Name: "No", ATSKind: Teamtailor, Slug: "no.example.com"}); err == nil {
		t.Fatal("the old schema accepted teamtailor")
	}
	if _, err := s.provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got, err := s.GetCompany(ctx, company.ID); err != nil || got != company {
		t.Fatalf("company = %+v, %v, want %+v", got, err, company)
	}
	if _, err := s.CreateCompany(ctx, NewCompany{Name: "New", ATSKind: Teamtailor, Slug: "jobs.example.com"}); err != nil {
		t.Errorf("create: %v", err)
	}
	if _, err := s.provider.DownTo(ctx, 14); err == nil {
		t.Error("the down migration dropped a Teamtailor Company")
	}
}
