package top

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	confirmWidth  = 60 // the widest inside of a confirm box
	confirmMargin = 4  // columns a narrower screen keeps outside of that inside
	confirmIndent = 3  // before the content, and kept free after it
)

// confirmBox is the open confirm box. All of it is taken when it opens, so what
// it stops is what it listed.
type confirmBox struct {
	force   bool
	item    itemKey // the line that is quit
	row     RowKey
	rowName string
	all     bool   // the targets are a row of several processes
	name    string // the row name or the process line text
	folder  string // only where two app rows share a name
	targets []Proc
	busiest string // line text of the busiest target
}

// sentMsg is the result of one send. A target that was gone before the send has
// ErrProcessGone.
type sentMsg struct {
	target Proc
	reply  int // of a quit request
	err    error
	action *quitAction
}

// openConfirm handles x and X on the selected line of the grouped view.
func (m *Model) openConfirm(force bool) {
	lines := m.lines()
	if len(lines) == 0 {
		return
	}
	m.selected = m.selectedIndex(lines)
	line := lines[m.selected]
	m.startFollowing(line)
	if m.tree || line.kind == hiddenLine {
		return
	}
	if line.row.Key.System {
		name := line.row.Name
		if line.kind == processLine {
			// The line text is a whole command line, too long for a note.
			name = processName(line.proc)
		}
		m.note = printable(name) + " is a system process and cannot be quit"
		return
	}
	box := &confirmBox{
		force: force, item: line.key(), row: line.row.Key,
		rowName: printable(line.row.Name), folder: line.row.Folder,
	}
	if line.kind == processLine {
		box.name = processText(line.row, line.proc, m.cfg.Home)
		box.targets = []Proc{line.proc}
	} else {
		box.name = box.rowName
		box.targets = slices.Clone(line.row.Procs)
		box.all = len(box.targets) > 1
	}
	if !force {
		switch m.markOf(line) {
		case quittingMark:
			m.note = box.name + " is already quitting"
			return
		case stillRunningMark:
			box.force = true
		}
	}
	box.busiest = processText(line.row, busiest(box.targets), m.cfg.Home)
	m.confirm = box
}

// confirmKey handles a key while a confirm box is open.
func (m *Model) confirmKey(key string) tea.Cmd {
	switch key {
	case "f":
		m.confirm.force = true
	case "n", "esc":
		m.confirm = nil
		return m.readNow()
	case "y":
		sends := m.sends(*m.confirm)
		m.confirm = nil
		// The end of the freeze must not read a second time.
		m.frozen = false
		m.freezeID++
		return tea.Batch(append(sends, m.readNow())...)
	}
	return nil
}

// sends marks each process that gets something and returns one command for each.
func (m *Model) sends(box confirmBox) []tea.Cmd {
	targets := box.targets
	// An app that is asked to quit ends its helpers itself.
	apps := slices.DeleteFunc(slices.Clone(targets), func(p Proc) bool { return !isAppItself(box.row, p) })
	if !box.force && len(apps) > 0 {
		targets = apps
	}
	action := &quitAction{name: box.name, rowName: box.rowName, targets: len(targets)}
	reader, sender := m.cfg.Reader, m.cfg.Sender
	cmds := make([]tea.Cmd, len(targets))
	for i, target := range targets {
		m.mark(target.ID, box.item, action)
		signal := func(sig syscall.Signal) (int, error) { return QuitAccepted, sender.Signal(target.ID.PID, sig) }
		var send func() (int, error)
		switch {
		case box.force:
			send = func() (int, error) { return signal(syscall.SIGKILL) }
		case len(apps) > 0:
			send = func() (int, error) {
				reply, err := sender.Quit(target.ID.PID)
				if err != nil || reply != QuitNotAnApp {
					return reply, err
				}
				// The request took time, so the pid is checked again.
				if !reader.Alive(target.ID) {
					return QuitAccepted, nil
				}
				reply, err = signal(syscall.SIGTERM)
				if errors.Is(err, ErrProcessGone) {
					err = nil
				}
				return reply, err
			}
		default:
			send = func() (int, error) { return signal(syscall.SIGTERM) }
		}
		cmds[i] = func() tea.Msg {
			// The pid may belong to another process by now.
			if !reader.Alive(target.ID) {
				return sentMsg{target: target, err: ErrProcessGone, action: action}
			}
			reply, err := send()
			return sentMsg{target: target, reply: reply, err: err, action: action}
		}
	}
	return cmds
}

// isAppItself says whether p is the app of the row, not one of its helpers: its
// executable is the bundle's own, and for a Safari web app the bundle is the one
// it was started for.
func isAppItself(row RowKey, p Proc) bool {
	return row.Bundle != "" &&
		filepath.Dir(p.Path) == outermostApp(p.Path)+"/Contents/MacOS" &&
		appKey(p).Bundle == row.Bundle
}

func busiest(procs []Proc) Proc {
	top := procs[0]
	for _, p := range procs[1:] {
		if p.Cores > top.Cores {
			top = p
		}
	}
	return top
}

// lines draws the box for a screen of the given width.
func (b confirmBox) lines(screenWidth int) []string {
	inner := max(2*confirmIndent+1, min(confirmWidth, screenWidth-confirmMargin))
	room := inner - 2*confirmIndent

	verb := "Quit "
	if b.force {
		verb = "Force quit "
	}
	if b.all {
		verb += "all of "
	}
	name := ansi.Truncate(b.name, max(0, room-len(verb)-len("?")), "…")
	content := []string{"", textStyle.Render(verb) + peachStyle.Bold(true).Render(name) + textStyle.Render("?")}
	if b.folder != "" {
		content = append(content, dimStyle.Render(b.folder))
	}

	var memory uint64
	busy := 0
	for _, p := range b.targets {
		memory += p.Memory
		if p.Cores >= yellowCores {
			busy++
		}
	}
	content = append(content, "", subStyle.Render(processCount(len(b.targets))+" · frees about "+formatMemory(memory)))
	if busy > 0 {
		verb := "is"
		if busy > 1 {
			verb = "are"
		}
		start := fmt.Sprintf("%d %s busy right now: ", busy, verb)
		end := fmt.Sprintf(" (%.1f cores)", busiest(b.targets).Cores)
		text := ansi.Truncate(b.busiest, max(0, room-len(start)-len(end)), "…")
		content = append(content, yellowStyle.Render(start+text+end))
	}
	if b.force {
		content = append(content, redStyle.Render("Unsaved work will be lost"))
	}
	content = append(content, "", b.keys(), "")

	for i, line := range content {
		content[i] = ansi.Truncate(line, room, "…")
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(colorRed)).
		PaddingLeft(confirmIndent).
		Width(inner + 2). // the border is part of the width
		Render(strings.Join(content, "\n"))
	return strings.Split(box, "\n")
}

// keys is the line of the box keys, with the confirm key as a button.
func (b confirmBox) keys() string {
	label := "quit"
	if b.force {
		label = "force quit"
	}
	if b.all {
		label += " all"
	}
	key := lavenderStyle.Bold(true)
	line := buttonStyle.Render(" y  "+label+" ") + "   "
	if !b.force {
		line += key.Render("f") + subStyle.Render(" force quit") + "   "
	}
	return line + key.Render("esc") + subStyle.Render(" cancel")
}
