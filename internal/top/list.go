package top

import "slices"

// shownProcesses is how many processes an open row shows before "N more".
const shownProcesses = 5

type openLevel int

const (
	closedRow openLevel = iota
	openTop             // the biggest processes and "N more"
	openAll
)

type lineKind int

const (
	rowLine lineKind = iota
	processLine
	hiddenLine // the "N more" line
	treeLine
)

// listItem is one line of the list that can be selected.
type listItem struct {
	kind   lineKind
	row    Row
	proc   Proc   // processLine only
	hidden []Proc // hiddenLine only
	last   bool   // the last line below an open row
	node   *treeNode
	guide  string // treeLine only, like node and the two below
	// foldable is set when lines can show under this one.
	foldable, open bool
}

// itemKey is what a followed line is found by after the list changed. A process
// is the same one in whatever row it is.
type itemKey struct {
	kind lineKind
	row  RowKey   // empty for a process line
	proc Identity // processLine and treeLine only
}

func (l listItem) key() itemKey {
	switch l.kind {
	case processLine:
		return itemKey{kind: processLine, proc: l.proc.ID}
	case treeLine:
		return itemKey{kind: treeLine, proc: l.node.proc.ID}
	}
	return itemKey{kind: l.kind, row: l.row.Key}
}

// openState is closed for a row with one process, whatever was kept for it.
func (m Model) openState(row Row) openLevel {
	switch {
	case len(row.Procs) < 2:
		return closedRow
	case m.search.text == "":
		return m.open[row.Key]
	case m.search.closed[row.Key]:
		return closedRow
	}
	return openAll
}

// setOpen keeps the open state of a row, for a search apart from the usual one.
func (m *Model) setOpen(key RowKey, level openLevel) {
	switch {
	case m.search.text != "":
		if m.search.closed == nil {
			m.search.closed = map[RowKey]bool{}
		}
		m.search.closed[key] = level == closedRow
	case level == closedRow:
		delete(m.open, key)
	default:
		m.open[key] = level
	}
}

func (m Model) lines() []listItem {
	if m.tree {
		return m.treeLines()
	}
	var lines []listItem
	for _, row := range m.rows {
		shown, hidden := row.Procs, []Proc(nil)
		if m.search.text != "" {
			if shown = m.matches(row); len(shown) == 0 {
				continue
			}
		}
		lines = append(lines, listItem{kind: rowLine, row: row})
		level := m.openState(row)
		if level == closedRow {
			continue
		}
		if level == openTop && len(shown) > shownProcesses {
			shown, hidden = m.keepFollowed(shown[:shownProcesses], shown[shownProcesses:])
		}
		for _, p := range shown {
			lines = append(lines, listItem{kind: processLine, row: row, proc: p})
		}
		if len(hidden) > 0 {
			lines = append(lines, listItem{kind: hiddenLine, row: row, hidden: hidden})
		}
		lines[len(lines)-1].last = true
	}
	return lines
}

// keepFollowed moves a followed process out of the hidden part, so that it stays
// visible as an extra line above "N more".
func (m Model) keepFollowed(shown, hidden []Proc) ([]Proc, []Proc) {
	if m.followed == nil || m.followed.kind != processLine {
		return shown, hidden
	}
	i := slices.IndexFunc(hidden, func(p Proc) bool { return p.ID == m.followed.proc })
	if i < 0 {
		return shown, hidden
	}
	// Both are parts of the row's own slice, which must stay as it is.
	return append(slices.Clip(shown), hidden[i]), slices.Delete(slices.Clone(hidden), i, i+1)
}

// selectedIndex keeps the selection on the list when a read made it shorter.
func (m Model) selectedIndex(lines []listItem) int {
	return max(0, min(m.selected, len(lines)-1))
}

// startFollowing makes the selection stick to a line through reads and
// re-sorts. Every key that acts on the selection calls it.
func (m *Model) startFollowing(line listItem) {
	key := line.key()
	m.followed = &key
}

// settle puts the selection and the scroll back in order after the list changed.
// A followed line that is gone leaves the selection at its position, following
// the line that is there now.
func (m *Model) settle() {
	lines := m.lines()
	if len(lines) == 0 {
		return
	}
	if m.followed != nil {
		i := slices.IndexFunc(lines, func(l listItem) bool { return l.key() == *m.followed })
		if i < 0 {
			i = m.selectedIndex(lines)
			m.startFollowing(lines[i])
		}
		m.selected = i
	}
	m.scroll()
}

// moveKey handles the movement keys. Blank lines are not list items, so they are
// skipped.
func (m *Model) moveKey(key string) {
	lines := m.lines()
	if len(lines) == 0 {
		return
	}
	index := m.selectedIndex(lines)
	switch key {
	case "up", "k":
		index--
	case "down", "j":
		index++
	case "g":
		index = 0
	case "G":
		index = len(lines) - 1
	}
	m.selected = index
	m.selected = m.selectedIndex(lines) // stop at both ends
	m.startFollowing(lines[m.selected])
	// Leaving an extra line removes it, so the position is found again.
	m.settle()
}

// openKey handles the open and close keys on the selected line.
func (m *Model) openKey(key string) {
	lines := m.lines()
	if len(lines) == 0 {
		return
	}
	index := m.selectedIndex(lines)
	if m.tree {
		m.openTreeKey(key, lines, index)
		return
	}
	line := lines[index]
	level := m.openState(line.row)
	opens := key == "right" || key == "l" || key == "enter"
	closes := key == "left" || key == "h" || key == "enter"

	switch {
	case line.kind == hiddenLine && opens:
		m.setOpen(line.row.Key, openAll)
	case line.kind == rowLine && level == closedRow && opens:
		m.setOpen(line.row.Key, openTop)
	case line.kind == rowLine && closes:
		m.setOpen(line.row.Key, closedRow)
	case line.kind != rowLine && closes && key != "enter":
		m.setOpen(line.row.Key, closedRow)
		// The row line comes first and keeps its position.
		index = slices.IndexFunc(lines, func(l listItem) bool { return l.row.Key == line.row.Key })
		line = lines[index]
	}
	m.selected = index
	m.startFollowing(line)
	m.settle()
}
