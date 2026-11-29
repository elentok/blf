package top

import (
	"cmp"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// treeNode is one process of the tree view, with what it and everything under it
// use.
type treeNode struct {
	proc     Proc
	name     string
	note     string // the grey note
	parent   *treeNode
	children []*treeNode
	memory   uint64
	cores    float64 // of the processes with a known CPU
	cpuKnown bool    // false when none of them has a known CPU
}

// buildTree arranges the processes of the annotated rows by what started what,
// and returns the top-level ones.
func buildTree(rows []Row, home string) []*treeNode {
	byPID := map[int]*treeNode{}
	var nodes []*treeNode
	for _, row := range rows {
		for _, p := range row.Procs {
			node := &treeNode{proc: p, name: processName(p), note: treeNote(row.Folder, p, home)}
			byPID[p.ID.PID] = node
			nodes = append(nodes, node)
		}
	}

	var roots []*treeNode
	for _, node := range nodes {
		parent := startedBy(node, byPID)
		if parent == nil || inLoop(node, byPID) {
			roots = append(roots, node)
			continue
		}
		node.parent = parent
		parent.children = append(parent.children, node)
	}
	for _, root := range roots {
		root.sum()
	}
	return roots
}

// startedBy is the node a node belongs under, or nil. Nothing goes under launchd,
// which would otherwise hold nearly every process, and launchd is under nothing.
func startedBy(node *treeNode, byPID map[int]*treeNode) *treeNode {
	if node.proc.ID.PID == 1 || node.proc.PPID == 1 {
		return nil
	}
	return byPID[node.proc.PPID]
}

// inLoop says whether the parents of a node lead back to it. A node below a loop
// is not in it.
func inLoop(node *treeNode, byPID map[int]*treeNode) bool {
	seen := map[*treeNode]bool{}
	for up := startedBy(node, byPID); up != nil && !seen[up]; up = startedBy(up, byPID) {
		if up == node {
			return true
		}
		seen[up] = true
	}
	return false
}

func (n *treeNode) sum() {
	n.memory, n.cpuKnown = n.proc.Memory, n.proc.CPUKnown
	if n.cpuKnown {
		n.cores = n.proc.Cores
	}
	for _, child := range n.children {
		child.sum()
		n.memory += child.memory
		n.cores += child.cores
		n.cpuKnown = n.cpuKnown || child.cpuKnown
	}
}

// treeNote is the grey note of a tree line. folder tells apps of one name apart.
func treeNote(folder string, p Proc, home string) string {
	if !p.Yours {
		return systemNote
	}
	parts := folderAndArgs(p, home)
	if folder != "" {
		parts = append([]string{folder}, parts...)
	}
	return printable(strings.Join(parts, "  "))
}

// ownNotes are the note with a parent's own numbers, and the shorter one for a
// tight line. A leaf has none.
func (n *treeNode) ownNotes() (full, short string) {
	if len(n.children) == 0 {
		return "", ""
	}
	short = "  own " + formatMemory(n.proc.Memory)
	if !n.proc.CPUKnown || n.proc.Cores < idleCores {
		return short, short
	}
	_, cores := coresCell(n.proc.Cores, true)
	return short + " · " + cores + " cores", short
}

// sortTree orders siblings by their totals in the current order, biggest first,
// then by name and pid.
func (m *Model) sortTree(nodes []*treeNode) {
	slices.SortFunc(nodes, func(a, b *treeNode) int {
		return cmp.Or(
			cmp.Compare(m.rank(b.memory, b.cores), m.rank(a.memory, a.cores)),
			strings.Compare(a.name, b.name),
			cmp.Compare(a.proc.ID.PID, b.proc.ID.PID),
		)
	})
	for _, node := range nodes {
		m.sortTree(node.children)
	}
}

// treeNodes are all processes of the tree by identity.
func (m Model) treeNodes() map[Identity]*treeNode {
	out := map[Identity]*treeNode{}
	var add func(nodes []*treeNode)
	add = func(nodes []*treeNode) {
		for _, node := range nodes {
			out[node.proc.ID] = node
			add(node.children)
		}
	}
	add(m.roots)
	return out
}

// searchedNodes are the processes the tree shows during a search: the matches and
// their parents. It is nil without a search, which shows everything.
func (m Model) searchedNodes() map[*treeNode]bool {
	if m.search.text == "" {
		return nil
	}
	nodes := m.treeNodes()
	shown := map[*treeNode]bool{}
	for _, row := range m.rows {
		for _, p := range m.matches(row) {
			for node := nodes[p.ID]; node != nil && !shown[node]; node = node.parent {
				shown[node] = true
			}
		}
	}
	return shown
}

// treeLines are the lines of the tree view: the top-level processes and what is
// under the open ones.
func (m Model) treeLines() []listItem {
	shown := m.searchedNodes()
	visible := func(nodes []*treeNode) []*treeNode {
		if shown == nil {
			return nodes
		}
		return slices.DeleteFunc(slices.Clone(nodes), func(n *treeNode) bool { return !shown[n] })
	}
	var lines []listItem
	gap := "  "
	if isNarrow(m.width) {
		gap = " "
	}
	// indent is what the guides of the lines below a node start with.
	var add func(node *treeNode, guide, indent string)
	add = func(node *treeNode, guide, indent string) {
		children := visible(node.children)
		open := len(children) > 0 && m.treeIsOpen(node.proc.ID)
		lines = append(lines, listItem{kind: treeLine, node: node, guide: guide, foldable: len(children) > 0, open: open})
		if !open {
			return
		}
		for i, child := range children {
			branch, below := "├"+gap, "│"+gap
			if i == len(children)-1 {
				branch, below = "└"+gap, " "+gap
			}
			add(child, indent+branch, indent+below)
		}
	}
	for _, root := range visible(m.roots) {
		add(root, "", "")
	}
	return lines
}

// treeIsOpen says whether a parent is open. A search starts with all of them open.
func (m Model) treeIsOpen(id Identity) bool {
	if m.search.text != "" {
		return !m.search.treeClosed[id]
	}
	return m.treeOpen[id]
}

// setTreeOpen keeps the open state of a parent, for a search apart from the usual
// one.
func (m *Model) setTreeOpen(id Identity, open bool) {
	switch {
	case m.search.text != "":
		if m.search.treeClosed == nil {
			m.search.treeClosed = map[Identity]bool{}
		}
		m.search.treeClosed[id] = !open
	case open:
		m.treeOpen[id] = true
	default:
		delete(m.treeOpen, id)
	}
}

// openTreeNode opens a parent, and the chain of single children below it, so that
// a deep branch takes one key.
func (m *Model) openTreeNode(node *treeNode) {
	m.setTreeOpen(node.proc.ID, true)
	for len(node.children) == 1 && len(node.children[0].children) == 1 {
		node = node.children[0]
		m.setTreeOpen(node.proc.ID, true)
	}
}

// switchView shows the other view. A selection the person chose moves along. If
// its new line is not on the list, the selection stays where that view had it.
func (m *Model) switchView() {
	followed := m.followed
	m.tree = !m.tree
	m.cursor, m.hidden = m.hidden, m.cursor
	if followed != nil {
		var key itemKey
		if m.tree {
			key = m.showInTree(*followed)
		} else {
			key = m.rowTarget(*followed)
		}
		m.followed = &key
	}
	m.settle()
}

// showInTree turns a followed line of the grouped view into its tree line, and
// opens the parents of that line. An app row stands for its biggest process that
// was started from outside the row.
func (m *Model) showInTree(key itemKey) itemKey {
	id := key.proc
	nodes := m.treeNodes()
	if key.kind == rowLine || key.kind == hiddenLine {
		i := slices.IndexFunc(m.rows, func(r Row) bool { return r.Key == key.row })
		if i < 0 {
			return key
		}
		inRow := map[*treeNode]bool{}
		for _, p := range m.rows[i].Procs {
			inRow[nodes[p.ID]] = true
		}
		// The processes of a row are already in the sort order.
		for _, p := range m.rows[i].Procs {
			if !inRow[nodes[p.ID].parent] {
				id = p.ID
				break
			}
		}
	}
	node := nodes[id]
	if node == nil {
		return key
	}
	if shown := m.searchedNodes(); shown == nil || shown[node] {
		for up := node.parent; up != nil; up = up.parent {
			// Both, so that the parent stays open when a search is cleared.
			m.treeOpen[up.proc.ID] = true
			delete(m.search.treeClosed, up.proc.ID)
		}
	}
	return itemKey{kind: treeLine, proc: id}
}

// rowTarget turns a followed tree line into its app row, or into its process line
// if that row is open.
func (m Model) rowTarget(key itemKey) itemKey {
	for _, row := range m.rows {
		if !slices.ContainsFunc(row.Procs, func(p Proc) bool { return p.ID == key.proc }) {
			continue
		}
		if m.openState(row) == closedRow {
			return itemKey{kind: rowLine, row: row.Key}
		}
		return itemKey{kind: processLine, proc: key.proc}
	}
	return key
}

// openTreeKey handles the open and close keys on a line of the tree.
func (m *Model) openTreeKey(key string, lines []listItem, index int) {
	line := lines[index]
	node := line.node
	switch key {
	case "right", "l":
		if !line.open && line.foldable {
			m.openTreeNode(node)
		}
	case "enter":
		if line.open {
			m.setTreeOpen(node.proc.ID, false)
		} else if line.foldable {
			m.openTreeNode(node)
		}
	case "left", "h":
		if line.open {
			m.setTreeOpen(node.proc.ID, false)
		} else if node.parent != nil {
			index = slices.IndexFunc(lines, func(l listItem) bool { return l.node == node.parent })
			line = lines[index]
		}
	}
	m.selected = index
	m.startFollowing(line)
	m.settle()
}

// treeLabel fills the name column of a tree line: guide, arrow, name, grey note
// and own note. The grey note gives way first, then the cores of the own note,
// then the name, or on a narrow screen the whole own note before the name. A
// quit mark takes the place of the grey note, and the own note gives way to it.
func (w *lineWriter) treeLabel(line listItem, width int) {
	node := line.node
	arrow, style := "  ", textStyle
	if len(node.children) > 0 {
		style = boldStyle
	}
	switch {
	case line.open:
		arrow = "▾ "
	case line.foldable:
		arrow = "▸ "
	}
	guide := ansi.Truncate(line.guide, width, "")
	arrow = ansi.Truncate(arrow, width-ansi.StringWidth(guide), "")
	room := width - ansi.StringWidth(guide+arrow)

	note, noteStyle := w.mark.replace(node.note)
	// A mark is the last note to be cut, so it needs its room beside the name.
	kept := node.name
	if w.mark != noMark {
		kept += "  " + note
	}
	own, short := node.ownNotes()
	if w.narrow && !w.selected {
		own, short = "", ""
	}
	if ansi.StringWidth(kept+own) > room {
		own = short
	}
	tight := (w.narrow || w.mark != noMark) && ansi.StringWidth(kept+own) > room
	// An own note that leaves no letter of the name is of no use.
	if own != "" && (tight || room-ansi.StringWidth(own) < 2) {
		own = ""
		// The grey note goes before the own note, so it does not take its room.
		if w.mark == noMark {
			note = ""
		}
	}
	name := ansi.Truncate(node.name, room-ansi.StringWidth(own)-w.mark.reserved(), "…")
	note = cutNote(note, room-ansi.StringWidth(name+own))

	w.add(guideStyle, guide)
	w.add(subStyle, arrow)
	w.add(style, name)
	w.add(noteStyle, note)
	w.add(subStyle, own)
	w.space(room - ansi.StringWidth(name+note+own))
}
