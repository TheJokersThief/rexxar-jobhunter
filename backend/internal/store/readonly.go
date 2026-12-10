package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"reflect"
	"time"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Limits of one read-only query.
const (
	readOnlyMaxRows     = 1000
	readOnlyMaxBytes    = 1 << 20
	readOnlyMaxValueLen = 4 << 20
	readOnlyTimeout     = 10 * time.Second
)

// QueryResult holds the rows of a read-only query. Truncated means that a limit
// cut the rows.
type QueryResult struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated bool     `json:"truncated"`
}

// TableSchema is the definition of one table or view.
type TableSchema struct {
	Name, SQL string
}

// QueryReadOnly runs a statement that comes from outside the application. It
// cannot change the database or make a file, and its time and size are limited.
func (s *Store) QueryReadOnly(ctx context.Context, statement string) (QueryResult, error) {
	ctx, cancel := context.WithTimeout(ctx, readOnlyTimeout)
	defer cancel()
	conn, closeConn, err := s.readOnlyConn(ctx)
	if err != nil {
		return QueryResult{}, err
	}
	defer closeConn()

	var handle uintptr
	if err := conn.Raw(func(driverConn any) error {
		// The driver does not export the SQLite handle.
		handle = uintptr(reflect.ValueOf(driverConn).Elem().FieldByName("db").Uint())
		return nil
	}); err != nil {
		return QueryResult{}, fmt.Errorf("open database read-only: %w", err)
	}

	rows, err := conn.QueryContext(ctx, statement)
	if err != nil {
		return QueryResult{}, fmt.Errorf("query: %w", err)
	}
	defer func() { _ = rows.Close() }()
	defer interruptWhenDone(ctx, handle)()
	out := QueryResult{Rows: [][]any{}}
	if out.Columns, err = rows.Columns(); err != nil {
		return QueryResult{}, fmt.Errorf("read columns: %w", err)
	}
	size := 0
	for rows.Next() {
		if len(out.Rows) == readOnlyMaxRows {
			out.Truncated = true
			break
		}
		row := make([]any, len(out.Columns))
		targets := make([]any, len(row))
		for i := range row {
			targets[i] = &row[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return QueryResult{}, fmt.Errorf("read row: %w", err)
		}
		for i, v := range row {
			switch v := v.(type) {
			case []byte:
				size += len(v)
				// Payload columns hold JSON text as a BLOB. Other bytes, such as
				// vectors, stay bytes.
				if utf8.Valid(v) {
					row[i] = string(v)
				}
			case string:
				size += len(v)
			default:
				size += 8
			}
		}
		if size > readOnlyMaxBytes {
			out.Truncated = true
			break
		}
		out.Rows = append(out.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, fmt.Errorf("read rows: %w", err)
	}
	return out, nil
}

// interruptWhenDone stops the running statement of a connection when ctx is
// done. The driver does this only for the first row: without it, the search for
// a later row can run for ever. The returned function must run before the
// connection closes.
func interruptWhenDone(ctx context.Context, handle uintptr) func() {
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		// sqlite3_interrupt is safe from another goroutine. It only sets a flag
		// and does not use the thread state, so it gets none.
		sqlite3.Xsqlite3_interrupt(nil, handle)
	})
	return func() {
		if !stop() {
			<-done
		}
	}
}

// Schema returns the tables and views of the database, sorted by name.
func (s *Store) Schema(ctx context.Context) ([]TableSchema, error) {
	rows, err := s.conn.QueryContext(ctx, `SELECT name, sql FROM sqlite_master
		WHERE sql IS NOT NULL AND type IN ('table', 'view') ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("read schema: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var tables []TableSchema
	for rows.Next() {
		var table TableSchema
		if err := rows.Scan(&table.Name, &table.SQL); err != nil {
			return nil, fmt.Errorf("read schema: %w", err)
		}
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schema: %w", err)
	}
	return tables, nil
}

// readOnlyConn returns one new read-only connection. It is not shared, so that
// a PRAGMA of one call does not reach the next one.
func (s *Store) readOnlyConn(ctx context.Context) (*sql.Conn, func(), error) {
	dsn := url.URL{Scheme: "file", Path: s.path, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, nil, fmt.Errorf("open database read-only: %w", err)
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("open database read-only: %w", err)
	}
	closeConn := func() {
		_ = conn.Close()
		_ = db.Close()
	}
	// mode=ro protects only the main database. ATTACH and VACUUM INTO could
	// still make or write other files.
	for limit, value := range map[int]int{
		sqlite3.SQLITE_LIMIT_ATTACHED: 0,
		sqlite3.SQLITE_LIMIT_LENGTH:   readOnlyMaxValueLen,
	} {
		if _, err := sqlite.Limit(conn, limit, value); err != nil {
			closeConn()
			return nil, nil, fmt.Errorf("limit read-only connection: %w", err)
		}
	}
	return conn, closeConn, nil
}
