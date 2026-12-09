package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func schemaFixture(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "schema.db")
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = writer.Exec(`
		CREATE TABLE parent (a TEXT, b INTEGER, PRIMARY KEY(a, b)) WITHOUT ROWID;
		CREATE TABLE single_parent (id INTEGER PRIMARY KEY);
		CREATE TABLE "child""table" (
			id INTEGER PRIMARY KEY,
			a TEXT NOT NULL DEFAULT '',
			b INTEGER DEFAULT NULL,
			token TEXT UNIQUE,
			parent_id INTEGER REFERENCES single_parent,
			v TEXT GENERATED ALWAYS AS (a || b) VIRTUAL,
			stored INTEGER GENERATED ALWAYS AS (b * 2) STORED,
			untyped,
			FOREIGN KEY(a, b) REFERENCES parent(a, b) ON UPDATE CASCADE ON DELETE SET NULL
		);
		CREATE INDEX "idx""expr" ON "child""table" (lower(a) COLLATE NOCASE DESC, b)
			WHERE b IS NOT NULL;
		CREATE INDEX idx_parent ON "child""table" (parent_id);
		CREATE VIEW child_view AS SELECT id, a FROM "child""table";
	`)
	closeErr := writer.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	store, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestSchemaMetadata(t *testing.T) {
	store := schemaFixture(t)
	schema, err := store.Schema(context.Background(), `child"table`)
	if err != nil {
		t.Fatal(err)
	}
	if schema.Object.Name != `child"table` || schema.Object.Type != "table" ||
		!strings.Contains(schema.SQL, `CREATE TABLE "child""table"`) {
		t.Fatalf("incorrect object or DDL: %+v", schema)
	}
	if len(schema.Columns) != 8 {
		t.Fatalf("generated columns missing: %+v", schema.Columns)
	}
	columns := make(map[string]Column)
	for _, column := range schema.Columns {
		columns[column.Name] = column
	}
	if columns["id"].PrimaryKey != 1 || columns["id"].DefaultSQL != nil {
		t.Fatal("primary key or absent default was not preserved")
	}
	if !columns["a"].NotNull || columns["a"].DefaultSQL == nil || *columns["a"].DefaultSQL != "''" {
		t.Fatal("NOT NULL or empty-string default was not preserved")
	}
	if columns["b"].DefaultSQL == nil || *columns["b"].DefaultSQL != "NULL" {
		t.Fatal("explicit DEFAULT NULL was confused with an absent default")
	}
	if columns["v"].Hidden != 2 || columns["stored"].Hidden != 3 || columns["untyped"].Type != "" {
		t.Fatal("generated or untyped column metadata was incorrect")
	}
	if len(schema.Indexes) != 3 {
		t.Fatalf("expected explicit and automatic indexes: %+v", schema.Indexes)
	}
	var expression, automatic bool
	for _, index := range schema.Indexes {
		if index.Name == `idx"expr` {
			expression = true
			if !index.Partial || index.Unique || index.Origin != "c" || !strings.Contains(index.SQL, "lower(a)") {
				t.Fatalf("incorrect expression index metadata: %+v", index)
			}
			if len(index.Columns) != 3 || index.Columns[0].CID != -2 || index.Columns[0].Name != nil ||
				!index.Columns[0].Descending || index.Columns[0].Collation != "NOCASE" || !index.Columns[0].Key ||
				index.Columns[2].CID != -1 || index.Columns[2].Key {
				t.Fatalf("expression, collation, or auxiliary columns lost: %+v", index.Columns)
			}
		}
		if index.Origin == "u" {
			automatic = true
			if !index.Unique || index.SQL != "" {
				t.Fatalf("incorrect automatic index: %+v", index)
			}
		}
	}
	if !expression || !automatic {
		t.Fatal("expected expression and automatic indexes")
	}
	if len(schema.ForeignKeys) != 2 {
		t.Fatalf("compound foreign key was not grouped: %+v", schema.ForeignKeys)
	}
	for _, key := range schema.ForeignKeys {
		switch key.Table {
		case "parent":
			if len(key.Columns) != 2 || key.Columns[0].From != "a" || key.Columns[1].From != "b" ||
				key.Columns[0].To == nil || *key.Columns[0].To != "a" || key.OnUpdate != "CASCADE" || key.OnDelete != "SET NULL" {
				t.Fatalf("incorrect compound foreign key: %+v", key)
			}
		case "single_parent":
			if len(key.Columns) != 1 || key.Columns[0].To != nil {
				t.Fatalf("implicit parent key was not preserved: %+v", key)
			}
		default:
			t.Fatalf("unexpected foreign key: %+v", key)
		}
	}
	parent, err := store.Schema(context.Background(), "parent")
	if err != nil {
		t.Fatal(err)
	}
	if parent.Columns[0].PrimaryKey != 1 || parent.Columns[1].PrimaryKey != 2 {
		t.Fatal("compound primary-key order was lost")
	}
}

func TestSchemaViewAndErrors(t *testing.T) {
	store := schemaFixture(t)
	ctx := context.Background()
	view, err := store.Schema(ctx, "child_view")
	if err != nil {
		t.Fatal(err)
	}
	if view.Object.Type != "view" || !strings.Contains(view.SQL, "CREATE VIEW") ||
		len(view.Columns) != 2 || len(view.Indexes) != 0 || len(view.ForeignKeys) != 0 {
		t.Fatalf("incorrect view schema: %+v", view)
	}
	if _, err := store.Schema(ctx, `missing'; DROP TABLE parent; --`); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unexpected missing-object error: %v", err)
	}
	if _, err := store.Schema(ctx, "parent"); err != nil {
		t.Fatalf("metadata query changed the database: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.Schema(cancelled, "parent"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled schema query returned %v", err)
	}
}
