package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

// Browse and query results scroll independently but share the same layout.
type resultGrid struct {
	grid   table.Model
	column int
}

func newResultGrid(theme Theme) resultGrid {
	return resultGrid{grid: table.New(table.WithStyles(theme.tableStyles(false, 0)))}
}

func (m *resultGrid) resize(names []string, valuesByRow [][]any, right, height int) {
	m.grid.SetWidth(right)

	var columns []table.Column
	used := 0
	for i := m.column; i < len(names); i++ {
		width := max(8, min(24, lipgloss.Width(display(names[i]))))
		for _, row := range valuesByRow {
			width = max(width, min(24, lipgloss.Width(display(row[i]))))
		}
		if used+width+2 > right && len(columns) > 0 {
			break
		}
		width = min(width, right-used-2)
		columns = append(columns, table.Column{Title: display(names[i]), Width: width})
		used += width + 2
	}
	// Clear rows first because a newly selected table may have fewer columns.
	cursor := m.grid.Cursor()
	m.grid.SetRows(nil)
	m.grid.SetColumns(columns)
	m.grid.SetHeight(height)
	rows := make([]table.Row, len(valuesByRow))
	for i, values := range valuesByRow {
		for j := range columns {
			rows[i] = append(rows[i], display(values[m.column+j]))
		}
	}
	m.grid.SetRows(rows)
	m.grid.SetCursor(cursor)
}

func (m *resultGrid) scrollable(count int) (left, right bool) {
	return m.column > 0, m.column+len(m.grid.Columns()) < count
}

func (m *resultGrid) title(styles styles, name string, names []string, width int) string {
	if len(names) == 0 {
		return styles.title.MaxWidth(width).Render(name)
	}
	arrow := func(symbol string, enabled bool) string {
		if enabled {
			return styles.accent.Bold(true).Render(symbol)
		}
		return styles.muted.Render("·")
	}
	left, right := m.scrollable(len(names))
	last := min(m.column+len(m.grid.Columns()), len(names))
	rangeText := fmt.Sprintf(" %d–%d/%d ", m.column+1, last, len(names))
	navigation := arrow("←", left) + styles.muted.Render(rangeText) + arrow("→", right)
	title := styles.title.MaxWidth(max(0, width-lipgloss.Width(navigation)-1)).Render(name)
	gap := max(1, width-lipgloss.Width(title)-lipgloss.Width(navigation))
	// Each rendered segment resets terminal attributes; style the gap explicitly.
	return title + styles.app.Render(strings.Repeat(" ", gap)) + navigation
}

func rowCount(n int) string {
	if n == 1 {
		return "1 row"
	}
	return fmt.Sprintf("%d rows", n)
}
