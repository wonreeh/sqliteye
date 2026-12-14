package db

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestQuery(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, input := range []string{
		"SELECT 1; SELECT 2",
		"SELECT 1; /* ; */ -- comment\nDELETE FROM large",
		"SELECT 1\x00; SELECT 2", " -- empty\n /* comment */ ;",
		"WITH x AS (SELECT 1) DELETE FROM large RETURNING id",
		"INSERT INTO large VALUES(42)", "UPDATE large SET id=1", "DROP TABLE large",
		"CREATE TEMP TABLE tmp(i)", "ATTACH ':memory:' AS tmp", "BEGIN",
		"PRAGMA query_only=OFF", "PRAGMA table_info(large)", "SELECT load_extension('test')",
		"SELECT nonexistent FROM large",
	} {
		if _, err := store.Query(ctx, input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
	for _, input := range []string{
		"SELECT ';' AS [;], 'a'';b' AS \"x;\"; -- ;\n /* ; */",
		"/* ; */ SELECT a.id FROM sample_view a JOIN large b USING (id) LIMIT 1 OFFSET 1;",
		"EXPLAIN QUERY PLAN SELECT * FROM large",
		"WITH RECURSIVE t(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM t WHERE n<5) SELECT sum(n) FROM t",
	} {
		r, err := store.Query(ctx, input)
		if err != nil || len(r.Rows) == 0 || r.Duration <= 0 {
			t.Errorf("%q: %+v, %v", input, r, err)
		}
	}
	r, err := store.Query(ctx, "SELECT * FROM sample_view ORDER BY id")
	if err != nil || len(r.Rows) != 2 || r.Rows[0][1] != nil || r.Rows[1][1] != "" || len(r.Rows[0][2].([]byte)) != 2 {
		t.Fatalf("data types: %+v, %v", r, err)
	}
	if _, err := store.Schema(ctx, "large"); err != nil {
		t.Fatalf("editor policy affected browsing: %v", err)
	}
}

func TestQueryLimitAndCancellation(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	timeout, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	_, err = store.Query(timeout, "WITH RECURSIVE t(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM t) SELECT sum(n) FROM t")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	for _, n := range []string{"0", "1000", "1001"} {
		r, err := store.Query(ctx, "SELECT a.id, b.id FROM large a CROSS JOIN large b LIMIT "+n)
		if err != nil || len(r.Columns) != 2 || r.Truncated != (n == "1001") ||
			n == "0" && len(r.Rows) != 0 || n != "0" && len(r.Rows) != QueryLimit {
			t.Fatalf("limit %s: columns=%v rows=%d truncated=%v err=%v", n, r.Columns, len(r.Rows), r.Truncated, err)
		}
	}
}
