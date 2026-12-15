package tui

import (
	"hash/fnv"

	"github.com/charmbracelet/lipgloss"
)

var sourcePalette = []lipgloss.Color{
	lipgloss.Color("42"),
	lipgloss.Color("39"),
	lipgloss.Color("214"),
	lipgloss.Color("177"),
	lipgloss.Color("204"),
	lipgloss.Color("114"),
	lipgloss.Color("81"),
	lipgloss.Color("221"),
}

func sourceColor(name string) lipgloss.Color {
	if name == "All" {
		return lipgloss.Color("42")
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return sourcePalette[int(h.Sum32())%len(sourcePalette)]
}

var (
	styleAppBadge = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("16")).
			Background(lipgloss.Color("42")).
			Padding(0, 1)

	styleDate = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("252"))

	stylePaneFocused = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("42")).
				Padding(0, 1)

	stylePaneBlurred = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("238")).
				Padding(0, 1)

	stylePaneTitleFocused = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("42"))

	stylePaneTitleBlurred = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("245"))

	styleRowSelected = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("255")).
				Background(lipgloss.Color("236"))

	styleCursorBar = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("42"))

	styleUnreadDot = lipgloss.NewStyle().
			Foreground(lipgloss.Color("42"))

	styleReadMark = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	styleReadTitle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("242"))

	styleMuted = lipgloss.NewStyle().
			Foreground(lipgloss.Color("244"))

	styleLink = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39")).
			Underline(true)

	styleStatus = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("42"))

	styleSearchBadge = lipgloss.NewStyle().
				Foreground(lipgloss.Color("16")).
				Background(lipgloss.Color("214")).
				Padding(0, 1)
)

func renderSourceDot(name string) string {
	return lipgloss.NewStyle().Foreground(sourceColor(name)).Render("●")
}

func renderSourcePill(name string) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(sourceColor(name)).
		Render(name)
}
