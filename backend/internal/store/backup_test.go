package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSnapshotRestoresWhileWritersContinue(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	company, err := s.CreateCompany(ctx, NewCompany{Name: "Acme", ATSKind: Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 200 {
			job := FetchedJob{ExternalID: fmt.Sprint(i), URL: "https://x", Payload: []byte(`{}`)}
			if _, err := s.UpsertJob(ctx, company.ID, job, time.Now()); err != nil {
				t.Errorf("write: %v", err)
				return
			}
		}
	})
	// A quote and a "?" in the path must stay part of the file name.
	copyPath := filepath.Join(t.TempDir(), "it's a copy?.db")
	if err := s.Snapshot(ctx, copyPath); err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	wg.Wait()

	restored, err := Open(ctx, copyPath)
	if err != nil {
		t.Fatalf("open the copy: %v", err)
	}
	t.Cleanup(func() { _ = restored.Close() })
	companies, err := restored.ListCompanies(ctx)
	if err != nil || len(companies) != 1 || companies[0].Name != "Acme" {
		t.Errorf("companies in the copy = %+v, %v", companies, err)
	}
}

func TestBeforeMigrate(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "t.db")
	var versions []int64
	record := func(ctx context.Context, version int64, snapshot func(context.Context, string) error) error {
		versions = append(versions, version)
		return snapshot(ctx, filepath.Join(t.TempDir(), "before.db"))
	}
	open := func(before BeforeMigrate) *Store {
		t.Helper()
		s, err := OpenWithBackup(ctx, path, before)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	s := open(record) // A new database has nothing to back up.
	if _, err := s.provider.DownTo(ctx, 6); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	failing := errors.New("disk full")
	_, err := OpenWithBackup(ctx, path, func(context.Context, int64, func(context.Context, string) error) error {
		return failing
	})
	if !errors.Is(err, failing) {
		t.Fatalf("Open with a failed backup = %v, want %v", err, failing)
	}

	// The failed start did not migrate, so this one still sees version 6.
	_ = open(record).Close()
	_ = open(record).Close() // Nothing is pending.
	if len(versions) != 1 || versions[0] != 6 {
		t.Errorf("backed up versions %v, want [6]", versions)
	}
}
