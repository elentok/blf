package top

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	memoryWidth    = 10
	rowBarWidth    = 16
	coresWidth     = 8
	guideIndent    = 4  // before a tree guide, inside the name column
	otherColumns   = 42 // everything on a list line but the name column
	linesBelowList = 1  // the help line
)

// Cores from which a number is colored, and below which it is only a dot.
const (
	idleCores   = 0.05
	yellowCores = 0.25
	redCores    = 0.7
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
	lines = append(lines, "", viewLine(m.width), "", columnHeading(m.width))
	list := m.list()
	fit := max(0, m.height-len(lines)-linesBelowList)
	lines = append(lines, list[:min(fit, len(list))]...)
	return strings.Join(lines, "\n")
}

func viewLine(width int) string {
	left := "  " + activeViewStyle.Render("Grouped") + "   " + dimStyle.Render("Tree")
	right := dimStyle.Render("sorted by impact")
	gap := max(1, width-2-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right + "  "
}

func columnHeading(width int) string {
	return dimStyle.Render(fmt.Sprintf("    %-*s%*s%*s%*s  ", nameWidth(width), "APP",
		memoryWidth, "MEMORY", 2+rowBarWidth, "", coresWidth, "CORES"))
}

// nameWidth is the name column, which takes the spare width.
func nameWidth(width int) int { return max(0, width-otherColumns) }

// list returns the screen lines of the list, with a blank line between rows.
func (m Model) list() []string {
	var biggest uint64
	for _, row := range m.rows {
		biggest = max(biggest, row.Memory)
	}
	lines := m.lines()
	selected := m.selectedIndex(lines)

	var out []string
	for i, line := range lines {
		if line.kind == rowLine && i > 0 {
			out = append(out, "")
		}
		w := lineWriter{selected: i == selected}
		w.writeLine(line, m.openState(line.row), nameWidth(m.width), biggest, m.cfg.Home)
		out = append(out, w.String())
	}
	return out
}

// lineWriter builds one list line. Every part of the selected line needs the
// background itself, because each styled part ends with a reset.
type lineWriter struct {
	strings.Builder
	selected bool
}

func (w *lineWriter) on(style lipgloss.Style) lipgloss.Style {
	if w.selected {
		return style.Background(lipgloss.Color(colorSurface0))
	}
	return style
}

func (w *lineWriter) add(style lipgloss.Style, text string) {
	if text != "" {
		w.WriteString(w.on(style).Render(text))
	}
}

func (w *lineWriter) space(n int) { w.add(plainStyle, strings.Repeat(" ", max(0, n))) }

func (w *lineWriter) writeLine(line listItem, level openLevel, width int, biggest uint64, home string) {
	w.space(2)
	if w.selected {
		w.add(lavenderStyle, "▌ ")
	} else {
		w.space(2)
	}

	switch line.kind {
	case rowLine:
		arrow, count := "  ", ""
		if n := len(line.row.Procs); n > 1 {
			arrow, count = "▸ ", fmt.Sprintf("  %d", n)
			if level != closedRow {
				arrow = "▾ "
			}
		}
		name := ansi.Truncate(line.row.Name, max(0, width-lipgloss.Width(arrow+count)), "…")
		w.add(subStyle, arrow)
		w.add(boldStyle, name)
		w.add(dimStyle, count)
		note := line.row.Note
		if level != closedRow {
			note = line.row.OpenNote
		}
		used := lipgloss.Width(arrow + name + count)
		note = cutNote(note, width-used)
		w.add(dimStyle, note)
		w.space(width - used - lipgloss.Width(note))
		w.numbers(textStyle, lavenderStyle, line.row.Memory, biggest, line.row.Cores, line.row.CPUKnown)
	case processLine:
		w.label(line.last, subStyle, processText(line.row, line.proc, home), line.proc.Note, width)
		w.numbers(subStyle, processBarStyle, line.proc.Memory, biggest, line.proc.Cores, line.proc.CPUKnown)
	case hiddenLine:
		var memory uint64
		for _, p := range line.hidden {
			memory += p.Memory
		}
		w.label(line.last, dimStyle, fmt.Sprintf("%d more · %s", len(line.hidden), formatMemory(memory)), "", width)
		w.space(memoryWidth + 2 + rowBarWidth + coresWidth)
	}
	w.space(2)
}

// cutNote is the note with the gap before it, cut to the room that is left.
func cutNote(note string, room int) string {
	// Less than the gap, a letter and "…" says nothing.
	if note == "" || room < 4 {
		return ""
	}
	return ansi.Truncate("  "+note, room, "…")
}

// label writes a line below an open row, filling the name column. A long text
// gives way to its note, but never beyond its first part.
func (w *lineWriter) label(last bool, style lipgloss.Style, text, note string, width int) {
	guide := "├ "
	if last {
		guide = "└ "
	}
	indent := min(guideIndent, width)
	guide = ansi.Truncate(guide, width-indent, "")
	room := width - indent - lipgloss.Width(guide)
	first, _, _ := strings.Cut(text, "  ")
	textRoom := room
	if note != "" {
		textRoom = max(room-lipgloss.Width("  "+note), min(room, lipgloss.Width(first)))
	}
	text = ansi.Truncate(text, textRoom, "…")
	note = cutNote(note, room-lipgloss.Width(text))
	w.space(indent)
	w.add(guideStyle, guide)
	w.add(style, text)
	w.add(dimStyle, note)
	w.space(room - lipgloss.Width(text+note))
}

// numbers writes the memory, memory bar and cores columns.
func (w *lineWriter) numbers(memoryStyle, barStyle lipgloss.Style, memory, biggest uint64, cores float64, known bool) {
	w.add(memoryStyle, fmt.Sprintf("%*s", memoryWidth, formatMemory(memory)))
	w.space(2)
	fraction := 0.0
	if biggest > 0 {
		fraction = float64(memory) / float64(biggest)
	}
	track := trackStyle
	if w.selected {
		track = selectedTrackStyle
	}
	w.WriteString(drawBar(fraction, rowBarWidth, w.on(barStyle), w.on(track)))
	style, text := coresCell(cores, known)
	// fmt pads by runes, which is right for the dot and the ellipsis.
	w.add(style, fmt.Sprintf("%*s", coresWidth, text))
}

func coresCell(cores float64, known bool) (lipgloss.Style, string) {
	switch {
	case !known:
		return dimStyle, "…"
	case cores < idleCores:
		return dimStyle, "·"
	}
	style := textStyle
	switch {
	case cores >= redCores:
		style = redStyle
	case cores >= yellowCores:
		style = yellowStyle
	}
	return style, fmt.Sprintf("%.1f", cores)
}
