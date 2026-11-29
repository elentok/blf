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
	linesBelowList = 1  // the help line or the bottom note
)

// Screen sizes below which the layout gives something up.
const (
	narrowBelow    = 80 // columns: no owner notes and no row memory bar
	rowGapsBelow   = 30 // lines: no blank lines between app rows
	spacersBelow   = 16 // lines: no swap line and no blank lines
	minWidth       = 50
	minHeight      = 12
	tooSmallNotice = "terminal too small"
)

func isNarrow(width int) bool { return width < narrowBelow }

// tooSmall is false before the first window size.
func (m Model) tooSmall() bool {
	return m.width > 0 && (m.width < minWidth || m.height < minHeight)
}

// Cores from which a number is colored, and below which it is only a dot.
const (
	idleCores   = 0.05
	yellowCores = 0.25
	redCores    = 0.7
)

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.ReportFocus = true
	return v
}

// render puts the bottom line on the last screen line. Before the first read
// only a note, a typed search or the help box shows anything.
func (m Model) render() string {
	if m.tooSmall() {
		return ansi.Truncate(tooSmallNotice, m.width, "…")
	}
	lines := m.screen()
	if m.height > 0 && (m.loaded || m.note != "" || m.search.typing || m.help) {
		above := m.height - 1
		for len(lines) < above {
			lines = append(lines, "")
		}
		lines = append(lines[:above], m.bottomLine())
	}
	var box []string
	switch {
	case m.confirm != nil:
		box = m.confirm.lines(m.width, m.height)
	case m.help:
		box = helpBox(m.height)
	}
	if box != nil {
		lines = overlay(lines, box, m.width)
		lines = lines[:min(len(lines), m.height)]
	}
	return strings.Join(lines, "\n")
}

// screen is empty until the first read, so the first screen already has memory
// numbers.
func (m Model) screen() []string {
	if !m.loaded {
		return nil
	}
	lines := m.aboveList()
	items, slots, selected := m.listSlots()
	if len(items) == 0 && m.search.text != "" {
		return append(lines, dimStyle.Render("    no matches"))
	}
	fit := m.listHeight(len(lines))
	top := scrollTop(m.top, selected, len(slots), fit)
	shown := m.renderSlots(items, slots[top:min(top+fit, len(slots))])
	if fit > 1 && top+fit < len(slots) {
		shown[fit-1] = moreBelow(slots[top+fit-1:])
	}
	return append(lines, shown...)
}

// aboveList are the screen lines before the list.
func (m Model) aboveList() []string {
	head := header(m.totals, m.busy, m.width)
	view, heading := viewLine(m.width, m.order, m.tree), columnHeading(m.width, m.order, m.tree)
	if m.height < spacersBelow {
		return []string{head[0], view, heading}
	}
	return []string{"", head[0], head[1], "", view, "", heading}
}

// listHeight is how many screen lines the list gets below the given number.
func (m Model) listHeight(above int) int { return max(0, m.height-above-linesBelowList) }

// scroll keeps the scroll position, so that the list moves only when the
// selection would leave it.
func (m *Model) scroll() {
	// The position has to survive until the terminal is big enough again.
	if m.tooSmall() {
		return
	}
	_, slots, selected := m.listSlots()
	m.top = scrollTop(m.top, selected, len(slots), m.listHeight(len(m.aboveList())))
}

// scrollTop is the first of total lines to show in fit screen lines: the one
// nearest to top that shows the selected line. With lines hidden below, the last
// screen line is taken by their count.
func scrollTop(top, selected, total, fit int) int {
	last := max(0, total-fit)
	top = min(top, last, selected)
	if room := max(1, fit-1); selected >= top+room && top+fit < total {
		top = selected - room + 1
	}
	return max(0, min(top, last))
}

// moreBelow counts the hidden lines that can be selected, so not the blank ones.
func moreBelow(hidden []int) string {
	count := 0
	for _, slot := range hidden {
		if slot != blankSlot {
			count++
		}
	}
	return dimStyle.Render(fmt.Sprintf("    ↓ %d more", count))
}

func viewLine(width int, order sortOrder, tree bool) string {
	grouped, other := activeViewStyle, dimStyle
	if tree {
		grouped, other = other, grouped
	}
	left := "  " + grouped.Render("Grouped") + "   " + other.Render("Tree")
	right := dimStyle.Render("sorted by " + order.String())
	gap := max(1, width-2-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right + "  "
}

// columnHeading marks the sorted column. Impact order sorts by no single one.
func columnHeading(width int, order sortOrder, tree bool) string {
	names := "APP"
	if tree {
		names = "PROCESS"
	}
	// fmt pads by runes, which is right for the arrow.
	column := func(title string, width int, sorted bool) string {
		style := dimStyle
		if sorted {
			title, style = title+" ▾", sortedStyle
		}
		return style.Render(fmt.Sprintf("%*s", width, title))
	}
	return dimStyle.Render(fmt.Sprintf("    %-*s", nameWidth(width), names)) +
		column("MEMORY", memoryWidth, order == byMemory) +
		dimStyle.Render(strings.Repeat(" ", barColumns(width))) +
		column("CORES", coresWidth, order == byCPU) +
		dimStyle.Render("  ")
}

// nameWidth is the name column, which takes the spare width.
func nameWidth(width int) int {
	return max(0, width-otherColumns+2+rowBarWidth-barColumns(width))
}

// barColumns is the width of the row memory bar with the gap before it.
func barColumns(width int) int {
	if isNarrow(width) {
		return 0
	}
	return 2 + rowBarWidth
}

// blankSlot is a screen line of the list that shows no item.
const blankSlot = -1

// listSlots places the items on the screen lines of the list, with a blank line
// between rows: each slot is an index into items, or blankSlot. It renders
// nothing, so it is cheap enough for every scroll.
func (m Model) listSlots() (items []listItem, slots []int, selectedSlot int) {
	items = m.lines()
	selected := m.selectedIndex(items)
	for i, item := range items {
		if item.kind == rowLine && i > 0 && m.height >= rowGapsBelow {
			slots = append(slots, blankSlot)
		}
		if i == selected {
			selectedSlot = len(slots)
		}
		slots = append(slots, i)
	}
	return items, slots, selectedSlot
}

// renderSlots draws the given part of the list. Only the lines on the screen are
// drawn: styling the whole list took too much of the CPU limit.
func (m Model) renderSlots(items []listItem, slots []int) []string {
	var biggest uint64
	for _, row := range m.rows {
		biggest = max(biggest, row.Memory)
	}
	if m.tree {
		// A top-level total is at least as big as anything under it.
		biggest = 0
		for _, root := range m.roots {
			biggest = max(biggest, root.memory)
		}
	}
	selected := m.selectedIndex(items)

	out := make([]string, 0, len(slots))
	for _, i := range slots {
		if i == blankSlot {
			out = append(out, "")
			continue
		}
		line := items[i]
		w := lineWriter{selected: i == selected, narrow: isNarrow(m.width), mark: m.markOf(line)}
		level := m.openState(line.row)
		switch line.kind {
		case rowLine:
			w.boldMemory, w.boldCores = m.boldNumbers(line.row.Memory, line.row.Cores)
		case treeLine:
			w.boldMemory, w.boldCores = m.boldNumbers(line.node.memory, line.node.cores)
		}
		w.writeLine(line, level, nameWidth(m.width), biggest, m.cfg.Home)
		out = append(out, w.String())
	}
	return out
}

// lineWriter builds one list line. Every part of the selected line needs the
// background itself, because each styled part ends with a reset.
type lineWriter struct {
	strings.Builder
	selected, narrow      bool
	boldMemory, boldCores bool     // app rows and tree lines only
	mark                  markKind // replaces the note of the line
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
		name := ansi.Truncate(line.row.Name, max(0, width-lipgloss.Width(arrow+count)-w.mark.reserved()), "…")
		w.add(subStyle, arrow)
		w.add(boldStyle, name)
		w.add(dimStyle, count)
		note := line.row.Note
		if level != closedRow {
			note = line.row.OpenNote
		}
		if w.narrow {
			note = ""
		}
		used := lipgloss.Width(arrow + name + count)
		note, noteStyle := w.mark.replace(note)
		note = cutNote(note, width-used)
		w.add(noteStyle, note)
		w.space(width - used - lipgloss.Width(note))
		w.numbers(textStyle, lavenderStyle, line.row.Memory, biggest, line.row.Cores, line.row.CPUKnown)
	case processLine:
		note := line.proc.Note
		if w.narrow {
			note = ""
		}
		w.label(line.last, subStyle, processText(line.row, line.proc, home), note, width)
		w.numbers(subStyle, processBarStyle, line.proc.Memory, biggest, line.proc.Cores, line.proc.CPUKnown)
	case hiddenLine:
		var memory uint64
		for _, p := range line.hidden {
			memory += p.Memory
		}
		more := fmt.Sprintf("%d more · %s", len(line.hidden), formatMemory(memory))
		w.label(line.last, dimStyle, []string{more}, "", width)
		barSpace := 2 + rowBarWidth
		if w.narrow {
			barSpace = 0
		}
		w.space(memoryWidth + barSpace + coresWidth)
	case treeLine:
		node := line.node
		w.treeLabel(line, width)
		w.numbers(textStyle, lavenderStyle, node.memory, biggest, node.cores, node.cpuKnown)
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
// gives way to its note, but beyond its first part only for a still running mark.
func (w *lineWriter) label(last bool, style lipgloss.Style, parts []string, note string, width int) {
	guide := "├ "
	if last {
		guide = "└ "
	}
	indent := min(guideIndent, width)
	guide = ansi.Truncate(guide, width-indent, "")
	room := width - indent - lipgloss.Width(guide)
	note, noteStyle := w.mark.replace(note)
	textRoom := room
	if note != "" {
		textRoom = max(room-lipgloss.Width("  "+note), min(room, lipgloss.Width(parts[0])))
	}
	if reserved := w.mark.reserved(); reserved > 0 {
		textRoom = room - reserved
	}
	text := ansi.Truncate(joinParts(parts), textRoom, "…")
	note = cutNote(note, room-lipgloss.Width(text))
	w.space(indent)
	w.add(guideStyle, guide)
	w.add(style, text)
	w.add(noteStyle, note)
	w.space(room - lipgloss.Width(text+note))
}

// numbers writes the memory, memory bar and cores columns.
func (w *lineWriter) numbers(memoryStyle, barStyle lipgloss.Style, memory, biggest uint64, cores float64, known bool) {
	w.add(memoryStyle.Bold(w.boldMemory), fmt.Sprintf("%*s", memoryWidth, formatMemory(memory)))
	if !w.narrow {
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
	}
	style, text := coresCell(cores, known)
	// fmt pads by runes, which is right for the dot and the ellipsis.
	w.add(style.Bold(w.boldCores), fmt.Sprintf("%*s", coresWidth, text))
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
