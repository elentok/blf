package top

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestSystemRows(t *testing.T) {
	ownSync := listProc(mine(10, "/opt/bin/sync"), 300*mb, 0)
	rootSync := listProc(system(20, "/usr/libexec/sync"), 200*mb, 0)
	rootWorker := listProc(system(21, "/usr/libexec/sync"), 100*mb, 0)
	// A system process has a command line and never a folder of ours to show.
	rootSync.Command, rootSync.Cwd = "/usr/libexec/sync --all", "/"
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
		listLine("  ", "▸ sync  2  system", "300 MB", 16, "0.5"),
	)

	m, _ = pressKey(selectLine(m, 1), keyRight)
	assertList(t, m,
		listLine("  ", "  sync", "300 MB", 16, "·"),
		"",
		listLine("▌ ", "▾ sync  2  system", "300 MB", 16, "0.5"),
		listLine("  ", "    ├ /usr/libexec/sync --all  system", "200 MB", 11, "0.4"),
		listLine("  ", "    └ sync  system", "100 MB", 5, "0.1"),
	)

	t.Run("x and X only note that it cannot be quit", func(t *testing.T) {
		for line, index := range map[string]int{"row": 1, "process line": 2} {
			for _, key := range []tea.KeyPressMsg{keyX, keyForceX} {
				got, cmd := pressKey(selectLine(m, index), key)
				if got.confirm != nil || cmd != nil || len(sentCalls(got)) > 0 {
					t.Errorf("%s %s: box %v, calls %v", line, key, got.confirm, sentCalls(got))
				}
				if note := bottomLine(t, got); note != "sync is a system process and cannot be quit" {
					t.Errorf("%s %s: note = %q", line, key, note)
				}
			}
		}
	})
}
