// Package backup keeps a directory of copies of the database: one for each day,
// and one for the state before a migration.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

// Only a file with one of these names is ever removed, because the user can
// choose a directory that holds other files.
var (
	daily        = regexp.MustCompile(`^rexxar-daily-\d{8}\.db$`)
	preMigration = regexp.MustCompile(`^rexxar-premigration-\d{8}-v\d{5}\.db$`)
	// A process that is killed during a backup leaves its temporary files.
	leftover = regexp.MustCompile(`^\.rexxar-(daily|premigration)-[0-9v-]+\.db\.tmp(-journal)?$`)
)

// Snapshot writes a complete copy of the database to path, which does not exist.
type Snapshot = func(ctx context.Context, path string) error

// Dir is a backup directory. Daily backups and pre-migration backups are
// counted apart, so that one kind never pushes out the other.
type Dir struct {
	Path string
	// Keep is the number of backups of each kind that stay. It is 1 or more.
	Keep int
	Now  func() time.Time
}

// Daily makes the backup of today, in UTC, unless it is there.
func (d Dir) Daily(ctx context.Context, snapshot Snapshot) error {
	name := "rexxar-daily-" + d.today() + ".db"
	if _, err := os.Stat(filepath.Join(d.Path, name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return d.write(ctx, name, daily, snapshot)
}

// PreMigration makes a backup of a database at schema version. A start that
// failed in a migration is repeated, so a second backup of the same day and
// version replaces the first.
func (d Dir) PreMigration(ctx context.Context, version int64, snapshot Snapshot) error {
	name := fmt.Sprintf("rexxar-premigration-%s-v%05d.db", d.today(), version)
	return d.write(ctx, name, preMigration, snapshot)
}

// Run makes the daily backup now and then looks each hour whether one is due,
// until ctx ends. A failure is logged and tried again.
func (d Dir) Run(ctx context.Context, snapshot Snapshot) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := d.Daily(ctx, snapshot); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "daily backup", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (d Dir) today() string {
	return d.Now().UTC().Format("20060102")
}

// write puts the snapshot in a temporary file and then renames it, so that a
// file with the name of a backup is always complete.
func (d Dir) write(ctx context.Context, name string, kind *regexp.Regexp, snapshot Snapshot) (err error) {
	of := "daily"
	if kind == preMigration {
		of = "premigration"
	}
	ctx, op := telemetry.Start(ctx, "backup", "rexxar.backup.duration",
		[]attribute.KeyValue{attribute.String("rexxar.backup.kind", of)})
	defer func() { op.Done(ctx, err) }()
	if err := os.MkdirAll(d.Path, 0o700); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	temp := filepath.Join(d.Path, "."+name+".tmp")
	remove := func() {
		_ = os.Remove(temp)
		_ = os.Remove(temp + "-journal")
	}
	remove()
	defer remove()

	if err := snapshot(ctx, temp); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	// The database can hold private data.
	if err := os.Chmod(temp, 0o600); err != nil {
		return fmt.Errorf("protect backup: %w", err)
	}
	// SQLite does not sync the file that VACUUM INTO writes.
	if err := syncPath(temp); err != nil {
		return fmt.Errorf("sync backup: %w", err)
	}
	path := filepath.Join(d.Path, name)
	if err := os.Rename(temp, path); err != nil {
		return fmt.Errorf("name backup: %w", err)
	}
	if err := syncPath(d.Path); err != nil {
		return fmt.Errorf("sync backup directory: %w", err)
	}
	slog.InfoContext(ctx, "backup written", "path", path)

	// The backup is safe, so a failure to remove old ones is only a warning.
	if err := d.prune(kind, name); err != nil {
		slog.WarnContext(ctx, "remove old backups", "error", err)
	}
	return nil
}

// prune keeps the file that was just written whatever its name, and the newest
// of the others up to Keep in total.
func (d Dir) prune(kind *regexp.Regexp, written string) error {
	// ReadDir sorts by name, and the names sort from the oldest to the newest.
	entries, err := os.ReadDir(d.Path)
	if err != nil {
		return err
	}
	var backups, remove []string
	for _, entry := range entries {
		switch {
		case !entry.Type().IsRegular(), entry.Name() == written:
		case kind.MatchString(entry.Name()):
			backups = append(backups, entry.Name())
		case leftover.MatchString(entry.Name()):
			remove = append(remove, entry.Name())
		}
	}
	remove = append(remove, backups[:max(0, len(backups)-(d.Keep-1))]...)
	var failed error
	for _, name := range remove {
		failed = errors.Join(failed, os.Remove(filepath.Join(d.Path, name)))
	}
	return failed
}

func syncPath(path string) error {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}
