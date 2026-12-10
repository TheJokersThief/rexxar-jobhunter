package backup_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/backup"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func write(content string) func(context.Context, string) error {
	return func(_ context.Context, path string) error {
		// Create uses the default mode, as SQLite does. The backup must restrict it.
		file, err := os.Create(filepath.Clean(path))
		if err != nil {
			return err
		}
		_, err = file.WriteString(content)
		return errors.Join(err, file.Close())
	}
}

func day(n int) func() time.Time {
	return func() time.Time { return time.Date(2026, 12, n, 12, 0, 0, 0, time.UTC) }
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDailyOnceADay(t *testing.T) {
	d := backup.Dir{Path: filepath.Join(t.TempDir(), "new", "backups"), Keep: 7, Now: day(1)}
	for _, content := range []string{"first", "second"} {
		if err := d.Daily(t.Context(), write(content)); err != nil {
			t.Fatal(err)
		}
	}
	if got := names(t, d.Path); !slices.Equal(got, []string{"rexxar-daily-20261201.db"}) {
		t.Fatalf("files = %v", got)
	}
	path := filepath.Join(d.Path, "rexxar-daily-20261201.db")
	if got := read(t, path); got != "first" {
		t.Errorf("content = %q, want the first backup", got)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v, want 600", info.Mode(), err)
	}
}

func TestKeepsTheNewestAndForeignFiles(t *testing.T) {
	dir := t.TempDir()
	foreign := []string{
		"notes.txt", "rexxar.db", "rexxar-daily-20200101.db.bak", "rexxar-daily-old.db",
		"my-rexxar-daily-20200101.db", ".other.tmp",
	}
	for _, name := range foreign {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A directory with the name of a backup is not a backup.
	if err := os.Mkdir(filepath.Join(dir, "rexxar-daily-20200102.db"), 0o700); err != nil {
		t.Fatal(err)
	}
	// A process that was killed left this.
	leftover := filepath.Join(dir, ".rexxar-daily-20201231.db.tmp")
	if err := os.WriteFile(leftover, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	d := backup.Dir{Path: dir, Keep: 2, Now: day(1)}
	if err := d.PreMigration(t.Context(), 7, write("x")); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 4; n++ {
		d.Now = day(n)
		if err := d.Daily(t.Context(), write("x")); err != nil {
			t.Fatal(err)
		}
	}

	want := append(slices.Clone(foreign), "rexxar-daily-20200102.db",
		"rexxar-daily-20261203.db", "rexxar-daily-20261204.db",
		// Daily backups do not push out the backup of before a migration.
		"rexxar-premigration-20261201-v00007.db")
	slices.Sort(want)
	if got := names(t, dir); !slices.Equal(got, want) {
		t.Errorf("files = %v\nwant %v", got, want)
	}
}

// A start that fails in a migration is repeated. It must not add a file each
// time, and the newest data must be in the file.
func TestRepeatedPreMigrationReplaces(t *testing.T) {
	d := backup.Dir{Path: t.TempDir(), Keep: 7, Now: day(1)}
	for _, content := range []string{"first", "second"} {
		if err := d.PreMigration(t.Context(), 7, write(content)); err != nil {
			t.Fatal(err)
		}
	}
	got := names(t, d.Path)
	if len(got) != 1 || read(t, filepath.Join(d.Path, got[0])) != "second" {
		t.Errorf("files = %v, want one with the second content", got)
	}
}

func TestFailureLeavesNoFile(t *testing.T) {
	d := backup.Dir{Path: t.TempDir(), Keep: 7, Now: day(1)}
	if err := d.PreMigration(t.Context(), 7, write("good")); err != nil {
		t.Fatal(err)
	}
	failing := errors.New("disk full")
	half := func(ctx context.Context, path string) error {
		_ = write("half")(ctx, path)
		return failing
	}
	if err := d.Daily(t.Context(), half); !errors.Is(err, failing) {
		t.Errorf("Daily = %v, want %v", err, failing)
	}
	if err := d.PreMigration(t.Context(), 7, half); !errors.Is(err, failing) {
		t.Errorf("PreMigration = %v, want %v", err, failing)
	}
	got := names(t, d.Path)
	if len(got) != 1 || read(t, filepath.Join(d.Path, got[0])) != "good" {
		t.Errorf("files = %v, want only the good one", got)
	}
}

func TestDailyBackupRestores(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "rexxar.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.CreateCompany(ctx, store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"}); err != nil {
		t.Fatal(err)
	}
	d := backup.Dir{Path: t.TempDir(), Keep: 7, Now: day(1)}
	if err := d.Daily(ctx, db.Snapshot); err != nil {
		t.Fatal(err)
	}

	// Restore is a copy of the file to the place of the database.
	path := filepath.Join(t.TempDir(), "rexxar.db")
	if err := os.WriteFile(path, []byte(read(t, filepath.Join(d.Path, "rexxar-daily-20261201.db"))), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restored.Close() })
	companies, err := restored.ListCompanies(ctx)
	if err != nil || len(companies) != 1 {
		t.Errorf("companies = %+v, %v", companies, err)
	}
}

func TestRunBacksUpAtOnce(t *testing.T) {
	d := backup.Dir{Path: t.TempDir(), Keep: 7, Now: day(1)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.Run(ctx, func(ctx context.Context, path string) error {
			defer cancel()
			return write("x")(ctx, path)
		})
	}()
	<-done
	if got := names(t, d.Path); len(got) != 1 {
		t.Errorf("files = %v, want one", got)
	}
}

// The new backup can have a name that sorts before the old ones: the clock was
// set back, or an older schema version was restored. It must still stay.
func TestPruneKeepsTheNewBackup(t *testing.T) {
	d := backup.Dir{Path: t.TempDir(), Keep: 1, Now: day(2)}
	if err := d.PreMigration(t.Context(), 8, write("x")); err != nil {
		t.Fatal(err)
	}
	d.Now = day(1)
	if err := d.PreMigration(t.Context(), 7, write("x")); err != nil {
		t.Fatal(err)
	}
	if got := names(t, d.Path); !slices.Equal(got, []string{"rexxar-premigration-20261201-v00007.db"}) {
		t.Errorf("files = %v, want the backup just made", got)
	}
}
