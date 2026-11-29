package top

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type keyEntry struct{ keys, text string }

// boxColumnText is the width of a text that has another key to its right.
const boxColumnText = 14

// helpLineKeys are the entries of the help line, in order.
var helpLineKeys = []keyEntry{
	{"↑↓", "move"}, {"←→", "open"}, {"x", "quit"}, {"X", "force quit"}, {"/", "search"},
	{"s", "sort"}, {"tab", "view"}, {"q", "exit"}, {"?", "help"},
}

// boxRows are the keys of the help box. The entries of a row share a line only on
// a short screen, so their texts have to fit side by side at the narrowest width.
var boxRows = [][]keyEntry{
	{{"↑ ↓ j k", "move"}},
	{{"g G", "top, bottom"}, {"→ l", "open"}},
	{{"← h", "close or go to parent"}},
	{{"enter", "open or close"}},
	{{"tab", "switch view"}},
	{{"s", "sort"}, {"/", "search"}},
	{{"esc", "clear search"}},
	{{"x", "quit"}, {"X", "force quit"}},
	{{"?", "help"}, {"q ctrl+c", "exit"}},
}

// bottomLine is the last screen line. A typed search keeps it, so a note waits
// until the typing ends.
func (m Model) bottomLine() string {
	key, text := onBase(lavenderStyle.Bold(true)), onBase(subStyle)
	prompt := onBase(plainStyle).Render(" ") + key.Render("/ ")
	// The room for the search text, after the leading space and the prompt.
	room := m.width - 3
	switch {
	case m.search.typing:
		typed := m.search.text
		// The end of a long text stays, with the cursor.
		if over := ansi.StringWidth(typed) - (room - 1); over > 0 {
			typed = ansi.TruncateLeft(typed, over+1, "…")
		}
		return fullWidth(prompt+onBase(textStyle).Render(typed+"▏"), m.width)
	case m.note != "":
		return noteLine(m.note, m.width)
	case m.search.text != "":
		clear := onBase(plainStyle).Render("   ") + key.Render("esc") + text.Render(" clear")
		kept := ansi.Truncate(m.search.text, max(0, room-lipgloss.Width(clear)), "…")
		return fullWidth(prompt+onBase(textStyle).Render(kept)+clear, m.width)
	}
	render := func(entry keyEntry) string {
		return key.Render(entry.keys) + text.Render(" ") + text.Render(entry.text)
	}
	gap := "   "
	if isNarrow(m.width) {
		gap = "  "
	}
	gap = onBase(plainStyle).Render(gap)
	// The last entry, help, always shows. The others fit in from the front.
	last := render(helpLineKeys[len(helpLineKeys)-1])
	room = m.width - 1 - lipgloss.Width(last)
	line := onBase(plainStyle).Render(" ")
	for _, entry := range helpLineKeys[:len(helpLineKeys)-1] {
		part := render(entry) + gap
		if room -= lipgloss.Width(part); room < 0 {
			break
		}
		line += part
	}
	return fullWidth(line+last, m.width)
}

// onBase gives a part of the bottom line its background, which each part needs
// because the one before it ends with a reset.
func onBase(style lipgloss.Style) lipgloss.Style {
	return style.Background(lipgloss.Color(colorBase))
}

// fullWidth cuts or fills a bottom line to the screen width.
func fullWidth(line string, width int) string {
	line = ansi.Truncate(line, width, "…")
	if fill := width - ansi.StringWidth(line); fill > 0 {
		line += onBase(plainStyle).Render(strings.Repeat(" ", fill))
	}
	return line
}

// helpBox is the box with all keys, one per line if the screen height allows it.
func helpBox(height int) []string {
	// fmt pads by runes, which is right for the arrows.
	render := func(entry keyEntry, textWidth int) string {
		return lavenderStyle.Bold(true).Render(fmt.Sprintf("%-11s", entry.keys)) +
			subStyle.Render(fmt.Sprintf("%-*s", textWidth, entry.text))
	}
	var tall, short []string
	for _, row := range boxRows {
		line := ""
		for i, entry := range row {
			tall = append(tall, render(entry, 0))
			textWidth := 0
			if i < len(row)-1 {
				textWidth = boxColumnText
			}
			line += render(entry, textWidth)
		}
		short = append(short, line)
	}
	// The title and the two border lines come on top of the keys.
	if height < len(tall)+3 {
		tall = short
	}
	lines := append([]string{boldStyle.Render("Keys")}, tall...)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(colorSurface2)).
		Padding(0, 1).
		Render(strings.Join(lines, "\n"))
	return strings.Split(box, "\n")
}

// overlay draws the box in the middle of the screen lines, which turn faint and
// lose their colors and the selection background.
func overlay(lines, box []string, width int) []string {
	boxWidth := lipgloss.Width(box[0])
	x := max(0, (width-boxWidth)/2)
	y := max(0, (len(lines)-len(box))/2)
	faint := textStyle.Faint(true)
	out := make([]string, len(lines))
	for i, line := range lines {
		plain := ansi.Strip(line)
		if i < y || i >= y+len(box) {
			out[i] = faint.Render(plain)
			continue
		}
		left := ansi.Truncate(plain, x, "")
		left += strings.Repeat(" ", x-ansi.StringWidth(left))
		right := ansi.TruncateLeft(plain, x+boxWidth, "")
		out[i] = ansi.Truncate(faint.Render(left)+box[i-y]+faint.Render(right), width, "")
	}
	return out
}
