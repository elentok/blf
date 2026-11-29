package top

import (
	"testing"
	"time"
)

func TestSystemRows(t *testing.T) {
	ownSync := listProc(mine(10, "/opt/bin/sync"), 300*mb, 0)
	rootSync := listProc(system(20, "/usr/libexec/sync"), 200*mb, 0)
	rootWorker := listProc(system(21, "/usr/libexec/sync"), 100*mb, 0)
	later := func(p Process, cpu time.Duration) Process {
		p.CPUTime = cpu
		return p
	}

	m := twoReads(t,
		Snapshot{Processes: []Process{ownSync, rootSync, rootWorker}},
		Snapshot{Processes: []Process{
			ownSync,
			later(rootSync, 800*time.Millisecond),
			later(rootWorker, 200*time.Millisecond),
		}})

	assertList(t, m,
		listLine("▌ ", "  sync", "300 MB", 16, "·"),
		"",
		listLine("  ", "▸ sync  2", "300 MB", 16, "0.5"),
	)

	m, _ = pressKey(selectLine(m, 1), keyRight)
	assertList(t, m,
		listLine("  ", "  sync", "300 MB", 16, "·"),
		"",
		listLine("▌ ", "▾ sync  2", "300 MB", 16, "0.5"),
		listLine("  ", "      sync", "200 MB", 11, "0.4"),
		listLine("  ", "      sync", "100 MB", 5, "0.1"),
	)
}
