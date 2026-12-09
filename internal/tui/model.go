// Package tui implements the Bubble Tea interface for sqliteye.
package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/wonreeh/sqliteye/internal/db"
)

type objectsMsg struct {
	id      uint64
	objects []db.Object
	err     error
}

type previewMsg struct {
	id      uint64
	preview db.Preview
	err     error
	offset  int
	advance bool
}

type model struct {
	ctx             context.Context
	store           *db.Store
	path            string
	theme           Theme
	styles          styles
	width           int
	height          int
	objects         []db.Object
	list            table.Model
	grid            table.Model
	preview         db.Preview
	column          int
	dataFocus       bool
	loading         bool
	loadingMore     bool
	err             error
	moreErr         error
	requestID       uint64
	cancel          context.CancelFunc
	schema          *schemaScreen
	schemaRequestID uint64
}

func New(ctx context.Context, store *db.Store, path string, theme Theme) tea.Model {
	return &model{
		ctx:    ctx,
		store:  store,
		path:   path,
		theme:  theme,
		styles: newStyles(theme),
		list:   table.New(table.WithFocused(true), table.WithStyles(theme.tableStyles(true, 0))),
		grid:   table.New(table.WithStyles(theme.tableStyles(false, 0))),
	}
}

func (m *model) Init() tea.Cmd { return m.loadObjects() }

func (m *model) request() (context.Context, context.CancelFunc, uint64) {
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithTimeout(m.ctx, 5*time.Second)
	m.cancel = cancel
	m.requestID++
	m.loading, m.err = true, nil
	m.loadingMore, m.moreErr = false, nil
	return ctx, cancel, m.requestID
}

func (m *model) loadObjects() tea.Cmd {
	ctx, cancel, id := m.request()
	store := m.store
	return func() tea.Msg {
		defer cancel()
		objects, err := store.Objects(ctx)
		return objectsMsg{id, objects, err}
	}
}

func (m *model) loadPreview() tea.Cmd {
	if len(m.objects) == 0 {
		return nil
	}
	ctx, cancel, id := m.request()
	store, name := m.store, m.objects[m.list.Cursor()].Name
	m.preview, m.column = db.Preview{}, 0
	m.grid.SetRows(nil)
	return func() tea.Msg {
		defer cancel()
		preview, err := store.Preview(ctx, name, 0)
		return previewMsg{id: id, preview: preview, err: err}
	}
}

func (m *model) loadMore(advance bool) tea.Cmd {
	if m.loading || !m.preview.HasMore || len(m.objects) == 0 {
		return nil
	}
	ctx, cancel, id := m.request()
	m.loadingMore = true
	store, name := m.store, m.objects[m.list.Cursor()].Name
	offset := len(m.preview.Rows)
	return func() tea.Msg {
		defer cancel()
		preview, err := store.Preview(ctx, name, offset)
		return previewMsg{id: id, preview: preview, err: err, offset: offset, advance: advance}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
	case schemaMsg:
		m.schemaResult(msg)
	case objectsMsg:
		if msg.id != m.requestID {
			return m, nil
		}
		m.loading, m.err = false, msg.err
		if msg.err != nil {
			return m, nil
		}
		m.objects, m.preview, m.column = msg.objects, db.Preview{}, 0
		rows := make([]table.Row, len(msg.objects))
		for i, object := range msg.objects {
			rows[i] = table.Row{display(object.Name), object.Type}
		}
		m.list.SetRows(rows)
		m.list.GotoTop()
		m.grid.SetRows(nil)
		m.resize()
		return m, m.loadPreview()
	case previewMsg:
		if msg.id != m.requestID {
			return m, nil
		}
		m.loading, m.loadingMore = false, false
		if msg.offset > 0 {
			m.moreErr = msg.err
			if msg.err != nil {
				return m, nil
			}
			if msg.offset != len(m.preview.Rows) || !slices.Equal(m.preview.Columns, msg.preview.Columns) {
				m.moreErr = fmt.Errorf("data layout changed; press r to refresh")
				return m, nil
			}
			m.preview.Rows = append(m.preview.Rows, msg.preview.Rows...)
			m.preview.HasMore = msg.preview.HasMore
			m.resize()
			if msg.advance && len(msg.preview.Rows) > 0 {
				m.grid.SetCursor(msg.offset)
			}
			return m, nil
		}
		m.err, m.preview = msg.err, msg.preview
		m.resize()
		m.grid.GotoTop()
	case tea.KeyPressMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			if m.cancel != nil {
				m.cancel()
			}
			m.closeSchema()
			return m, tea.Quit
		}
		if m.schema != nil {
			return m.updateSchema(msg)
		}
		switch msg.String() {
		case "s":
			return m, m.openSchema()
		case "r":
			return m, m.loadObjects()
		case "n":
			if m.dataFocus {
				return m, m.loadMore(false)
			}
		case "tab", "shift+tab":
			m.focus(!m.dataFocus)
			return m, nil
		case "enter":
			m.focus(true)
			return m, nil
		case "esc":
			m.focus(false)
			return m, nil
		case "left", "h":
			if m.dataFocus {
				if left, _ := m.canScrollColumns(); left {
					m.column--
					m.resize()
				}
				return m, nil
			}
		case "right", "l":
			if m.dataFocus {
				if _, right := m.canScrollColumns(); right {
					m.column++
					m.resize()
				}
				return m, nil
			}
		}
		if m.dataFocus {
			if len(m.preview.Rows) > 0 && m.grid.Cursor() == len(m.preview.Rows)-1 &&
				key.Matches(msg, m.grid.KeyMap.LineDown, m.grid.KeyMap.PageDown, m.grid.KeyMap.HalfPageDown) {
				return m, m.loadMore(true)
			}
			m.grid, _ = m.grid.Update(msg)
		} else {
			previous := m.list.Cursor()
			m.list, _ = m.list.Update(msg)
			if previous != m.list.Cursor() {
				return m, m.loadPreview()
			}
		}
	}
	return m, nil
}

func (m *model) focus(data bool) {
	m.dataFocus = data
	m.list.SetStyles(m.theme.tableStyles(!data, m.list.Width()))
	m.grid.SetStyles(m.theme.tableStyles(data, m.grid.Width()))
	if data {
		m.list.Blur()
		m.grid.Focus()
	} else {
		m.list.Focus()
		m.grid.Blur()
	}
}

func (m *model) resize() {
	left := min(36, max(24, m.width/3))
	right := max(10, m.width-left-2)
	height := max(3, m.height-6)
	m.list.SetColumns([]table.Column{
		{Title: "Name", Width: left - 13},
		{Title: "Type", Width: 5},
	})
	m.list.SetWidth(left - 2)
	m.list.SetHeight(height)
	m.grid.SetWidth(right)

	var columns []table.Column
	used := 0
	for i := m.column; i < len(m.preview.Columns); i++ {
		width := max(8, min(24, lipgloss.Width(display(m.preview.Columns[i]))))
		for _, row := range m.preview.Rows {
			width = max(width, min(24, lipgloss.Width(display(row[i]))))
		}
		if used+width+2 > right && len(columns) > 0 {
			break
		}
		width = min(width, right-used-2)
		columns = append(columns, table.Column{Title: display(m.preview.Columns[i]), Width: width})
		used += width + 2
	}
	// Clear rows first because a newly selected table may have fewer columns.
	cursor := m.grid.Cursor()
	m.grid.SetRows(nil)
	m.grid.SetColumns(columns)
	m.grid.SetHeight(height)
	rows := make([]table.Row, len(m.preview.Rows))
	for i, values := range m.preview.Rows {
		for j := range columns {
			rows[i] = append(rows[i], display(values[m.column+j]))
		}
	}
	m.grid.SetRows(rows)
	m.grid.SetCursor(cursor)
	m.list.SetStyles(m.theme.tableStyles(!m.dataFocus, m.list.Width()))
	m.grid.SetStyles(m.theme.tableStyles(m.dataFocus, m.grid.Width()))
	if m.schema != nil {
		m.schema.resize(m.width, m.height)
	}
}

func (m *model) canScrollColumns() (left, right bool) {
	if (m.loading && !m.loadingMore) || m.err != nil || len(m.preview.Columns) == 0 {
		return false, false
	}
	return m.column > 0, m.column+len(m.grid.Columns()) < len(m.preview.Columns)
}

func (m *model) previewTitle(name string, width int) string {
	if (m.loading && !m.loadingMore) || m.err != nil || len(m.preview.Columns) == 0 {
		return m.styles.title.MaxWidth(width).Render(name)
	}
	arrow := func(symbol string, enabled bool) string {
		if enabled {
			return m.styles.accent.Bold(true).Render(symbol)
		}
		return m.styles.muted.Render("·")
	}
	left, right := m.canScrollColumns()
	last := min(m.column+len(m.grid.Columns()), len(m.preview.Columns))
	rangeText := fmt.Sprintf(" %d–%d/%d ", m.column+1, last, len(m.preview.Columns))
	navigation := arrow("←", left) + m.styles.muted.Render(rangeText) + arrow("→", right)
	title := m.styles.title.MaxWidth(max(0, width-lipgloss.Width(navigation)-1)).Render(name)
	gap := max(1, width-lipgloss.Width(title)-lipgloss.Width(navigation))
	// Each rendered segment resets terminal attributes; style the gap explicitly.
	return title + m.styles.app.Render(strings.Repeat(" ", gap)) + navigation
}

func (m *model) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	if m.width < 60 || m.height < 12 {
		view.SetContent(m.styles.app.Width(m.width).Height(m.height).
			Render("sqliteye\nResize the terminal to at least 60 × 12.\nq: quit"))
		return view
	}
	if m.schema != nil {
		return m.schemaView()
	}
	left := min(36, max(24, m.width/3))
	panel := func(content string, width int, focused bool) string {
		style := m.styles.panel
		if focused {
			style = m.styles.focusedPanel
		}
		return style.Width(width).Height(m.height - 3).Render(content)
	}
	name := "Preview"
	if len(m.objects) > 0 {
		name = display(m.objects[m.list.Cursor()].Name)
	}
	body := m.grid.View()
	status := fmt.Sprintf("%d rows", len(m.preview.Rows))
	statusStyle := m.styles.status
	if m.preview.HasMore {
		status += " · n: more"
		statusStyle = m.styles.warning
	} else {
		status += " · all loaded"
	}
	if m.loadingMore {
		status = fmt.Sprintf("%d rows · loading more…", len(m.preview.Rows))
		statusStyle = m.styles.accent
	}
	status += fmt.Sprintf(" · columns %d–%d/%d", min(m.column+1, len(m.preview.Columns)),
		min(m.column+len(m.grid.Columns()), len(m.preview.Columns)), len(m.preview.Columns))
	if m.loading && !m.loadingMore {
		body, status = m.styles.accent.Render("Loading…"), "Loading…"
		statusStyle = m.styles.accent
	} else if m.err != nil {
		body, status = m.styles.error.Render("Unable to load data."), "Error: "+display(m.err.Error())
		statusStyle = m.styles.error
	} else if m.moreErr != nil {
		status = fmt.Sprintf("%d rows · n: retry · %s", len(m.preview.Rows), display(m.moreErr.Error()))
		statusStyle = m.styles.error
	} else if len(m.objects) == 0 {
		body, status = m.styles.muted.Render("No tables or views."), "Empty database"
	} else if len(m.preview.Rows) == 0 {
		body = m.styles.muted.Render("No rows.")
	}
	titleStyle := m.styles.title
	panels := lipgloss.JoinHorizontal(lipgloss.Top,
		panel(titleStyle.Render("Tables & views")+"\n"+m.list.View(), left, !m.dataFocus),
		panel(m.previewTitle(name, m.width-left-2)+"\n"+body, m.width-left, m.dataFocus),
	)
	line := func(style lipgloss.Style, text string) string {
		return style.Width(m.width).MaxWidth(m.width).MaxHeight(1).Render(text)
	}
	view.SetContent(m.styles.app.Width(m.width).Height(m.height).Render(strings.Join([]string{
		line(titleStyle, "[sqliteye]  "+display(m.path)+"  [read-only]"),
		panels,
		line(statusStyle, status),
		line(m.styles.help, "s: schema  tab: focus  n: more  ↑/↓ j/k: rows  ←/→ h/l: columns  r: refresh  q: quit"),
	}, "\n")))
	return view
}

// Keep database text on one line and prevent terminal control sequences.
func display(value any) string {
	if value == nil {
		return "NULL"
	}
	if blob, ok := value.([]byte); ok {
		return fmt.Sprintf("<BLOB %d bytes>", len(blob))
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '�'
		}
		return r
	}, fmt.Sprint(value))
}
