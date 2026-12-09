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
	conn     *sql.DB
	queries  *db.Queries
	provider *goose.Provider
}

// Open creates the database file and its directory if needed, then applies all
// pending migrations. The caller must call Close.
func Open(ctx context.Context, path string) (*Store, error) {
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
	conn, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	s, err := migrate(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

func migrate(ctx context.Context, conn *sql.DB) (*Store, error) {
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, dir)
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return &Store{conn: conn, queries: db.New(conn), provider: provider}, nil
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
