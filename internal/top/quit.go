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

	choiceLabelWidth  = 25 // what a choice covers, with the gap before it
	choiceMemoryWidth = 8
)

// confirmBox is the open confirm box. All of it is taken when it opens, so what
// it stops is what it listed.
type confirmBox struct {
	force   bool
	item    itemKey // the line that is quit
	all     bool    // the targets are a row of several processes
	name    string  // the row name or the process line text
	short   string  // the row name or the process name, for the bottom note
	folder  string  // only where two app rows share a name
	targets []Proc
	// branch is set for a tree line with processes of yours under it: the targets
	// of a, which are the targets of y and those. targets is empty where the line
	// is blf top itself.
	branch []Proc
	// closesSelf is set when a target is an ancestor of blf top.
	closesSelf bool
	// wholeBranch is set when a was chosen.
	wholeBranch bool
	apps        map[Identity]string // the targets that are an app itself, by row name
	busiest     string              // line text of the busiest target
}

// sendOutcome is what became of one send.
type sendOutcome int

const (
	sendAccepted sendOutcome = iota
	sendNoAnswer             // the app did not reply to the quit request in time
	sendRefused              // the app replied that it will not quit
	sendGone                 // the process had ended before it got anything
	sendFailed
)

// sentMsg is the result of one send.
type sentMsg struct {
	target  Proc
	outcome sendOutcome
	app     string // the row name of a target that is an app itself
	action  *quitAction
}

// openConfirm handles x and X on the selected line.
func (m *Model) openConfirm(force bool) {
	lines := m.lines()
	if len(lines) == 0 {
		return
	}
	m.selected = m.selectedIndex(lines)
	line := lines[m.selected]
	m.startFollowing(line)
	if line.kind == hiddenLine {
		return
	}
	rows := m.rowsByProcess()
	if line.kind == treeLine {
		line.proc = line.node.proc
		line.row = rows[line.proc.ID]
	}
	// The text of a process line is a whole command line, too long for a note.
	short := line.row.Name
	if line.kind != rowLine {
		short = processName(line.proc)
	}
	short = printable(short)
	if line.row.Key.System {
		m.note = short + " is a system process and cannot be quit"
		return
	}
	box := &confirmBox{force: force, item: line.key(), short: short, folder: line.row.Folder}
	if line.kind == rowLine {
		box.name = short
		box.targets = m.withoutSelf(line.row.Procs)
		box.all = len(box.targets) > 1
	} else {
		box.name = joinParts(processText(line.row, line.proc, m.cfg.Home))
		box.targets = m.withoutSelf([]Proc{line.proc})
	}
	// What the busy line and the warning are about: with a choice, everything a
	// would stop.
	widest := box.targets
	if line.kind == treeLine {
		if branch := m.withoutSelf(yoursIn(line.node)); len(branch) > len(box.targets) {
			box.name = joinParts(processParts(line.proc, m.cfg.Home))
			box.branch, widest = branch, branch
		}
	}
	if len(widest) == 0 {
		m.note = "Press q to close blf top"
		return
	}
	box.closesSelf = m.anyAncestor(widest)
	box.apps = map[Identity]string{}
	for _, p := range widest {
		if row := rows[p.ID]; isAppItself(row.Key, p) {
			box.apps[p.ID] = printable(row.Name)
		}
	}
	if !force {
		switch m.markOf(line) {
		case quittingMark:
			m.note = box.short + " is already quitting"
			return
		case stillRunningMark:
			box.force = true
		}
	}
	top := busiest(widest)
	box.busiest = joinParts(processText(rows[top.ID], top, m.cfg.Home))
	m.confirm = box
}

// rowsByProcess is the app row of each listed process.
func (m Model) rowsByProcess() map[Identity]Row {
	out := map[Identity]Row{}
	for _, row := range m.rows {
		for _, p := range row.Procs {
			out[p.ID] = row
		}
	}
	return out
}

// withoutSelf are the processes that can be a target: all but blf top's own.
func (m Model) withoutSelf(procs []Proc) []Proc {
	return slices.DeleteFunc(slices.Clone(procs), func(p Proc) bool { return p.ID.PID == m.cfg.SelfPID })
}

// anyAncestor says whether one of the processes is an ancestor of blf top, such
// as its shell or terminal app.
func (m Model) anyAncestor(procs []Proc) bool {
	byPID := map[int]Proc{}
	for _, p := range m.procs {
		byPID[p.ID.PID] = p
	}
	seen := map[int]bool{}
	p, listed := byPID[m.cfg.SelfPID]
	for listed && !seen[p.ID.PID] {
		seen[p.ID.PID] = true
		p, listed = byPID[p.PPID]
		if listed && slices.ContainsFunc(procs, func(target Proc) bool { return target.ID == p.ID }) {
			return true
		}
	}
	return false
}

// yoursIn are your processes of a node and of everything under it, whether the
// tree shows them or not.
func yoursIn(node *treeNode) []Proc {
	var out []Proc
	if node.proc.Yours {
		out = append(out, node.proc)
	}
	for _, child := range node.children {
		out = append(out, yoursIn(child)...)
	}
	return out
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
		// A parent that is blf top itself offers only a.
		if len(m.confirm.targets) > 0 {
			return m.confirmed(*m.confirm)
		}
	case "a":
		if box := *m.confirm; box.branch != nil {
			box.targets, box.wholeBranch = box.branch, true
			return m.confirmed(box)
		}
	}
	return nil
}

// confirmed closes the box, sends to its targets and reads the result.
func (m *Model) confirmed(box confirmBox) tea.Cmd {
	sends := m.sends(box)
	m.confirm = nil
	// The end of the freeze must not read a second time.
	m.frozen = false
	m.freezeID++
	return tea.Batch(append(sends, m.readNow())...)
}

// sends marks each process that gets something and returns one command for each.
func (m *Model) sends(box confirmBox) []tea.Cmd {
	targets := box.targets
	// An app that is asked to quit ends its helpers itself. In the tree, what is
	// under a process is not known to be its helper.
	if !box.force && box.item.kind != treeLine && len(box.apps) > 0 {
		targets = slices.DeleteFunc(slices.Clone(targets), func(p Proc) bool { return box.apps[p.ID] == "" })
	}
	action := &quitAction{name: box.short, targets: len(targets)}
	reader, sender := m.cfg.Reader, m.cfg.Sender
	cmds := make([]tea.Cmd, len(targets))
	var branches []Identity
	if box.wholeBranch {
		branches = []Identity{box.item.proc}
	}
	for i, target := range targets {
		m.mark(target.ID, box.item, branches, action)
		app, force := box.apps[target.ID], box.force
		cmds[i] = func() tea.Msg {
			outcome := send(reader, sender, target.ID, force, app != "")
			return sentMsg{target: target, outcome: outcome, app: app, action: action}
		}
	}
	return cmds
}

// send gives one process what it should get: SIGKILL when forced, a quit request
// when it is an app itself, and SIGTERM otherwise.
func send(reader Reader, sender Sender, id Identity, force, isApp bool) sendOutcome {
	// The pid may belong to another process by now.
	if !reader.Alive(id) {
		return sendGone
	}
	switch {
	case force:
		return signalOutcome(sender.Signal(id.PID, syscall.SIGKILL))
	case !isApp:
		return signalOutcome(sender.Signal(id.PID, syscall.SIGTERM))
	}
	reply, err := sender.Quit(id.PID)
	switch {
	case err != nil:
		return signalOutcome(err)
	case reply == QuitAccepted:
		return sendAccepted
	case reply == QuitNoAnswer:
		return sendNoAnswer
	case reply == QuitRefused:
		return sendRefused
	case reply != QuitNotAnApp:
		return sendFailed
	}
	// The request took time, so the pid is checked again.
	if !reader.Alive(id) {
		return sendAccepted
	}
	// The process was there for the request, so its end since then is a success.
	if outcome := signalOutcome(sender.Signal(id.PID, syscall.SIGTERM)); outcome != sendGone {
		return outcome
	}
	return sendAccepted
}

// signalOutcome is the outcome of a send that has no reply, or of one that failed.
func signalOutcome(err error) sendOutcome {
	switch {
	case err == nil:
		return sendAccepted
	case errors.Is(err, ErrProcessGone):
		return sendGone
	}
	return sendFailed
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

// lines draws the box for a screen of the given size.
func (b confirmBox) lines(screenWidth, screenHeight int) []string {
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

	widest := b.targets
	content = append(content, "")
	between := 0 // the blank line between the two choices, when there is one
	if b.branch != nil {
		widest = b.branch
		under := fmt.Sprintf("%d under it", len(b.branch))
		if len(b.targets) > 0 {
			content = append(content, choice("y", "only this process", totalMemory(b.targets), room))
			between = len(content)
			content = append(content, "")
			under = fmt.Sprintf("it and %d under it", len(b.branch)-len(b.targets))
		}
		content = append(content, choice("a", under, totalMemory(b.branch), room))
	} else {
		content = append(content, subStyle.Render(processCount(len(widest))+" · frees about "+formatMemory(totalMemory(widest))))
	}
	busy := 0
	for _, p := range widest {
		if p.Cores >= yellowCores {
			busy++
		}
	}
	if busy > 0 {
		verb := "is"
		if busy > 1 {
			verb = "are"
		}
		start := fmt.Sprintf("%d %s busy right now: ", busy, verb)
		end := fmt.Sprintf(" (%.1f cores)", busiest(widest).Cores)
		text := ansi.Truncate(b.busiest, max(0, room-len(start)-len(end)), "…")
		content = append(content, yellowStyle.Render(start+text+end))
	}
	if b.closesSelf {
		content = append(content, yellowStyle.Render("This also closes blf top"))
	}
	if b.force {
		content = append(content, redStyle.Render("Unsaved work will be lost"))
	}
	content = append(content, "", b.keys(room), "")
	// On a screen that is too short, the padding goes first, and then the blank
	// line between the choices. That is enough: the rest of the tallest box fits
	// the lowest screen that shows the list.
	if len(content)+2 > screenHeight { // two border lines
		content = content[1 : len(content)-1]
		between--
		if between > 0 && len(content)+2 > screenHeight {
			content = slices.Delete(content, between, between+1)
		}
	}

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

func totalMemory(procs []Proc) uint64 {
	var memory uint64
	for _, p := range procs {
		memory += p.Memory
	}
	return memory
}

// choice is the key button of one set of targets, what it covers and its memory.
// The memory ends in the same column for both choices, or at the edge of a box
// that is too narrow for that.
func choice(key, text string, memory uint64, room int) string {
	button := buttonStyle.Render(" " + key + " ")
	label := "  " + text
	size := formatMemory(memory)
	end := min(room, lipgloss.Width(button)+choiceLabelWidth+choiceMemoryWidth)
	gap := max(1, end-lipgloss.Width(button)-lipgloss.Width(label)-len(size))
	// The part of the gap that belongs to the memory column.
	lead := max(0, min(gap, choiceMemoryWidth-len(size)))
	return button + textStyle.Render(label+strings.Repeat(" ", gap-lead)) +
		subStyle.Render(strings.Repeat(" ", lead)+size)
}

// keys is the line of the box keys. Without a choice, the confirm key is a button
// on it. The gaps shrink when the line is wider than the room, so the cancel key
// is not cut.
func (b confirmBox) keys(room int) string {
	label := "quit"
	if b.force {
		label = "force quit"
	}
	if b.all {
		label += " all"
	}
	key := lavenderStyle.Bold(true)
	var keys []string
	if b.branch == nil {
		keys = append(keys, buttonStyle.Render(" y  "+label+" "))
	}
	if !b.force {
		keys = append(keys, key.Render("f")+subStyle.Render(" force quit"))
	}
	keys = append(keys, key.Render("esc")+subStyle.Render(" cancel"))
	line := strings.Join(keys, "   ")
	if lipgloss.Width(line) > room {
		line = strings.Join(keys, "  ")
	}
	return line
}
