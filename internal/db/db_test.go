package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample ?# 한글.db")
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	writer, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	_, err = writer.Exec(`
		CREATE TABLE "a""b" (id INTEGER PRIMARY KEY, value TEXT, data BLOB);
		INSERT INTO "a""b" VALUES (1, NULL, x'0102'), (2, '', NULL);
		CREATE VIEW sample_view AS SELECT * FROM "a""b";
		CREATE TABLE large (id INTEGER);
		WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<101)
		INSERT INTO large SELECT x FROM n;
	`)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadOnlyBrowsing(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	objects, err := store.Objects(ctx)
	if err != nil || len(objects) != 3 {
		t.Fatalf("objects = %v, error = %v", objects, err)
	}
	if objects[2].Name != "sample_view" || objects[2].Type != "view" {
		t.Fatalf("missing view: %v", objects)
	}
	for _, name := range []string{`a"b`, "sample_view"} {
		preview, err := store.Preview(ctx, name, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(preview.Columns) != 3 || len(preview.Rows) != 2 || preview.HasMore {
			t.Fatalf("unexpected preview: %+v", preview)
		}
		if preview.Rows[0][1] != nil || preview.Rows[1][1] != "" {
			t.Fatalf("NULL and empty string were not preserved: %v", preview.Rows)
		}
		if blob, ok := preview.Rows[0][2].([]byte); !ok || string(blob) != "\x01\x02" {
			t.Fatalf("BLOB was not preserved: %v", preview.Rows[0][2])
		}
	}
	large, err := store.Preview(ctx, "large", 0)
	if err != nil || len(large.Rows) != PageSize || !large.HasMore {
		t.Fatalf("limit not applied: rows=%d hasMore=%v error=%v", len(large.Rows), large.HasMore, err)
	}
	if _, err := store.conn.ExecContext(ctx, "CREATE TABLE forbidden (id INTEGER)"); err == nil {
		t.Fatal("read-only database accepted a write")
	}
	if _, err := store.Preview(ctx, `a"b"; DROP TABLE large; --`, 0); err == nil {
		t.Fatal("invalid object name succeeded")
	}
	if _, err := store.Preview(ctx, "large", 0); err != nil {
		t.Fatalf("table was modified by object name: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.Preview(cancelled, "large", 0); err == nil {
		t.Fatal("query with cancelled context succeeded")
	}
}

func TestOpenRejectsInvalidPaths(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.db")
	if store, err := Open(context.Background(), missing); err == nil {
		store.Close()
		t.Fatal("missing file opened")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing file was created: %v", err)
	}
	if store, err := Open(context.Background(), dir); err == nil {
		store.Close()
		t.Fatal("directory opened")
	}
	invalid := filepath.Join(dir, "invalid.db")
	if err := os.WriteFile(invalid, []byte(strings.Repeat("not a database", 100)), 0600); err != nil {
		t.Fatal(err)
	}
	if store, err := Open(context.Background(), invalid); err == nil {
		store.Close()
		t.Fatal("invalid database opened")
	}
}

func TestPreviewPages(t *testing.T) {
	for _, count := range []int{0, 100, 101, 200, 250} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "pages.db")
			writer, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = writer.Exec(`CREATE TABLE records (id INTEGER PRIMARY KEY);
				CREATE VIEW record_view AS SELECT * FROM records ORDER BY id;`)
			if err == nil {
				_, err = writer.Exec(`WITH RECURSIVE n(id) AS (
					VALUES(1) UNION ALL SELECT id+1 FROM n WHERE id < ?
				) INSERT INTO records SELECT id FROM n WHERE id <= ?`, count, count)
			}
			closeErr := writer.Close()
			if err != nil {
				t.Fatal(err)
			}
			if closeErr != nil {
				t.Fatal(closeErr)
			}
			ctx := context.Background()
			store, err := Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			for _, name := range []string{"records", "record_view"} {
				loaded := 0
				for {
					page, err := store.Preview(ctx, name, loaded)
					if err != nil {
						t.Fatal(err)
					}
					if len(page.Rows) != min(PageSize, count-loaded) {
						t.Fatalf("%s: unexpected page size %d at offset %d", name, len(page.Rows), loaded)
					}
					for _, row := range page.Rows {
						loaded++
						if row[0] != int64(loaded) {
							t.Fatalf("%s: duplicate or skipped row: expected %d, got %v", name, loaded, row[0])
						}
					}
					if page.HasMore != (loaded < count) {
						t.Fatalf("%s: incorrect HasMore=%v after %d/%d rows", name, page.HasMore, loaded, count)
					}
					if !page.HasMore {
						break
					}
				}
				page, err := store.Preview(ctx, name, count)
				if err != nil || len(page.Rows) != 0 || page.HasMore {
					t.Fatalf("%s: expected empty final page, got %+v, error=%v", name, page, err)
				}
			}
			if _, err := store.Preview(ctx, "records", -1); err == nil {
				t.Fatal("negative offset was accepted")
			}
		})
	}
}
