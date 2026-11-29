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

// treeLines are the lines of the tree view: the top-level processes and what is
// under the open ones.
func (m Model) treeLines() []listItem {
	var lines []listItem
	// indent is what the guides of the lines below a node start with.
	var add func(node *treeNode, guide, indent string)
	add = func(node *treeNode, guide, indent string) {
		lines = append(lines, listItem{kind: treeLine, node: node, guide: guide})
		if !m.treeOpen[node.proc.ID] {
			return
		}
		for i, child := range node.children {
			branch, below := "├  ", "│  "
			if i == len(node.children)-1 {
				branch, below = "└  ", "   "
			}
			add(child, indent+branch, indent+below)
		}
	}
	for _, root := range m.roots {
		add(root, "", "")
	}
	return lines
}

// openTreeNode opens a parent, and the chain of single children below it, so that
// a deep branch takes one key.
func (m *Model) openTreeNode(node *treeNode) {
	m.treeOpen[node.proc.ID] = true
	for len(node.children) == 1 && len(node.children[0].children) == 1 {
		node = node.children[0]
		m.treeOpen[node.proc.ID] = true
	}
}

// openTreeKey handles the open and close keys on a line of the tree.
func (m *Model) openTreeKey(key string, lines []listItem, index int) {
	line := lines[index]
	node := line.node
	open := len(node.children) > 0 && m.treeOpen[node.proc.ID]
	switch key {
	case "right", "l":
		if !open && len(node.children) > 0 {
			m.openTreeNode(node)
		}
	case "enter":
		if open {
			delete(m.treeOpen, node.proc.ID)
		} else if len(node.children) > 0 {
			m.openTreeNode(node)
		}
	case "left", "h":
		if open {
			delete(m.treeOpen, node.proc.ID)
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
// then the name.
func (w *lineWriter) treeLabel(line listItem, open bool, width int) {
	node := line.node
	arrow, style := "  ", textStyle
	if len(node.children) > 0 {
		arrow, style = "▸ ", boldStyle
		if open {
			arrow = "▾ "
		}
	}
	guide := ansi.Truncate(line.guide, width, "")
	arrow = ansi.Truncate(arrow, width-ansi.StringWidth(guide), "")
	room := width - ansi.StringWidth(guide+arrow)

	own, short := node.ownNotes()
	if ansi.StringWidth(node.name+own) > room {
		own = short
	}
	// An own note that leaves no letter of the name is of no use.
	if room-ansi.StringWidth(own) < 2 {
		own = ""
	}
	name := ansi.Truncate(node.name, room-ansi.StringWidth(own), "…")
	note := cutNote(node.note, room-ansi.StringWidth(name+own))

	w.add(guideStyle, guide)
	w.add(subStyle, arrow)
	w.add(style, name)
	w.add(dimStyle, note)
	w.add(subStyle, own)
	w.space(room - ansi.StringWidth(name+note+own))
}
