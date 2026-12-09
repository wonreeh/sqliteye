package tui

import (
	"fmt"
	"image/color"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

// Theme defines semantic colors shared by every part of the interface.
type Theme struct {
	Background         color.Color
	Text               color.Color
	Muted              color.Color
	Accent             color.Color
	Border             color.Color
	SelectedText       color.Color
	SelectedBackground color.Color
	InactiveSelection  color.Color
	Error              color.Color
	Warning            color.Color
}

// ParseTheme returns a built-in palette. The CLI defaults to dark.
func ParseTheme(name string) (Theme, error) {
	switch name {
	case "dark":
		return Theme{
			Background:         lipgloss.Color("#1E1E2E"),
			Text:               lipgloss.Color("#CDD6F4"),
			Muted:              lipgloss.Color("#A6ADC8"),
			Accent:             lipgloss.Color("#89B4FA"),
			Border:             lipgloss.Color("#585B70"),
			SelectedText:       lipgloss.Color("#1E1E2E"),
			SelectedBackground: lipgloss.Color("#89B4FA"),
			InactiveSelection:  lipgloss.Color("#313244"),
			Error:              lipgloss.Color("#F38BA8"),
			Warning:            lipgloss.Color("#F9E2AF"),
		}, nil
	case "light":
		return Theme{
			Background:         lipgloss.Color("#EFF1F5"),
			Text:               lipgloss.Color("#4C4F69"),
			Muted:              lipgloss.Color("#5C5F77"),
			Accent:             lipgloss.Color("#1E66F5"),
			Border:             lipgloss.Color("#8C8FA1"),
			SelectedText:       lipgloss.Color("#FFFFFF"),
			SelectedBackground: lipgloss.Color("#1E66F5"),
			InactiveSelection:  lipgloss.Color("#DCE0E8"),
			Error:              lipgloss.Color("#D20F39"),
			Warning:            lipgloss.Color("#8F5700"),
		}, nil
	default:
		return Theme{}, fmt.Errorf("unknown theme %q: choose dark or light", name)
	}
}

type styles struct {
	app          lipgloss.Style
	title        lipgloss.Style
	panel        lipgloss.Style
	focusedPanel lipgloss.Style
	status       lipgloss.Style
	help         lipgloss.Style
	muted        lipgloss.Style
	accent       lipgloss.Style
	error        lipgloss.Style
	warning      lipgloss.Style
	tab          lipgloss.Style
	activeTab    lipgloss.Style
}

func newStyles(theme Theme) styles {
	base := lipgloss.NewStyle().Foreground(theme.Text).Background(theme.Background)
	panel := base.Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.Border).BorderBackground(theme.Background)
	return styles{
		app:          base,
		title:        base.Foreground(theme.Accent).Bold(true),
		panel:        panel,
		focusedPanel: panel.BorderForeground(theme.Accent),
		status:       base,
		help:         base.Foreground(theme.Muted),
		muted:        base.Foreground(theme.Muted),
		accent:       base.Foreground(theme.Accent),
		error:        base.Foreground(theme.Error),
		warning:      base.Foreground(theme.Warning),
		tab:          base.Foreground(theme.Muted).Padding(0, 1),
		activeTab:    base.Foreground(theme.Accent).Bold(true).Padding(0, 1),
	}
}

func (theme Theme) tableStyles(focused bool, width int) table.Styles {
	s := table.DefaultStyles()
	s.Header = s.Header.Foreground(theme.Accent).Background(theme.Background)
	// Cells inherit panel colors so they do not override the selected row style.
	// Fill the table viewport, including the blank space after the last column.
	s.Selected = s.Selected.Width(max(0, width)).
		Foreground(theme.Text).Background(theme.InactiveSelection).Bold(false)
	if focused {
		s.Selected = s.Selected.Foreground(theme.SelectedText).Background(theme.SelectedBackground).Bold(true)
	}
	return s
}
