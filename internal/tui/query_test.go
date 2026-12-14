package tui

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/wonreeh/sqliteye/internal/db"
)

func queryKey(m *model, code rune, mod tea.KeyMod) tea.Cmd {
	key := tea.KeyPressMsg{Code: code, Mod: mod}
	if mod == 0 && code >= ' ' && code <= '~' {
		key.Text = string(code)
	}
	_, cmd := m.Update(key)
	return cmd
}

func TestQueryEditingAndNavigation(t *testing.T) {
	m := pagedModel(t)
	m.grid.SetCursor(42)
	before := m.View().Content
	initial := queryKey(m, 'q', 0)
	q := m.query
	if initial == nil || q.focus != focusEditor || q.editor.Value() != "SELECT *\nFROM \"records\"\nLIMIT 100;" {
		t.Fatalf("unexpected default query %q", q.editor.Value())
	}
	m.Update(initial())
	if q.focus != focusEditor || !q.editor.Focused() || len(q.result.Rows) != 100 ||
		q.result.Duration <= 0 || !strings.Contains(m.View().Content, "row 001") {
		t.Fatalf("initial query did not populate results and preserve editor focus: %v", q.err)
	}
	m.Update(queryKey(m, tea.KeyF5, 0)())
	if q.focus != focusResults || len(q.result.Rows) != 100 || !strings.Contains(m.View().Content, "row 001") {
		t.Fatalf("default query failed: %v", q.err)
	}
	queryKey(m, 'j', 0)
	queryKey(m, tea.KeyEscape, 0)
	queryKey(m, 'g', tea.ModCtrl)
	for _, key := range "select 'qxsernjkhl'" {
		queryKey(m, key, 0)
	}
	queryKey(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: "as 한글;"})
	want := "select 'qxsernjkhl'\nas 한글;"
	if q.editor.Value() != want || q.grid.Cursor() != 1 {
		t.Fatalf("editor keys changed navigation or SQL: %q", q.editor.Value())
	}
	m.Update(queryKey(m, 'r', tea.ModCtrl)())
	if q.err != nil || q.result.Rows[0][0] != "qxsernjkhl" || q.result.Columns[0] != "한글" {
		t.Fatalf("unexpected result: %+v err=%v", q.result, q.err)
	}
	queryKey(m, tea.KeyTab, 0)
	if q.focus != focusTables || !m.list.Focused() {
		t.Fatal("tab did not focus list")
	}
	queryKey(m, tea.KeyTab, tea.ModShift)
	if q.focus != focusResults || !q.grid.Focused() {
		t.Fatal("shift+tab did not focus results")
	}
	queryKey(m, tea.KeyEnter, 0)
	queryKey(m, tea.KeyEscape, 0)
	if m.queryActive() || m.grid.Cursor() != 42 || m.View().Content != before {
		t.Fatal("leaving SQL changed the preview")
	}
	id := q.requestID
	queryKey(m, 'q', 0)
	if m.query.requestID != id || m.query.cancel != nil || m.query.editor.Value() != want || !strings.Contains(m.View().Content, "한글") {
		t.Fatal("reopening SQL lost the query or result")
	}
}

func TestQueryWithoutObjectsStartsIdle(t *testing.T) {
	theme, _ := ParseTheme("dark")
	m := New(context.Background(), nil, "empty.db", theme).(*model)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	queryKey(m, 'q', 0)
	if m.query.focus != focusEditor || m.query.requestID != 0 || m.query.editor.Value() != "" {
		t.Fatal("opening an empty database should leave the editor ready for input")
	}
}

func TestQuerySchemaAndSelection(t *testing.T) {
	m := pagedModel(t)
	_, preview := m.Update(objectsMsg{id: m.requestID, objects: []db.Object{
		{Name: `a"b`, Type: "table"}, {Name: "records", Type: "table"},
	}})
	m.Update(preview())
	queryKey(m, 'q', 0)
	if !strings.Contains(m.query.editor.Value(), `"a""b"`) {
		t.Fatal("default query did not quote the table")
	}
	m.query.editor.SetValue("SELECT 42")
	m.Update(queryKey(m, 'r', tea.ModCtrl)())
	queryKey(m, tea.KeyTab, 0)
	id := m.requestID
	if cmd := queryKey(m, 'j', 0); cmd != nil || m.requestID != id || m.list.Cursor() != 1 {
		t.Fatal("list navigation issued a preview request or did not move")
	}
	m.Update(queryKey(m, 's', 0)())
	if m.schema.err != nil || m.schema.object.Name != "records" {
		t.Fatal("schema did not follow list selection")
	}
	queryKey(m, tea.KeyEscape, 0)
	if m.query.editor.Value() != "SELECT 42" || m.query.result.Rows[0][0] != int64(42) {
		t.Fatal("schema clobbered the query")
	}
	queryKey(m, tea.KeyEscape, 0)
	if m.queryActive() || m.list.Cursor() != 0 {
		t.Fatal("browse selection was lost")
	}
}

func TestQueryCancelRetryAndErrors(t *testing.T) {
	m := pagedModel(t)
	first := queryKey(m, 'q', 0)
	q := m.query
	queryKey(m, tea.KeyEscape, 0)
	if !errors.Is(q.err, context.Canceled) || q.focus != focusEditor {
		t.Fatal("Esc did not cancel the query")
	}
	stale := first().(queryMsg)
	if !errors.Is(stale.err, context.Canceled) {
		t.Fatalf("DB request was not cancelled: %v", stale.err)
	}
	q.editor.SetValue("SELECT missing FROM records")
	run := queryKey(m, 'r', tea.ModCtrl)
	m.Update(stale)
	if q.cancel == nil || q.err != nil {
		t.Fatal("stale message interfered with new request")
	}
	m.Update(run())
	if q.focus != focusEditor || !strings.Contains(m.View().Content, "no such column") || q.editor.Value() != "SELECT missing FROM records" {
		t.Fatal("error or query text was lost")
	}
	q.editor.SetValue("SELECT 1 WHERE 0")
	m.Update(queryKey(m, 'r', tea.ModCtrl)())
	if q.focus != focusResults || !strings.Contains(m.View().Content, "No rows.") {
		t.Fatal("failed to recover from an error")
	}
}

func TestQueryEditorBackground(t *testing.T) {
	for _, name := range []string{"dark", "light"} {
		t.Run(name, func(t *testing.T) {
			theme, _ := ParseTheme(name)
			m := New(context.Background(), nil, "sample.db", theme).(*model)
			m.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
			m.openQuery()
			screen := uv.NewScreenBuffer(m.width, m.height)
			want := color.RGBAModel.Convert(theme.Background)
			for _, sql := range []string{"SELECT 1", "", "SELECT\n\n  1"} {
				m.query.editor.SetValue(sql)
				for _, focus := range []queryFocus{focusEditor, focusResults} {
					m.focusQuery(focus)
					uv.NewStyledString(m.View().Content).Draw(screen, screen.Bounds())
					// Skip the header, top border and SQL Editor title.
					for y := 3; y < 3+m.query.editor.Height(); y++ {
						for x := m.listWidth() + 1; x < m.width-1; x++ {
							bg := screen.CellAt(x, y).Style.Bg
							if bg == nil || color.RGBAModel.Convert(bg) != want {
								t.Fatalf("SQL %q focus %d: background at (%d,%d) = %v, want %v", sql, focus, x, y, bg, want)
							}
						}
					}
				}
			}
		})
	}
}

func TestQueryLayout(t *testing.T) {
	for _, name := range []string{"dark", "light"} {
		m := pagedModel(t)
		m.theme, _ = ParseTheme(name)
		m.styles = newStyles(m.theme)
		queryKey(m, 'q', 0)
		m.query.editor.SetValue("SELECT a.*, b.*, '긴 문자열' FROM records a CROSS JOIN records b")
		m.Update(queryKey(m, 'r', tea.ModCtrl)())
		for _, size := range [][2]int{{80, 24}, {60, 12}, {120, 40}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			content := m.View().Content
			if lipgloss.Width(content) != size[0] || lipgloss.Height(content) != size[1] ||
				!strings.Contains(content, "1000 rows · result truncated") || !strings.Contains(content, "Tables & views") ||
				!strings.Contains(content, "SQL Editor") || !strings.Contains(content, "Results") {
				t.Fatalf("%s %v: unexpected layout\n%s", name, size, content)
			}
			if size[0] == 60 {
				queryKey(m, 'j', 0)
				queryKey(m, 'l', 0)
				if m.query.column != 1 || m.query.grid.Cursor() != 1 {
					t.Fatal("query grid did not scroll independently")
				}
			}
		}
	}
}

func TestQueryEditsDuringExecution(t *testing.T) {
	m := pagedModel(t)
	old := queryKey(m, 'q', 0)
	q := m.query
	q.editor.SetValue("SELECT 2")
	run := queryKey(m, tea.KeyF5, 0)
	m.Update(old())
	queryKey(m, '3', 0)
	m.Update(run())
	if q.focus != focusEditor || q.editor.Value() != "SELECT 23" || q.result.Rows[0][0] != int64(2) ||
		!strings.Contains(m.View().Content, "SQL changed") {
		t.Fatal("editing in flight replaced or misidentified the executed query")
	}
	m.Update(queryKey(m, 'r', tea.ModCtrl)())
	if q.focus != focusResults || q.result.Rows[0][0] != int64(23) ||
		!strings.Contains(m.View().Content, "1 row ·") || strings.Contains(m.View().Content, "SQL changed") {
		t.Fatal("rerun did not replace the previous result")
	}
}

func TestQueryAndExitShortcuts(t *testing.T) {
	m := pagedModel(t)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
	if view := m.View().Content; !strings.Contains(view, "q: SQL query") || !strings.Contains(view, "x: exit") {
		t.Fatal("browse shortcuts missing at minimum width")
	}
	queryKey(m, 'q', 0)
	if !m.queryActive() || m.query.focus != focusEditor {
		t.Fatal("q did not open the SQL editor")
	}
	for _, mod := range []tea.KeyMod{0, tea.ModShift} {
		queryKey(m, tea.KeyTab, mod)
		queryKey(m, 'q', 0)
		if m.query.focus != focusEditor {
			t.Fatal("q did not return to the SQL editor")
		}
	}
	queryKey(m, tea.KeyTab, 0)
	exit := queryKey(m, 'x', 0)
	if exit == nil {
		t.Fatal("x did not exit from results")
	}
	if _, ok := exit().(tea.QuitMsg); !ok {
		t.Fatal("expected quit message")
	}
}
