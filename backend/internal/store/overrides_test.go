package store

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/db"
)

// newOverrideFixture opens a store and inserts one Job directly through the
// generated queries, so the test does not depend on the Job ingest code.
func newOverrideFixture(t *testing.T) (*Store, int64) {
	t.Helper()
	ctx := t.Context()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	now := time.Now().UTC().Format(time.RFC3339)
	company, err := s.queries.CreateCompany(ctx, db.CreateCompanyParams{
		Name: "Stripe", AtsKind: "greenhouse", Slug: "stripe", Enabled: 1, CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	job, err := s.queries.InsertJob(ctx, db.InsertJobParams{
		CompanyID: company.ID, ExternalID: "1", Url: "https://example.com/1", SeenAt: now,
	})
	if err != nil {
		t.Fatalf("InsertJob: %v", err)
	}
	return s, job.ID
}

func TestOverridesDefault(t *testing.T) {
	s, jobID := newOverrideFixture(t)
	got, err := s.GetJobOverrides(t.Context(), jobID)
	if err != nil {
		t.Fatalf("GetJobOverrides: %v", err)
	}
	if !reflect.DeepEqual(got, JobOverrides{}) {
		t.Errorf("got %+v, want zero value", got)
	}
}

func TestOverridesIndependent(t *testing.T) {
	s, jobID := newOverrideFixture(t)
	ctx := t.Context()
	if err := s.SetJobWorkModeOverride(ctx, jobID, "remote"); err != nil {
		t.Fatalf("SetJobWorkModeOverride: %v", err)
	}
	if err := s.SetJobIgnored(ctx, jobID, true); err != nil {
		t.Fatalf("SetJobIgnored: %v", err)
	}
	got, err := s.GetJobOverrides(ctx, jobID)
	if err != nil {
		t.Fatalf("GetJobOverrides: %v", err)
	}
	if !got.Ignored || got.WorkMode != "remote" {
		t.Errorf("got %+v, want ignored with work mode remote", got)
	}

	if err := s.SetJobWorkModeOverride(ctx, jobID, ""); err != nil {
		t.Fatalf("clear work mode: %v", err)
	}
	got, _ = s.GetJobOverrides(ctx, jobID)
	if !got.Ignored || got.WorkMode != "" {
		t.Errorf("after clear got %+v, want ignored with empty work mode", got)
	}
}

func TestDismissIdempotent(t *testing.T) {
	s, jobID := newOverrideFixture(t)
	ctx := t.Context()
	for range 2 {
		if err := s.DismissRedFlag(ctx, jobID, "rockstar"); err != nil {
			t.Fatalf("DismissRedFlag: %v", err)
		}
	}
	got, err := s.GetJobOverrides(ctx, jobID)
	if err != nil {
		t.Fatalf("GetJobOverrides: %v", err)
	}
	if want := []string{"rockstar"}; !reflect.DeepEqual(got.DismissedRedFlags, want) {
		t.Errorf("DismissedRedFlags = %v, want %v", got.DismissedRedFlags, want)
	}
}

func TestOverridesUnknownJob(t *testing.T) {
	s, _ := newOverrideFixture(t)
	ctx := t.Context()
	if err := s.SetJobIgnored(ctx, 999, true); err == nil {
		t.Error("SetJobIgnored on unknown job succeeded, want foreign key error")
	}
	if err := s.SetJobWorkModeOverride(ctx, 999, "remote"); err == nil {
		t.Error("SetJobWorkModeOverride on unknown job succeeded, want foreign key error")
	}
	if err := s.DismissRedFlag(ctx, 999, "x"); err == nil {
		t.Error("DismissRedFlag on unknown job succeeded, want foreign key error")
	}
}
