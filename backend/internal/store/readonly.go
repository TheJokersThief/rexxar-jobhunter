package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"modernc.org/libc"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Limits of one read-only query.
const (
	readOnlyMaxRows     = 1000
	readOnlyMaxBytes    = 1 << 20
	readOnlyMaxValueLen = 4 << 20
	readOnlyTimeout     = 10 * time.Second
	// With the value length, this bounds the memory of one row.
	readOnlyMaxColumns = 100
	// A LIKE or GLOB match cannot be interrupted, and a long pattern makes it slow.
	readOnlyMaxPatternLen = 100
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
func (s *Store) QueryReadOnly(ctx context.Context, statement string) (_ QueryResult, err error) {
	// The statement comes from outside and can hold any text, so it is not traced.
	ctx, op := telemetry.Start(ctx, "sqlite read-only query", "db.client.operation.duration",
		[]attribute.KeyValue{attribute.String("db.system.name", "sqlite"), attribute.String("db.operation.name", "readonly")})
	defer func() { op.Done(ctx, err) }()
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
		field := reflect.ValueOf(driverConn).Elem().FieldByName("db")
		if field.Kind() != reflect.Uintptr {
			return errors.New("the SQLite driver has no database handle")
		}
		handle = uintptr(field.Uint())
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
		// sqlite3_interrupt is safe from another goroutine, but the thread state
		// of the connection is not, so this call gets its own.
		tls := libc.NewTLS()
		defer tls.Close()
		sqlite3.Xsqlite3_interrupt(tls, handle)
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
		sqlite3.SQLITE_LIMIT_COLUMN:   readOnlyMaxColumns,

		sqlite3.SQLITE_LIMIT_LIKE_PATTERN_LENGTH: readOnlyMaxPatternLen,
	} {
		if _, err := sqlite.Limit(conn, limit, value); err != nil {
			closeConn()
			return nil, nil, fmt.Errorf("limit read-only connection: %w", err)
		}
	}
	// mode=ro and query_only do not stop all effects: a statement can turn
	// query_only off and fill temporary tables, and a PRAGMA such as
	// temp_store_directory changes all connections of the process.
	if err := conn.Raw(func(driverConn any) error {
		registerer, ok := driverConn.(sqlite.AuthorizerRegisterer)
		if !ok {
			return errors.New("the SQLite driver has no authorizer")
		}
		return registerer.RegisterAuthorizer(authorizeRead)
	}); err != nil {
		closeConn()
		return nil, nil, fmt.Errorf("limit read-only connection: %w", err)
	}
	return conn, closeConn, nil
}

// authorizeRead allows reads, and the PRAGMAs that only describe the schema.
func authorizeRead(action sqlite.AuthorizerActionCode, name, _, _, _ string) sqlite.AuthorizerReturnCode {
	switch action {
	case sqlite.AuthSelect, sqlite.AuthRead, sqlite.AuthFunction, sqlite.AuthRecursive:
		return sqlite.AuthorizerOK
	case sqlite.AuthPragma:
		switch strings.ToLower(name) {
		case "table_info", "table_xinfo", "index_list", "index_info", "index_xinfo", "foreign_key_list":
			return sqlite.AuthorizerOK
		}
	}
	return sqlite.AuthorizerDeny
}
