package db

import (
	"context"
	"database/sql"
	"fmt"
)

type Schema struct {
	Object      Object
	SQL         string
	Columns     []Column
	Indexes     []Index
	ForeignKeys []ForeignKey
}

type Column struct {
	Position   int
	Name       string
	Type       string
	NotNull    bool
	DefaultSQL *string
	PrimaryKey int // Position in a composite primary key, or zero.
	Hidden     int // SQLite table_xinfo: 1 hidden, 2 virtual generated, 3 stored generated.
}

type Index struct {
	Name    string
	Unique  bool
	Origin  string
	Partial bool
	SQL     string
	Columns []IndexColumn
}

type IndexColumn struct {
	Name       *string
	CID        int // -1 denotes rowid; -2 denotes an expression.
	Descending bool
	Collation  string
	Key        bool // False for auxiliary columns.
}

type ForeignKey struct {
	ID       int
	Table    string
	Columns  []ForeignKeyColumn
	OnUpdate string
	OnDelete string
	Match    string
}

type ForeignKeyColumn struct {
	From string
	To   *string // Nil means that REFERENCES omitted the parent column name.
}

// Schema reads all metadata in one read transaction so the sections agree even
// if another connection changes the schema. PRAGMA arguments are bound values.
func (s *Store) Schema(ctx context.Context, name string) (Schema, error) {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return Schema{}, err
	}
	defer tx.Rollback()
	var result Schema
	var ddl sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT name, type, sql FROM main.sqlite_schema
		WHERE name = ? AND type IN ('table', 'view')`, name).
		Scan(&result.Object.Name, &result.Object.Type, &ddl)
	if err != nil {
		return Schema{}, fmt.Errorf("read schema for %q: %w", name, err)
	}
	result.SQL = ddl.String
	if result.Columns, err = schemaColumns(ctx, tx, name); err != nil {
		return Schema{}, fmt.Errorf("read columns: %w", err)
	}
	if result.Indexes, err = schemaIndexes(ctx, tx, name); err != nil {
		return Schema{}, fmt.Errorf("read indexes: %w", err)
	}
	if result.ForeignKeys, err = schemaForeignKeys(ctx, tx, name); err != nil {
		return Schema{}, fmt.Errorf("read foreign keys: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Schema{}, err
	}
	return result, nil
}

func schemaColumns(ctx context.Context, tx *sql.Tx, name string) ([]Column, error) {
	rows, err := tx.QueryContext(ctx, `SELECT cid, name, type, "notnull", dflt_value, pk, hidden
		FROM pragma_table_xinfo(?, 'main') ORDER BY cid`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []Column
	for rows.Next() {
		var column Column
		var defaultSQL sql.NullString
		if err := rows.Scan(&column.Position, &column.Name, &column.Type, &column.NotNull,
			&defaultSQL, &column.PrimaryKey, &column.Hidden); err != nil {
			return nil, err
		}
		column.DefaultSQL = nullableString(defaultSQL)
		columns = append(columns, column)
	}
	return columns, rows.Err()
}

func schemaIndexes(ctx context.Context, tx *sql.Tx, name string) ([]Index, error) {
	indexes, err := schemaIndexList(ctx, tx, name)
	if err != nil {
		return nil, err
	}
	// Close the list query before reading each index on the same connection.
	for i := range indexes {
		indexes[i].Columns, err = schemaIndexColumns(ctx, tx, indexes[i].Name)
		if err != nil {
			return nil, err
		}
	}
	return indexes, nil
}

func schemaIndexList(ctx context.Context, tx *sql.Tx, name string) ([]Index, error) {
	rows, err := tx.QueryContext(ctx, `SELECT i.name, i."unique", i.origin, i.partial, s.sql
		FROM pragma_index_list(?, 'main') AS i
		LEFT JOIN main.sqlite_schema AS s ON s.name = i.name AND s.type = 'index'
		ORDER BY i.seq`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var indexes []Index
	for rows.Next() {
		var index Index
		var ddl sql.NullString
		if err := rows.Scan(&index.Name, &index.Unique, &index.Origin, &index.Partial, &ddl); err != nil {
			return nil, err
		}
		index.SQL = ddl.String
		indexes = append(indexes, index)
	}
	return indexes, rows.Err()
}

func schemaIndexColumns(ctx context.Context, tx *sql.Tx, name string) ([]IndexColumn, error) {
	rows, err := tx.QueryContext(ctx, `SELECT cid, name, "desc", coll, "key"
		FROM pragma_index_xinfo(?, 'main') ORDER BY seqno`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []IndexColumn
	for rows.Next() {
		var column IndexColumn
		var name, collation sql.NullString
		if err := rows.Scan(&column.CID, &name, &column.Descending, &collation, &column.Key); err != nil {
			return nil, err
		}
		column.Name, column.Collation = nullableString(name), collation.String
		columns = append(columns, column)
	}
	return columns, rows.Err()
}

func schemaForeignKeys(ctx context.Context, tx *sql.Tx, name string) ([]ForeignKey, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, "table", "from", "to", on_update, on_delete, match
		FROM pragma_foreign_key_list(?, 'main') ORDER BY id, seq`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []ForeignKey
	for rows.Next() {
		var key ForeignKey
		var column ForeignKeyColumn
		var to sql.NullString
		if err := rows.Scan(&key.ID, &key.Table, &column.From, &to, &key.OnUpdate, &key.OnDelete, &key.Match); err != nil {
			return nil, err
		}
		column.To = nullableString(to)
		if len(keys) == 0 || keys[len(keys)-1].ID != key.ID {
			keys = append(keys, key)
		}
		keys[len(keys)-1].Columns = append(keys[len(keys)-1].Columns, column)
	}
	return keys, rows.Err()
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
