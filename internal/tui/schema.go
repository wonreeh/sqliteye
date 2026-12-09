package tui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/wonreeh/sqliteye/internal/db"
)

var schemaTabs = [...]string{"1 Columns", "2 SQL", "3 Indexes", "4 Foreign keys"}

type schemaMsg struct {
	id   uint64
	data db.Schema
	err  error
}

type schemaScreen struct {
	object    db.Object
	data      db.Schema
	viewport  viewport.Model
	tab       int
	loading   bool
	err       error
	requestID uint64
	cancel    context.CancelFunc
}

func (m *model) openSchema() tea.Cmd {
	if len(m.objects) == 0 {
		return nil
	}
	m.schema = &schemaScreen{
		object:   m.objects[m.list.Cursor()],
		viewport: viewport.New(),
	}
	m.schema.viewport.SoftWrap = true
	m.schema.viewport.Style = m.styles.app
	m.schema.resize(m.width, m.height)
	return m.loadSchema()
}

func (m *model) loadSchema() tea.Cmd {
	s := m.schema
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithTimeout(m.ctx, 5*time.Second)
	m.schemaRequestID++
	s.requestID, s.cancel = m.schemaRequestID, cancel
	s.loading, s.err = true, nil
	id, store, name := s.requestID, m.store, s.object.Name
	return func() tea.Msg {
		defer cancel()
		data, err := store.Schema(ctx, name)
		return schemaMsg{id: id, data: data, err: err}
	}
}

func (m *model) closeSchema() {
	if m.schema != nil && m.schema.cancel != nil {
		m.schema.cancel()
	}
	m.schema = nil
}

func (m *model) schemaResult(msg schemaMsg) {
	s := m.schema
	if s == nil || msg.id != s.requestID {
		return
	}
	s.loading, s.err, s.data = false, msg.err, msg.data
	if msg.err == nil {
		s.object = msg.data.Object
	}
	s.updateContent()
}

func (m *model) updateSchema(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := m.schema
	tab := s.tab
	switch msg.String() {
	case "esc", "s":
		m.closeSchema()
		return m, nil
	case "r":
		return m, m.loadSchema()
	case "tab", "right", "l":
		tab = (s.tab + 1) % len(schemaTabs)
	case "shift+tab", "left", "h":
		tab = (s.tab + len(schemaTabs) - 1) % len(schemaTabs)
	case "1", "2", "3", "4":
		tab = int(msg.String()[0] - '1')
	case "g", "home":
		s.viewport.GotoTop()
		return m, nil
	case "G", "end":
		s.viewport.GotoBottom()
		return m, nil
	default:
		var cmd tea.Cmd
		s.viewport, cmd = s.viewport.Update(msg)
		return m, cmd
	}
	if tab != s.tab {
		s.tab = tab
		s.updateContent()
	}
	return m, nil
}

func (s *schemaScreen) resize(width, height int) {
	s.viewport.SetWidth(max(1, width-4))
	s.viewport.SetHeight(max(1, height-7))
	s.viewport.SetYOffset(s.viewport.YOffset())
}

func (s *schemaScreen) updateContent() {
	s.viewport.SetContent(s.content())
	s.viewport.GotoTop()
}

func (s *schemaScreen) content() string {
	var out strings.Builder
	switch s.tab {
	case 0:
		fmt.Fprintf(&out, "Columns (%d)\n\n", len(s.data.Columns))
		for _, column := range s.data.Columns {
			typeName := display(column.Type)
			if typeName == "" {
				typeName = "(unspecified)"
			}
			fmt.Fprintf(&out, "%d. %s  %s\n", column.Position+1, display(column.Name), typeName)
			notNull, primaryKey, defaultSQL := "no", "no", "(none)"
			if column.NotNull {
				notNull = "yes"
			}
			if column.PrimaryKey > 0 {
				primaryKey = fmt.Sprintf("#%d", column.PrimaryKey)
			}
			if column.DefaultSQL != nil {
				defaultSQL = display(*column.DefaultSQL)
			}
			fmt.Fprintf(&out, "   Declared NOT NULL: %s · PK: %s\n   Default: %s\n", notNull, primaryKey, defaultSQL)
			switch column.Hidden {
			case 1:
				out.WriteString("   Hidden column\n")
			case 2:
				out.WriteString("   Generated: VIRTUAL\n")
			case 3:
				out.WriteString("   Generated: STORED\n")
			}
			out.WriteByte('\n')
		}
	case 1:
		if s.data.SQL == "" {
			return "No CREATE statement available."
		}
		return schemaText(s.data.SQL)
	case 2:
		if len(s.data.Indexes) == 0 {
			return "No indexes."
		}
		for _, index := range s.data.Indexes {
			origin := map[string]string{"c": "CREATE INDEX", "u": "UNIQUE constraint", "pk": "PRIMARY KEY"}[index.Origin]
			if origin == "" {
				origin = display(index.Origin)
			}
			fmt.Fprintf(&out, "%s\n   Unique: %t · Partial: %t · Origin: %s\n", display(index.Name), index.Unique, index.Partial, origin)
			var keys, auxiliary []string
			for _, column := range index.Columns {
				name := "(expression)"
				if column.Name != nil {
					name = display(*column.Name)
				} else if column.CID == -1 {
					name = "rowid"
				}
				if column.Key {
					if column.Descending {
						name += " DESC"
					} else {
						name += " ASC"
					}
					if column.Collation != "" {
						name += " COLLATE " + display(column.Collation)
					}
					keys = append(keys, name)
				} else {
					auxiliary = append(auxiliary, name)
				}
			}
			fmt.Fprintf(&out, "   Columns: %s\n", strings.Join(keys, ", "))
			if len(auxiliary) > 0 {
				fmt.Fprintf(&out, "   Auxiliary: %s\n", strings.Join(auxiliary, ", "))
			}
			if index.SQL != "" {
				fmt.Fprintf(&out, "\n%s\n", schemaText(index.SQL))
			} else {
				out.WriteString("   Automatic index; no CREATE INDEX statement.\n")
			}
			out.WriteByte('\n')
		}
	case 3:
		if len(s.data.ForeignKeys) == 0 {
			return "No foreign keys."
		}
		for _, key := range s.data.ForeignKeys {
			var from, to []string
			for _, column := range key.Columns {
				from = append(from, display(column.From))
				if column.To == nil {
					to = append(to, "(parent primary key)")
				} else {
					to = append(to, display(*column.To))
				}
			}
			fmt.Fprintf(&out, "Foreign key #%d\n   (%s) → %s (%s)\n", key.ID+1,
				strings.Join(from, ", "), display(key.Table), strings.Join(to, ", "))
			fmt.Fprintf(&out, "   ON UPDATE %s · ON DELETE %s\n\n", display(key.OnUpdate), display(key.OnDelete))
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

// Preserve SQL formatting while preventing terminal control sequences.
func schemaText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return '�'
		}
		return r
	}, text)
}

// schemaTabBar includes the panel's top edge, leaving an opening below the
// active tab. Reserve the same space for each tab so labels stay put on switch.
func (m *model) schemaTabBar() string {
	top := []rune(strings.Repeat(" ", m.width))
	bottom := []rune("╭" + strings.Repeat("─", m.width-2) + "╮")
	labels := []string{m.styles.app.Render("  ")}
	position := 2
	for i, name := range schemaTabs {
		if i > 0 {
			labels = append(labels, m.styles.app.Render(" "))
			position++
		}
		width := lipgloss.Width(name) + 4 // label padding plus the two side borders
		if i == m.schema.tab {
			end := position + width - 1
			top[position], top[end] = '╭', '╮'
			bottom[position], bottom[end] = '╯', '╰'
			for x := position + 1; x < end; x++ {
				top[x], bottom[x] = '─', ' '
			}
			labels = append(labels, m.styles.accent.Render("│")+
				m.styles.activeTab.Render(name)+m.styles.accent.Render("│"))
		} else {
			labels = append(labels, m.styles.app.Render(" ")+m.styles.tab.Render(name)+m.styles.app.Render(" "))
		}
		position += width
	}
	labels = append(labels, m.styles.app.Render(strings.Repeat(" ", max(0, m.width-position))))
	return strings.Join([]string{
		m.styles.accent.Render(string(top)), strings.Join(labels, ""), m.styles.accent.Render(string(bottom)),
	}, "\n")
}

func (m *model) schemaView() tea.View {
	s := m.schema
	line := func(style lipgloss.Style, text string) string {
		return style.Width(m.width).MaxWidth(m.width).MaxHeight(1).Render(text)
	}
	body := s.viewport.View()
	status := fmt.Sprintf("%d columns · %d indexes · %d foreign keys · %.0f%%",
		len(s.data.Columns), len(s.data.Indexes), len(s.data.ForeignKeys), s.viewport.ScrollPercent()*100)
	statusStyle := m.styles.status
	if s.loading {
		body, status = m.styles.accent.Render("Loading schema…"), "Loading schema…"
		statusStyle = m.styles.accent
	} else if s.err != nil {
		body, status = m.styles.error.Render("Unable to load schema. Press r to retry."), "Error: "+display(s.err.Error())
		statusStyle = m.styles.error
	}
	// The tab bar supplies the top edge; continue with only the sides and bottom.
	panel := m.styles.focusedPanel.BorderTop(false).Padding(0, 1).
		Width(m.width).Height(m.height - 6).Render(body)
	content := strings.Join([]string{
		line(m.styles.title, "[sqliteye] Schema: "+display(s.object.Name)+" ("+display(s.object.Type)+")"),
		m.schemaTabBar(), panel, line(statusStyle, status),
		line(m.styles.help, "esc: back  1–4/tab: section  ↑/↓ j/k: scroll  r: reload  q: quit"),
	}, "\n")
	view := tea.NewView(m.styles.app.Width(m.width).Height(m.height).Render(content))
	view.AltScreen = true
	return view
}
