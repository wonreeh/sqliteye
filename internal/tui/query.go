package tui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/wonreeh/sqliteye/internal/db"
)

type queryFocus int

const (
	queryClosed queryFocus = iota
	focusTables
	focusEditor
	focusResults
)

type queryScreen struct {
	resultGrid
	editor       textarea.Model
	focus        queryFocus
	browseCursor int
	executedSQL  string
	result       db.QueryResult
	err          error
	requestID    uint64
	cancel       context.CancelFunc
}

type queryMsg struct {
	id        uint64
	result    db.QueryResult
	err       error
	automatic bool
}

func (m *model) queryActive() bool {
	return m.query != nil && m.query.focus != queryClosed
}

func (m *model) openQuery() tea.Cmd {
	var autoRun bool
	if m.query == nil {
		editor := textarea.New()
		editor.Prompt = ""
		editor.Placeholder = "Enter SQL…"
		editor.MaxHeight = 10000
		// Keep Base unset so viewport padding can be trimmed in queryView.
		style := textarea.StyleState{
			Text: m.styles.app, LineNumber: m.styles.muted,
			CursorLine: m.styles.app, CursorLineNumber: m.styles.accent,
			Placeholder: m.styles.muted, EndOfBuffer: m.styles.app,
			Selection: m.styles.app.Background(m.theme.SelectedBackground).Foreground(m.theme.SelectedText),
		}
		editor.SetStyles(textarea.Styles{Focused: style, Blurred: style,
			Cursor: textarea.CursorStyle{Color: m.theme.Accent}})
		if len(m.objects) > 0 {
			name := m.objects[m.list.Cursor()].Name
			sql := fmt.Sprintf("SELECT *\nFROM %s\nLIMIT %d;", db.QuoteIdentifier(name), db.PageSize)
			editor.SetValue(sql)
			// Don't auto-run if the editor normalized characters in the identifier.
			autoRun = editor.Value() == sql
		}
		m.query = &queryScreen{editor: editor, resultGrid: newResultGrid(m.theme)}
	}
	m.query.browseCursor = m.list.Cursor()
	m.resizeQuery()
	focus := m.focusQuery(focusEditor)
	if autoRun {
		return tea.Batch(focus, m.runQuery(true))
	}
	return focus
}

func (m *model) focusQuery(f queryFocus) tea.Cmd {
	q := m.query
	q.focus = f
	m.list.Blur()
	q.grid.Blur()
	q.editor.Blur()
	m.list.SetStyles(m.theme.tableStyles(f == focusTables, m.list.Width()))
	q.grid.SetStyles(m.theme.tableStyles(f == focusResults, q.grid.Width()))
	switch f {
	case focusTables:
		m.list.Focus()
	case focusResults:
		q.grid.Focus()
	case focusEditor:
		return q.editor.Focus()
	case queryClosed:
		m.list.SetCursor(q.browseCursor)
		m.focus(m.dataFocus)
	}
	return nil
}

func (q *queryScreen) stop() {
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
}

func (m *model) runQuery(automatic bool) tea.Cmd {
	q := m.query
	q.stop()
	ctx, cancel := context.WithTimeout(m.ctx, 5*time.Second)
	q.requestID++
	q.cancel, q.err = cancel, nil
	q.result, q.column = db.QueryResult{}, 0
	q.grid.SetRows(nil)
	q.executedSQL = q.editor.Value()
	id, store, text := q.requestID, m.store, q.executedSQL
	return func() tea.Msg {
		defer cancel()
		result, err := store.Query(ctx, text)
		return queryMsg{id: id, result: result, err: err, automatic: automatic}
	}
}

func (m *model) queryResult(msg queryMsg) tea.Cmd {
	q := m.query
	if !m.queryActive() || q.cancel == nil || q.requestID != msg.id {
		return nil
	}
	q.cancel, q.result, q.err = nil, msg.result, msg.err
	if q.err == nil {
		m.resizeQuery()
		q.grid.GotoTop()
	}
	// The initial result loads in the background. Only an explicit run of
	// the current SQL should move focus to its results.
	if msg.automatic || q.editor.Value() != q.executedSQL {
		return nil
	}
	if q.err != nil {
		return m.focusQuery(focusEditor)
	}
	return m.focusQuery(focusResults)
}

func (q *queryScreen) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	q.editor, cmd = q.editor.Update(msg)
	return cmd
}

func (m *model) updateQuery(msg tea.KeyPressMsg) tea.Cmd {
	q := m.query
	switch msg.String() {
	case "ctrl+r", "f5":
		return m.runQuery(false)
	case "esc":
		if q.cancel != nil {
			q.stop()
			q.err = context.Canceled
			return m.focusQuery(focusEditor)
		}
		if q.focus == focusResults {
			return m.focusQuery(focusEditor)
		}
		return m.focusQuery(queryClosed)
	case "tab":
		if q.focus == focusResults {
			return m.focusQuery(focusTables)
		}
		return m.focusQuery(q.focus + 1)
	case "shift+tab":
		if q.focus == focusTables {
			return m.focusQuery(focusResults)
		}
		return m.focusQuery(q.focus - 1)
	}
	if q.focus == focusEditor {
		return q.edit(msg)
	}
	switch msg.String() {
	case "q", "enter":
		return m.focusQuery(focusEditor)
	case "s":
		return m.openSchema()
	}
	if q.focus == focusTables {
		m.list, _ = m.list.Update(msg)
		return nil
	}
	left, right := q.scrollable(len(q.result.Columns))
	switch msg.String() {
	case "left", "h":
		if left {
			q.column--
			m.resizeQuery()
		}
	case "right", "l":
		if right {
			q.column++
			m.resizeQuery()
		}
	default:
		q.grid, _ = q.grid.Update(msg)
	}
	return nil
}

func (m *model) resizeQuery() {
	q := m.query
	width := max(10, m.width-m.listWidth()-2)
	editorHeight := max(4, (m.height-3)*35/100)
	q.editor.SetWidth(width)
	q.editor.SetHeight(editorHeight - 3)
	q.resize(q.result.Columns, q.result.Rows, width, max(2, m.height-editorHeight-6))
	q.grid.SetStyles(m.theme.tableStyles(q.focus == focusResults, width))
	m.list.SetStyles(m.theme.tableStyles(q.focus == focusTables, m.list.Width()))
}

func (m *model) queryView() tea.View {
	q := m.query
	width := m.width - m.listWidth()
	top := q.editor.Height() + 3
	bottom := m.height - 3 - top
	// Let the panel fill trailing spaces with the theme background. The
	// textarea pads short lines after resetting the terminal colors.
	text := uv.TrimSpace(q.editor.View())
	editor := m.panel(m.styles.title.Render("SQL Editor")+"\n"+text, width, top, q.focus == focusEditor)
	body, status, style := "", "Ready", m.styles.status
	help := "ctrl+r/F5: run  tab: focus  esc: back  ctrl+g: select all"
	if q.focus == focusResults {
		help = "ctrl+r/F5: run  tab: tables  esc: edit  s: schema  x: exit"
	} else if q.focus == focusTables {
		help = "ctrl+r/F5: run  tab: edit  esc: back  s: schema  x: exit"
	}
	switch {
	case q.cancel != nil:
		status, style = "Running…", m.styles.accent
		body, help = style.Render(status), "esc: cancel  ctrl+r/F5: restart  ctrl+c: exit"
	case errors.Is(q.err, context.Canceled):
		status, style = "Query cancelled", m.styles.warning
		body = style.Render(status)
	case q.err != nil:
		status, style = "Query failed", m.styles.error
		message := display(q.err.Error())
		if errors.Is(q.err, context.DeadlineExceeded) {
			message = "Query timed out after 5 seconds."
		}
		body = style.Width(width - 2).MaxHeight(bottom - 3).Render(message)
	case len(q.result.Columns) == 0:
		body = m.styles.muted.Render("Press Ctrl+R or F5 to run.")
	default:
		status = rowCount(len(q.result.Rows))
		if q.result.Truncated {
			status += " · result truncated"
			style = m.styles.warning
		}
		body = q.grid.View()
		if len(q.result.Rows) == 0 {
			body = m.styles.muted.Render("No rows.")
		}
	}
	if q.result.Duration > 0 {
		status += fmt.Sprintf(" · %.2f ms", float64(q.result.Duration)/float64(time.Millisecond))
	}
	name := "Results"
	if q.requestID != 0 && q.editor.Value() != q.executedSQL {
		name = "Results (SQL changed)"
	}
	title := q.title(m.styles, name, q.result.Columns, width-2)
	results := m.panel(title+"\n"+body, width, bottom, q.focus == focusResults)
	return m.mainView(lipgloss.JoinVertical(lipgloss.Left, editor, results), q.focus == focusTables, style, status, help)
}
