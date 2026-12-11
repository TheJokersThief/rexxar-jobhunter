// Package store owns the SQLite database: how it is opened, migrated and queried.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // Registers the pure-Go "sqlite" driver, which needs no cgo.

	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store is an open, fully migrated database.
type Store struct {
	path     string // Absolute.
	conn     *sql.DB
	queries  *db.Queries
	provider *goose.Provider
	links    links
}

// BeforeMigrate runs before migrations change a database that already has a
// schema, of the given version. An error stops them.
type BeforeMigrate func(ctx context.Context, version int64, snapshot func(ctx context.Context, path string) error) error

// Open creates the database file and its directory if needed, then applies all
// pending migrations. The caller must call Close.
func Open(ctx context.Context, path string) (*Store, error) {
	return OpenWithBackup(ctx, path, nil)
}

// OpenWithBackup is Open with a function that can back up the database first.
// A nil before does nothing.
func OpenWithBackup(ctx context.Context, path string, before BeforeMigrate) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	// A URI keeps characters such as "?" in the path from being read as options.
	// A transaction takes the write lock when it starts. With a deferred one, a
	// read followed by a write fails with SQLITE_BUSY if another writer committed
	// in between, and busy_timeout does not retry that.
	dsn := url.URL{
		Scheme:   "file",
		Path:     abs,
		RawQuery: "_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)",
	}
	conn, err := openTraced(dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	s, err := migrate(ctx, conn, before)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	s.path = abs
	return s, nil
}

func migrate(ctx context.Context, conn *sql.DB, before BeforeMigrate) (*Store, error) {
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, dir)
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	s := &Store{conn: conn, queries: db.New(conn), provider: provider}
	if before != nil {
		if err := s.beforeMigrate(ctx, before); err != nil {
			return nil, fmt.Errorf("back up before migrations: %w", err)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return s, nil
}

func (s *Store) beforeMigrate(ctx context.Context, before BeforeMigrate) error {
	pending, err := s.provider.HasPending(ctx)
	if err != nil || !pending {
		return err
	}
	version, err := s.provider.GetDBVersion(ctx)
	// Version 0 is a new database, which holds nothing.
	if err != nil || version == 0 {
		return err
	}
	return before(ctx, version, s.Snapshot)
}

// Snapshot writes a consistent copy of the database to path, which must not
// exist. Readers and writers continue while it runs.
func (s *Store) Snapshot(ctx context.Context, path string) error {
	if _, err := s.conn.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("copy database: %w", err)
	}
	return nil
}

// Check reads from the database and returns the newest applied migration number.
func (s *Store) Check(ctx context.Context) (int64, error) {
	if _, err := s.queries.GetMetadata(ctx, "installed_at"); err != nil {
		return 0, fmt.Errorf("read metadata: %w", err)
	}
	version, err := s.provider.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}

// Close releases the database.
func (s *Store) Close() error {
	return s.conn.Close()
}
