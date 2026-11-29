package top

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

// render is blank until the first read, so the first screen already has memory
// numbers.
func (m Model) render() string {
	if !m.loaded {
		return ""
	}
	lines := []string{""}
	lines = append(lines, header(m.totals, m.busy, m.width)...)
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}
