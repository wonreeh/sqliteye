// Package db provides read-only SQLite access independently of the terminal UI.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const PageSize = 100

type Object struct {
	Name string
	Type string
}

type Preview struct {
	Columns []string
	Rows    [][]any
	HasMore bool
}

type Store struct {
	conn, queries *sql.DB
}

// Open never creates a missing database and never opens it for writing.
func Open(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("database path is not a regular file: %s", path)
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	uri.RawQuery = url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(1000)"}}.Encode()
	conn, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	conn.SetMaxOpenConns(1)
	// Reading the schema also rejects files that are not SQLite databases.
	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA schema_version").Scan(&version); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("read database: %w", err)
	}
	// Editor SQL has a stricter authorizer than the internal schema queries.
	queries, err := sql.Open("sqlite", uri.String()+"&_pragma=query_only(1)")
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	queries.SetMaxOpenConns(1)
	return &Store{conn: conn, queries: queries}, nil
}

func (s *Store) Close() error { return errors.Join(s.queries.Close(), s.conn.Close()) }

func (s *Store) Objects(ctx context.Context) ([]Object, error) {
	rows, err := s.conn.QueryContext(ctx, `
		SELECT name, type FROM main.sqlite_schema
		WHERE type IN ('table', 'view') AND substr(name, 1, 7) <> 'sqlite_'
		ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var objects []Object
	for rows.Next() {
		var object Object
		if err := rows.Scan(&object.Name, &object.Type); err != nil {
			return nil, err
		}
		objects = append(objects, object)
	}
	return objects, rows.Err()
}

func QuoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// Preview returns one page. Row order is unspecified without ORDER BY, and
// external writes between requests can shift rows across OFFSET boundaries.
func (s *Store) Preview(ctx context.Context, name string, offset int) (Preview, error) {
	if offset < 0 {
		return Preview{}, fmt.Errorf("row offset must not be negative")
	}
	quoted := QuoteIdentifier(name)
	rows, err := s.conn.QueryContext(ctx,
		"SELECT * FROM main."+quoted+" LIMIT ? OFFSET ?", PageSize+1, offset)
	if err != nil {
		return Preview{}, err
	}
	return readRows(rows, PageSize)
}

func readRows(rows *sql.Rows, limit int) (Preview, error) {
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return Preview{}, err
	}
	result := Preview{Columns: columns}
	for rows.Next() {
		if len(result.Rows) == limit {
			result.HasMore = true
			break
		}
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return Preview{}, err
		}
		result.Rows = append(result.Rows, values)
	}
	return result, rows.Err()
}
