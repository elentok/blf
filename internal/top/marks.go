package top

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// stillRunningAfter is how long a signalled process may take to end before a
// read calls it still running.
const stillRunningAfter = 5 * time.Second

// markKind is ordered: where marks meet, the higher one shows.
type markKind int

const (
	noMark markKind = iota
	quittingMark
	stillRunningMark
)

// quitMark is the state of one signalled process.
type quitMark struct {
	item   itemKey // the line that was quit
	kind   markKind
	sent   time.Time
	action *quitAction
	before *quitMark // comes back if this send fails
}

// quitAction counts the results of one confirmed box, for its one note.
type quitAction struct {
	name       string // as in the box
	refusedApp string // the row name of an app that refused
	targets    int

	failed, refused, gone int
}

func (a quitAction) note() string {
	var parts []string
	switch {
	case a.failed == 1 && a.refused == 1:
		parts = append(parts, a.refusedApp+" did not quit. Check its window.")
	case a.failed > 0:
		parts = append(parts, processCount(a.failed)+" did not quit")
	}
	switch {
	case a.gone == 1 && a.targets == 1:
		parts = append(parts, a.name+" was already gone")
	case a.gone == 1:
		parts = append(parts, "1 process was already gone")
	case a.gone > 1:
		parts = append(parts, processCount(a.gone)+" were already gone")
	}
	return strings.Join(parts, " · ")
}

func processCount(n int) string {
	if n == 1 {
		return "1 process"
	}
	return fmt.Sprintf("%d processes", n)
}

// mark records that a process is being sent something.
func (m *Model) mark(id Identity, item itemKey, action *quitAction) {
	next := quitMark{item: item, kind: quittingMark, sent: m.cfg.Clock.Now(), action: action}
	if before, ok := m.marks[id]; ok {
		next.before = &before
		// A quit of one line does not undo that the whole row was quit.
		if before.item.kind == rowLine {
			next.item = before.item
		}
	}
	m.marks[id] = next
}

// sent applies the result of one send. A result of an older action leaves the
// mark of a newer one alone.
func (m *Model) sent(msg sentMsg) {
	id, action := msg.target.ID, msg.action
	mark, current := m.marks[id]
	current = current && mark.action == action
	stillRunning := func() {
		if current {
			mark.kind = stillRunningMark
			m.marks[id] = mark
		}
	}

	switch {
	case errors.Is(msg.err, ErrProcessGone):
		action.gone++
		if current {
			delete(m.marks, id)
		}
	case msg.err == nil && msg.reply == QuitAccepted:
		return
	case msg.err == nil && msg.reply == QuitNoAnswer:
		stillRunning()
		return
	case msg.err == nil && msg.reply == QuitRefused:
		action.failed++
		action.refused++
		action.refusedApp = msg.app
		stillRunning()
	default:
		action.failed++
		switch {
		case !current:
		case mark.before != nil:
			m.marks[id] = *mark.before
		default:
			delete(m.marks, id)
		}
	}
	m.note = action.note()
}

// updateMarks drops the marks of processes that a read no longer lists, and turns
// the old ones to still running.
func (m *Model) updateMarks(now time.Time, procs []Process) {
	listed := make(map[Identity]bool, len(procs))
	for _, p := range procs {
		listed[p.ID] = true
	}
	for id, mark := range m.marks {
		if !listed[id] {
			delete(m.marks, id)
		} else if now.Sub(mark.sent) >= stillRunningAfter {
			mark.kind = stillRunningMark
			m.marks[id] = mark
		}
	}
}

// markOf is the mark that a list line shows. A row shows one only if the row was
// quit, or if its one process is the line that was.
func (m Model) markOf(line listItem) markKind {
	switch {
	case line.kind == processLine:
		return m.marks[line.proc.ID].kind
	case line.kind != rowLine:
		return noMark
	case len(line.row.Procs) == 1:
		return m.marks[line.row.Procs[0].ID].kind
	}
	kind := noMark
	for _, mark := range m.marks {
		if mark.item == line.key() {
			kind = max(kind, mark.kind)
		}
	}
	return kind
}

// replace is the note of a line and its style: the mark, if the line has one.
func (k markKind) replace(note string) (string, lipgloss.Style) {
	switch k {
	case quittingMark:
		return "quitting…", dimStyle
	case stillRunningMark:
		return "still running", yellowStyle
	}
	return note, dimStyle
}
