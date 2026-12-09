package tui

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/wonreeh/sqliteye/internal/db"
)

func TestPreviewLifecycle(t *testing.T) {
	for _, name := range []string{"dark", "light"} {
		t.Run(name, func(t *testing.T) { testPreviewLifecycle(t, name) })
	}
}

func testPreviewLifecycle(t *testing.T, themeName string) {
	t.Helper()
	theme, err := ParseTheme(themeName)
	if err != nil {
		t.Fatal(err)
	}
	m := New(context.Background(), nil, "sample.db", theme).(*model)
	m.requestID = 2
	m.objects = []db.Object{{Name: "sample", Type: "table"}}
	m.list.SetRows([]table.Row{{"sample", "table"}})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(previewMsg{id: 1, preview: db.Preview{Columns: []string{"obsolete"}}})
	if len(m.preview.Columns) != 0 {
		t.Fatal("stale preview replaced current state")
	}
	m.Update(previewMsg{id: 2, preview: db.Preview{
		Columns: []string{"id", "value", "extra"},
		Rows:    [][]any{{int64(1), "한글", "long value"}},
	}})
	if !strings.Contains(m.View().Content, "한글") {
		t.Fatal("loaded data missing from view")
	}
	// Resizing and reducing the number of columns must not leave stale cells.
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
	m.Update(previewMsg{id: 2, preview: db.Preview{Columns: []string{"id"}, Rows: [][]any{{int64(1)}}}})
	content := m.View().Content
	if lipgloss.Width(content) > 60 || lipgloss.Height(content) > 12 {
		t.Fatalf("view exceeds terminal: %d × %d", lipgloss.Width(content), lipgloss.Height(content))
	}
	m.Update(previewMsg{id: 2, preview: db.Preview{Columns: []string{"id"}}})
	if content := m.View().Content; !strings.Contains(content, "No rows.") || lipgloss.Height(content) > 12 {
		t.Fatal("empty table is missing or overflows the view")
	}
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 8})
	if !strings.Contains(m.View().Content, "Resize") {
		t.Fatal("small terminal hint missing")
	}
}

func TestWidePreviewFitsAndPreservesCursor(t *testing.T) {
	for _, name := range []string{"dark", "light"} {
		t.Run(name, func(t *testing.T) { testWidePreviewFitsAndPreservesCursor(t, name) })
	}
}

func testWidePreviewFitsAndPreservesCursor(t *testing.T, themeName string) {
	t.Helper()
	theme, err := ParseTheme(themeName)
	if err != nil {
		t.Fatal(err)
	}
	m := New(context.Background(), nil, "sample.db", theme).(*model)
	m.objects = []db.Object{{Name: "people", Type: "table"}}
	m.list.SetRows([]table.Row{{"people", "table"}})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(previewMsg{preview: db.Preview{
		Columns: []string{"id", "name", "email", "notes"},
		Rows: [][]any{
			{int64(1), "홍길동", "hong@example.com", "한글 데이터"},
			{int64(2), "Alice", "alice@example.com", nil},
		},
	}})
	content := m.View().Content
	if lipgloss.Width(content) != 80 || lipgloss.Height(content) != 24 {
		t.Fatalf("view should fit exactly: %d × %d", lipgloss.Width(content), lipgloss.Height(content))
	}
	if !strings.Contains(content, "한글 데이터") {
		t.Fatal("Korean cell wrapped unexpectedly")
	}
	m.grid.SetCursor(1)
	m.column = 1
	m.resize()
	if m.grid.Cursor() != 1 {
		t.Fatal("column navigation reset the selected row")
	}
}

func TestDisplayEscapesTerminalControls(t *testing.T) {
	if got := display("hello\x1b[2J\nworld"); strings.ContainsAny(got, "\x1b\n") {
		t.Fatalf("terminal control characters survived: %q", got)
	}
	if display(nil) == display("") || display([]byte{0, 1}) != "<BLOB 2 bytes>" {
		t.Fatal("NULL, empty strings, and BLOBs must remain distinguishable")
	}
}

func TestColumnNavigationIndicators(t *testing.T) {
	for _, name := range []string{"dark", "light"} {
		t.Run(name, func(t *testing.T) {
			theme, err := ParseTheme(name)
			if err != nil {
				t.Fatal(err)
			}
			m := New(context.Background(), nil, "sample.db", theme).(*model)
			m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			m.Update(previewMsg{preview: db.Preview{Columns: []string{"a", "b", "c", "d"}}})
			m.focus(true)
			title := m.previewTitle("sample", m.grid.Width())
			if strings.ContainsAny(title, "←→") || !strings.Contains(title, "1–4/4") {
				t.Fatalf("all columns fit but navigation is offered: %q", title)
			}
			m.Update(tea.KeyPressMsg{Code: 'l'})
			if m.column != 0 {
				t.Fatal("right key hid a column when all columns already fit")
			}

			m.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
			title = m.previewTitle("a very long table name that must be truncated", m.grid.Width())
			if strings.Contains(title, "←") || !strings.Contains(title, "→") || !strings.Contains(title, "1–3/4") {
				t.Fatalf("hidden columns on the right were not indicated: %q", title)
			}
			if lipgloss.Width(title) > m.grid.Width() {
				t.Fatal("long table name pushed the navigation outside the panel")
			}
			m.Update(tea.KeyPressMsg{Code: 'l'})
			title = m.previewTitle("sample", m.grid.Width())
			if !strings.Contains(title, "←") || strings.Contains(title, "→") || !strings.Contains(title, "2–4/4") {
				t.Fatalf("last visible column was not reflected in navigation: %q", title)
			}
			m.Update(tea.KeyPressMsg{Code: 'l'})
			if m.column != 1 {
				t.Fatal("right key moved past the last visible column")
			}
			m.Update(tea.KeyPressMsg{Code: 'h'})
			if m.column != 0 {
				t.Fatal("left key did not restore the first column")
			}
			m.loading = true
			m.Update(tea.KeyPressMsg{Code: 'l'})
			if m.column != 0 || strings.ContainsAny(m.previewTitle("sample", m.grid.Width()), "←→") {
				t.Fatal("navigation remained active while loading")
			}
		})
	}
}

func pagedModel(t *testing.T) *model {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pages.db")
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = writer.Exec(`CREATE TABLE records (id INTEGER PRIMARY KEY, value TEXT);
		WITH RECURSIVE n(id) AS (VALUES(1) UNION ALL SELECT id+1 FROM n WHERE id < 250)
		INSERT INTO records SELECT id, printf('row %03d', id) FROM n;`)
	closeErr := writer.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	store, err := db.Open(ctx, path)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); store.Close() })
	theme, err := ParseTheme("dark")
	if err != nil {
		t.Fatal(err)
	}
	m := New(ctx, store, path, theme).(*model)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, preview := m.Update(m.Init()())
	if preview == nil {
		t.Fatal("initial preview was not requested")
	}
	m.Update(preview())
	m.focus(true)
	return m
}

func TestLoadMoreAndRetry(t *testing.T) {
	m := pagedModel(t)
	if len(m.preview.Rows) != 100 || !m.preview.HasMore {
		t.Fatal("first page was not loaded")
	}
	m.Update(tea.KeyPressMsg{Code: 'G'})
	_, more := m.Update(tea.KeyPressMsg{Code: 'j'})
	if more == nil || !m.loadingMore || !strings.Contains(m.View().Content, "row 100") {
		t.Fatal("bottom navigation should request more and keep current data visible")
	}
	id := m.requestID
	if _, duplicate := m.Update(tea.KeyPressMsg{Code: 'n'}); duplicate != nil || m.requestID != id {
		t.Fatal("duplicate load-more request was accepted")
	}
	m.Update(more())
	if len(m.preview.Rows) != 200 || m.grid.Cursor() != 100 || !m.preview.HasMore ||
		!strings.Contains(m.View().Content, "row 101") {
		t.Fatal("second page did not append or advance to the first new row")
	}
	m.grid.SetCursor(150)
	_, more = m.Update(tea.KeyPressMsg{Code: 'n'})
	failed := more().(previewMsg)
	failed.err = errors.New("temporary failure")
	m.Update(failed)
	if len(m.preview.Rows) != 200 || m.grid.Cursor() != 150 || !m.preview.HasMore ||
		m.moreErr == nil || m.loading || !strings.Contains(m.View().Content, "n: retry") {
		t.Fatal("failed page should preserve loaded rows and allow retry")
	}
	_, more = m.Update(tea.KeyPressMsg{Code: 'n'})
	if more == nil {
		t.Fatal("retry was not accepted")
	}
	m.Update(more())
	if len(m.preview.Rows) != 250 || m.preview.HasMore || m.grid.Cursor() != 150 || m.moreErr != nil {
		t.Fatal("final page did not preserve selection or clear retry state")
	}
	for i, row := range m.preview.Rows {
		if row[0] != int64(i+1) {
			t.Fatalf("duplicate or skipped row at %d: %v", i, row)
		}
	}
	if _, more = m.Update(tea.KeyPressMsg{Code: 'n'}); more != nil || !strings.Contains(m.View().Content, "all loaded") {
		t.Fatal("load-more should stop at the end of the data")
	}
}

func TestRefreshIgnoresStalePage(t *testing.T) {
	m := pagedModel(t)
	_, more := m.Update(tea.KeyPressMsg{Code: 'n'})
	stale := more()
	_, refresh := m.Update(tea.KeyPressMsg{Code: 'r'})
	m.Update(stale)
	if len(m.preview.Rows) != 100 || !m.loading || m.loadingMore {
		t.Fatal("stale page altered data or interrupted refresh")
	}
	_, preview := m.Update(refresh())
	m.Update(preview())
	if len(m.preview.Rows) != 100 || m.loading || !m.preview.HasMore {
		t.Fatal("refresh did not restore the initial page")
	}
}

func TestLoadMoreRejectsChangedColumns(t *testing.T) {
	m := pagedModel(t)
	_, more := m.Update(tea.KeyPressMsg{Code: 'n'})
	changed := more().(previewMsg)
	changed.preview.Columns = []string{"different"}
	m.Update(changed)
	if len(m.preview.Rows) != 100 || m.moreErr == nil {
		t.Fatal("page with changed columns should not be appended")
	}
}
