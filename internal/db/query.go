package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const QueryLimit = 1000

type QueryResult struct {
	Columns   []string
	Rows      [][]any
	Truncated bool
	Duration  time.Duration
}

// Query executes the original SQL once. Close the cursor after one extra row
// so an exact-limit result is distinguishable from a truncated one.
func (s *Store) Query(ctx context.Context, text string) (result QueryResult, err error) {
	start := time.Now()
	defer func() {
		result.Duration = time.Since(start)
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	if err := validateStatement(text); err != nil {
		return result, err
	}
	conn, err := s.queries.Conn(ctx)
	if err != nil {
		return result, err
	}
	defer conn.Close()
	// Pin the authorized physical connection through the entire execution.
	if err := conn.Raw(func(raw any) error {
		auth, ok := raw.(sqlite.AuthorizerRegisterer)
		if !ok {
			return errors.New("SQLite authorizer unavailable")
		}
		return auth.RegisterAuthorizer(authorizeQuery)
	}); err != nil {
		return result, err
	}
	rows, err := conn.QueryContext(ctx, text)
	if err != nil {
		var sqlErr *sqlite.Error
		if errors.As(err, &sqlErr) && sqlErr.Code() == sqlite3.SQLITE_AUTH {
			return result, errors.New("only read-only queries are allowed")
		}
		return result, err
	}
	data, err := readRows(rows, QueryLimit)
	if err != nil {
		return result, err
	}
	result.Columns, result.Rows, result.Truncated = data.Columns, data.Rows, data.HasMore
	return result, nil
}

func authorizeQuery(action sqlite.AuthorizerActionCode, _, function, _, _ string) sqlite.AuthorizerReturnCode {
	switch action {
	case sqlite.AuthSelect, sqlite.AuthRead, sqlite.AuthRecursive:
		return sqlite.AuthorizerOK
	case sqlite.AuthFunction:
		if !strings.EqualFold(function, "load_extension") {
			return sqlite.AuthorizerOK
		}
	}
	return sqlite.AuthorizerDeny
}

// The driver accepts SQL scripts. Check statement boundaries before executing
// anything, leaving SQL syntax and operation permissions to SQLite.
func validateStatement(text string) error {
	if strings.IndexByte(text, 0) >= 0 {
		return errors.New("SQL contains a NUL character")
	}
	var started, ended bool
	for len(text) > 0 {
		switch {
		case strings.HasPrefix(text, "--"):
			_, text, _ = strings.Cut(text, "\n")
		case strings.HasPrefix(text, "/*"):
			_, text, _ = strings.Cut(text[2:], "*/")
		case strings.ContainsRune(" \t\n\r\f", rune(text[0])):
			text = text[1:]
		case text[0] == ';':
			ended = started
			text = text[1:]
		case ended:
			return errors.New("only one SQL statement can be run at a time")
		default:
			started = true
			quote := text[0]
			text = text[1:]
			switch quote {
			case '[', '\'', '"', '`':
				if quote == '[' {
					quote = ']'
				}
				// Doubled delimiters start an adjacent quoted segment.
				_, text, _ = strings.Cut(text, string(quote))
			}
		}
	}
	if !started {
		return errors.New("enter a SQL query")
	}
	return nil
}
