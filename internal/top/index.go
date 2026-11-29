package top

import "iter"

// procIndex finds the processes of one snapshot. A new one is made for each.
type procIndex struct {
	byPID map[int]Proc // without notes
	// rows is the app row of each process. The rows share their processes with the
	// model's, so a re-sort shows here too.
	rows  map[Identity]Row
	nodes map[Identity]*treeNode // filled by buildTree
}

func newProcIndex(procs []Proc) procIndex {
	ix := procIndex{
		byPID: make(map[int]Proc, len(procs)),
		rows:  make(map[Identity]Row, len(procs)),
		nodes: make(map[Identity]*treeNode, len(procs)),
	}
	for _, p := range procs {
		ix.byPID[p.ID.PID] = p
	}
	return ix
}

// holdRows records which row holds each process, as the rows are now.
func (ix procIndex) holdRows(rows []Row) {
	for _, row := range rows {
		for _, p := range row.Procs {
			ix.rows[p.ID] = row
		}
	}
}

// parents walks up from p, yielding each process with its parent. A parent that
// is not listed ends the walk, and so does one that was yielded before. In a loop
// through p, p is therefore yielded as a parent once.
func (ix procIndex) parents(p Proc) iter.Seq2[Proc, Proc] {
	return func(yield func(child, parent Proc) bool) {
		seen := map[int]bool{}
		for child := p; ; {
			parent, listed := ix.byPID[child.PPID]
			if !listed || seen[child.PPID] || !yield(child, parent) {
				return
			}
			seen[child.PPID] = true
			child = parent
		}
	}
}
