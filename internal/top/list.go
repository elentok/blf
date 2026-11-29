package top

import (
	"cmp"
	"slices"
	"strings"
)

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
)

// listItem is one line of the list that can be selected.
type listItem struct {
	kind   lineKind
	row    Row
	proc   Proc   // processLine only
	hidden []Proc // hiddenLine only
	last   bool   // the last line below an open row
}

// byMemory orders the rows and the processes of each row by memory, biggest
// first, then by name and pid.
func byMemory(rows []Row) []Row {
	// The rows come ordered by name and their processes by pid, so the first
	// process still has the lowest pid until the processes are sorted.
	slices.SortStableFunc(rows, func(a, b Row) int {
		return cmp.Or(
			cmp.Compare(b.Memory, a.Memory),
			strings.Compare(a.Name, b.Name),
			cmp.Compare(a.Procs[0].ID.PID, b.Procs[0].ID.PID),
		)
	})
	for _, row := range rows {
		slices.SortFunc(row.Procs, func(a, b Proc) int {
			return cmp.Or(
				cmp.Compare(b.Memory, a.Memory),
				strings.Compare(processName(a), processName(b)),
				cmp.Compare(a.ID.PID, b.ID.PID),
			)
		})
	}
	return rows
}

// openState is closed for a row with one process, whatever was kept for it.
func (m Model) openState(row Row) openLevel {
	if len(row.Procs) < 2 {
		return closedRow
	}
	return m.open[row.Key]
}

func (m Model) lines() []listItem {
	var lines []listItem
	for _, row := range m.rows {
		lines = append(lines, listItem{kind: rowLine, row: row})
		level := m.openState(row)
		if level == closedRow {
			continue
		}
		shown := row.Procs
		if level == openTop {
			shown = shown[:min(len(shown), shownProcesses)]
		}
		for _, p := range shown {
			lines = append(lines, listItem{kind: processLine, row: row, proc: p})
		}
		if hidden := row.Procs[len(shown):]; len(hidden) > 0 {
			lines = append(lines, listItem{kind: hiddenLine, row: row, hidden: hidden})
		}
		lines[len(lines)-1].last = true
	}
	return lines
}

// selectedIndex keeps the selection on the list when a read made it shorter.
func (m Model) selectedIndex(lines []listItem) int {
	return max(0, min(m.selected, len(lines)-1))
}

// openKey handles the open and close keys on the selected line.
func (m *Model) openKey(key string) {
	lines := m.lines()
	if len(lines) == 0 {
		return
	}
	index := m.selectedIndex(lines)
	line := lines[index]
	level := m.openState(line.row)
	opens := key == "right" || key == "l" || key == "enter"
	closes := key == "left" || key == "h" || key == "enter"

	switch {
	case line.kind == hiddenLine && opens:
		m.open[line.row.Key] = openAll
	case line.kind == rowLine && level == closedRow && opens:
		m.open[line.row.Key] = openTop
	case line.kind == rowLine && closes:
		delete(m.open, line.row.Key)
	case line.kind != rowLine && closes && key != "enter":
		delete(m.open, line.row.Key)
		m.selected = slices.IndexFunc(lines, func(l listItem) bool { return l.row.Key == line.row.Key })
	}
}
