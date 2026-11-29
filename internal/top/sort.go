package top

import (
	"cmp"
	"slices"
	"strings"
)

type sortOrder int

const (
	byImpact sortOrder = iota // the start order
	byCPU
	byMemory
	sortOrders // how many there are
)

func (o sortOrder) String() string { return [...]string{"impact", "CPU", "memory"}[o] }

// capacity is what the Mac has. A part is 0 until a read has it, and a later
// read without it keeps the last value, as neither changes while a Mac runs.
type capacity struct {
	cores  int
	memory uint64
}

func (c *capacity) keep(t Totals) {
	if t.Cores > 0 {
		c.cores = t.Cores
	}
	if t.MemoryTotal != nil && *t.MemoryTotal > 0 {
		c.memory = *t.MemoryTotal
	}
}

// shares are the parts of the whole Mac that some usage takes. An unknown total
// gives 0.
func (c capacity) shares(memory uint64, cores float64) (cpuShare, memoryShare float64) {
	if c.cores > 0 {
		cpuShare = cores / float64(c.cores)
	}
	if c.memory > 0 {
		memoryShare = float64(memory) / float64(c.memory)
	}
	return cpuShare, memoryShare
}

// rank is the number the current order puts the biggest first by. An unknown
// CPU number arrives here as 0 cores.
func (m Model) rank(memory uint64, cores float64) float64 {
	switch {
	case m.order == byCPU:
		return cores
	// Without the total memory there is no memory share to compare with.
	case m.order == byMemory || m.capacity.memory == 0:
		return float64(memory)
	}
	return max(m.capacity.shares(memory, cores))
}

// boldNumbers says which numbers of an app row or a tree line are bold: the
// sorted column, or in impact order the number that set its rank.
func (m Model) boldNumbers(bytes uint64, used float64) (memory, cores bool) {
	switch m.order {
	case byCPU:
		return false, true
	case byMemory:
		return true, false
	}
	cpuShare, memoryShare := m.capacity.shares(bytes, used)
	cores = m.capacity.memory > 0 && cpuShare > memoryShare
	return !cores, cores
}

// sortRows orders the rows, the processes of each row and the tree by the current
// order, biggest first, then by name and pid.
func (m *Model) sortRows() {
	m.sortTree(m.roots)
	for _, row := range m.rows {
		slices.SortFunc(row.Procs, func(a, b Proc) int {
			return cmp.Or(
				cmp.Compare(m.rank(b.Memory, b.Cores), m.rank(a.Memory, a.Cores)),
				strings.Compare(a.displayName(), b.displayName()),
				cmp.Compare(a.ID.PID, b.ID.PID),
			)
		})
	}
	slices.SortFunc(m.rows, func(a, b Row) int {
		return cmp.Or(
			cmp.Compare(m.rank(b.Memory, b.Cores), m.rank(a.Memory, a.Cores)),
			strings.Compare(a.Name, b.Name),
			cmp.Compare(lowestPID(a), lowestPID(b)),
		)
	})
}

func lowestPID(row Row) int {
	return slices.MinFunc(row.Procs, func(a, b Proc) int { return cmp.Compare(a.ID.PID, b.ID.PID) }).ID.PID
}
