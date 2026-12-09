package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/wonreeh/sqliteye/internal/db"
)

func TestSchemaPreservesBrowsingState(t *testing.T) {
	m := pagedModel(t)
	_, more := m.Update(tea.KeyPressMsg{Code: 'n'})
	m.Update(more())
	m.grid.SetCursor(150)
	m.column = 1
	m.resize()
	before, requestID := m.View().Content, m.requestID
	_, schema := m.Update(tea.KeyPressMsg{Code: 's'})
	if schema == nil || m.schema == nil || !strings.Contains(m.View().Content, "Loading schema") {
		t.Fatal("schema screen did not open")
	}
	m.Update(schema())
	if m.schema.err != nil || !strings.Contains(m.View().Content, "Declared NOT NULL") {
		t.Fatalf("schema did not load: %v", m.schema.err)
	}
	m.Update(tea.KeyPressMsg{Code: '2'})
	if !strings.Contains(m.View().Content, "CREATE TABLE records") {
		t.Fatal("SQL tab did not show CREATE statement")
	}
	m.Update(tea.KeyPressMsg{Code: '3'})
	if !strings.Contains(m.View().Content, "No indexes.") {
		t.Fatal("empty indexes tab did not show a hint")
	}
	m.Update(tea.KeyPressMsg{Code: '4'})
	if !strings.Contains(m.View().Content, "No foreign keys.") {
		t.Fatal("empty foreign-keys tab did not show a hint")
	}
	if _, unexpected := m.Update(tea.KeyPressMsg{Code: 'n'}); unexpected != nil {
		t.Fatal("schema keyboard input triggered a data request")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.schema != nil || m.grid.Cursor() != 150 || m.column != 1 || !m.dataFocus ||
		len(m.preview.Rows) != 200 || m.requestID != requestID || m.View().Content != before {
		t.Fatal("returning from schema changed the browsing state")
	}
}

func TestSchemaCancellationAndStaleResponses(t *testing.T) {
	m := pagedModel(t)
	_, old := m.Update(tea.KeyPressMsg{Code: 's'})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	stale := old().(schemaMsg)
	if !errors.Is(stale.err, context.Canceled) {
		t.Fatalf("closed schema request was not cancelled: %v", stale.err)
	}
	_, current := m.Update(tea.KeyPressMsg{Code: 's'})
	m.Update(stale)
	if !m.schema.loading || m.schema.err != nil {
		t.Fatal("stale response changed a reopened schema screen")
	}
	result := current().(schemaMsg)
	result.err = errors.New("temporary failure")
	m.Update(result)
	if !strings.Contains(m.View().Content, "Press r to retry") {
		t.Fatal("schema error did not offer a retry")
	}
	_, retry := m.Update(tea.KeyPressMsg{Code: 'r'})
	m.Update(retry())
	if m.schema.err != nil || m.schema.loading {
		t.Fatal("schema retry did not recover")
	}
}

func TestSchemaDoesNotCancelPendingMore(t *testing.T) {
	m := pagedModel(t)
	_, more := m.Update(tea.KeyPressMsg{Code: 'n'})
	_, schema := m.Update(tea.KeyPressMsg{Code: 's'})
	m.Update(schema())
	m.Update(more())
	if m.schema == nil || m.schema.err != nil || len(m.preview.Rows) != 200 || m.moreErr != nil {
		t.Fatal("schema request interfered with the pending data request")
	}
}

func TestSchemaLayoutAndScrolling(t *testing.T) {
	for _, name := range []string{"dark", "light"} {
		t.Run(name, func(t *testing.T) {
			m := pagedModel(t)
			theme, err := ParseTheme(name)
			if err != nil {
				t.Fatal(err)
			}
			m.theme, m.styles = theme, newStyles(theme)
			_, command := m.Update(tea.KeyPressMsg{Code: 's'})
			m.Update(command())
			m.schema.data.SQL = "CREATE TABLE sample (\n" + strings.Repeat("  a_long_column_name TEXT,\n", 40) + "  last INTEGER\n)"
			m.schema.data.Columns[0].Name = "아주 긴 한글 컬럼 이름"
			for _, size := range [][2]int{{60, 12}, {80, 24}} {
				m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				for _, tab := range []rune{'1', '2', '3', '4'} {
					m.Update(tea.KeyPressMsg{Code: tab})
					content := m.View().Content
					if lipgloss.Width(content) != size[0] || lipgloss.Height(content) != size[1] {
						t.Fatalf("tab %c exceeds %dx%d: got %dx%d", tab, size[0], size[1], lipgloss.Width(content), lipgloss.Height(content))
					}
				}
			}
			m.Update(tea.KeyPressMsg{Code: '2'})
			m.Update(tea.KeyPressMsg{Code: 'G'})
			if m.schema.viewport.YOffset() == 0 || !strings.Contains(m.View().Content, "last INTEGER") {
				t.Fatal("long schema SQL did not scroll to the end")
			}
			m.Update(tea.KeyPressMsg{Code: 'g'})
			if m.schema.viewport.YOffset() != 0 {
				t.Fatal("schema did not scroll back to the start")
			}
		})
	}
}

func TestSchemaTextAndSpecialMetadata(t *testing.T) {
	text := schemaText("CREATE TABLE t (\r\n\tid TEXT\x1b[2J\n)")
	if strings.ContainsAny(text, "\x1b\r\t") || !strings.Contains(text, "\n    id") {
		t.Fatalf("SQL formatting or control filtering failed: %q", text)
	}
	defaultSQL := "NULL"
	s := schemaScreen{data: db.Schema{
		Columns: []db.Column{{Name: "computed", Hidden: 3, DefaultSQL: &defaultSQL}},
		Indexes: []db.Index{{Name: "expr", Origin: "c", Partial: true,
			Columns: []db.IndexColumn{{CID: -2, Key: true, Descending: true}}, SQL: "CREATE INDEX expr ON t(lower(a))"}},
		ForeignKeys: []db.ForeignKey{{Table: "parent", Columns: []db.ForeignKeyColumn{{From: "parent_id"}}, OnUpdate: "CASCADE", OnDelete: "SET NULL"}},
	}}
	if content := s.content(); !strings.Contains(content, "Generated: STORED") || !strings.Contains(content, "Default: NULL") {
		t.Fatal("generated column or default expression was not shown")
	}
	s.tab = 2
	if !strings.Contains(s.content(), "(expression) DESC") || !strings.Contains(s.content(), "CREATE INDEX") {
		t.Fatal("expression index definition was not shown")
	}
	s.tab = 3
	if !strings.Contains(s.content(), "parent primary key") || !strings.Contains(s.content(), "ON DELETE SET NULL") {
		t.Fatal("implicit foreign key or action was not shown")
	}
}
