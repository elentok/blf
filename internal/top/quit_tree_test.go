package top

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

var keyA = tea.KeyPressMsg{Code: 'a', Text: "a"}

// claudeTree is the app with a helper under it. Under the helper are a tool of
// yours and a system process with another process of yours under it.
func claudeTree() []Process {
	return []Process{
		child(mine(10, claudeApp), 1, 2*gb),
		child(mine(11, claudeHelp), 10, 768*mb),
		child(mine(12, claudeTool), 11, 256*mb),
		child(system(13, "/usr/sbin/daemon"), 11, 512*mb),
		child(mine(14, "/opt/bin/under"), 13, 100*mb),
	}
}

// sentByPid presses the keys and returns what the sender got, ordered by pid.
func sentByPid(m Model, keys ...tea.KeyPressMsg) []sentCall {
	last := len(keys) - 1
	m, cmd := pressKey(press(m, keys[:last]...), keys[last])
	runAll(cmd)
	calls := slices.Clone(sentCalls(m))
	slices.SortStableFunc(calls, func(a, b sentCall) int { return a.pid - b.pid })
	return calls
}

func TestQuitTree(t *testing.T) {
	t.Run("the quit box of a parent offers the process and the branch", func(t *testing.T) {
		m := press(treeModel(t, 96, claudeTree()...), keyX)
		assertBox(t, m,
			"",
			"Quit claude?",
			"",
			" y   only this process        2.0 GB",
			"",
			" a   it and 3 under it        3.1 GB",
			"",
			"f force quit   esc cancel",
			"",
		)
		assertBox(t, press(m, keyF),
			"",
			"Force quit claude?",
			"",
			" y   only this process        2.0 GB",
			"",
			" a   it and 3 under it        3.1 GB",
			"Unsaved work will be lost",
			"",
			"esc cancel",
			"",
		)
	})

	t.Run("each choice sends to its targets", func(t *testing.T) {
		tests := []struct {
			name string
			keys []tea.KeyPressMsg
			want []sentCall
		}{
			{"y", []tea.KeyPressMsg{keyX, keyY}, []sentCall{quitCall(10)}},
			{"a", []tea.KeyPressMsg{keyX, keyA}, []sentCall{quitCall(10), termCall(11), termCall(12), termCall(14)}},
			{"force y", []tea.KeyPressMsg{keyForceX, keyY}, []sentCall{killCall(10)}},
			{"force a", []tea.KeyPressMsg{keyForceX, keyA}, []sentCall{killCall(10), killCall(11), killCall(12), killCall(14)}},
			{"a helper parent", []tea.KeyPressMsg{keyRight, keyDown, keyX, keyA}, []sentCall{termCall(11), termCall(12), termCall(14)}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := sentByPid(treeModel(t, 96, claudeTree()...), tt.keys...); !slices.Equal(got, tt.want) {
					t.Errorf("calls = %v, want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("a branch includes the processes a search hides", func(t *testing.T) {
		m := treeModel(t, 96, claudeTree()...)
		m = press(typeText(press(m, keySlash), "tool"), keyEnter)
		if got := sentByPid(m, keyX, keyA); len(got) != 4 {
			t.Errorf("calls = %v", got)
		}
	})

	t.Run("a leaf gets the process box, where a does nothing", func(t *testing.T) {
		worker := mine(20, "/opt/bin/worker", "worker", "--once")
		m := press(treeModel(t, 96, child(worker, 1, 200*mb)), keyX)
		assertBox(t, m,
			"", "Quit --once?", "", "1 process · frees about 200 MB", "",
			" y  quit    f force quit   esc cancel", "")
		if got := sentByPid(m, keyA, keyY); !slices.Equal(got, []sentCall{termCall(20)}) {
			t.Errorf("calls = %v", got)
		}
	})

	t.Run("a parent with only system processes under it gets the leaf box", func(t *testing.T) {
		m := treeModel(t, 96,
			child(mine(20, "/opt/bin/worker"), 1, 200*mb),
			child(system(21, "/usr/sbin/daemon"), 20, mb),
		)
		assertBox(t, press(m, keyX),
			"", "Quit worker?", "", "1 process · frees about 200 MB", "",
			" y  quit    f force quit   esc cancel", "")
	})

	t.Run("a does nothing in the box of a row", func(t *testing.T) {
		if got := sentByPid(listModel(t, claude()...), keyX, keyA); len(got) > 0 {
			t.Errorf("calls = %v", got)
		}
	})

	t.Run("busy processes count over the whole branch", func(t *testing.T) {
		m := press(treeModelWithCPU(t, map[int]float64{12: 0.5}, claudeTree()...), keyX)
		got := boxContent(m)
		want := "1 is busy right now: tool (0.5 cores)"
		if !slices.Contains(got, want) {
			t.Errorf("box = %q, want %q", got, want)
		}
	})

	t.Run("a system line shows only the note", func(t *testing.T) {
		m := treeModel(t, 96,
			child(system(30, "/usr/sbin/daemon"), 1, 200*mb),
			child(mine(31, "/opt/bin/worker"), 30, mb),
		)
		for _, key := range []tea.KeyPressMsg{keyX, keyForceX} {
			next := press(m, key)
			if next.confirm != nil || next.note != "daemon is a system process and cannot be quit" {
				t.Errorf("%s: box %v, note %q", key, next.confirm, next.note)
			}
		}
	})

	t.Run("shows the folder of a same-named app", func(t *testing.T) {
		m := treeModel(t, 96,
			child(mine(10, "/Applications/Foo.app/Contents/MacOS/Foo"), 1, 2*gb),
			child(mine(11, "/Applications/Foo.app/Contents/MacOS/other"), 10, gb),
			child(mine(20, testHome+"/Applications/Foo.app/Contents/MacOS/Foo"), 1, mb),
		)
		for name, keys := range map[string][]tea.KeyPressMsg{"branch": {keyX}, "leaf": {keyRight, keyDown, keyX}} {
			t.Run(name, func(t *testing.T) {
				if got := boxContent(press(m, keys...)); !slices.Contains(got, "/Applications") {
					t.Errorf("box = %q", got)
				}
			})
		}
	})

	t.Run("shows the folder of a web app and a normal app of one name", func(t *testing.T) {
		m := treeModel(t, 96,
			child(mine(10, "/Applications/Mail.app/Contents/MacOS/Mail"), 1, 2*gb),
			child(mine(20, webAppExe, webAppExe, "--bundlepath", testHome+"/Applications/Mail.app"), 1, mb),
		)
		for want, keys := range map[string][]tea.KeyPressMsg{"/Applications": {keyX}, "~/Applications": {keyEnd, keyX}} {
			if got := boxContent(press(m, keys...)); !slices.Contains(got, want) {
				t.Errorf("want %s, box = %q", want, got)
			}
		}
	})
}

// withSelf makes blf top the process of the pid.
func withSelf(m Model, pid int) Model {
	m.cfg.SelfPID = pid
	return m
}

func TestQuitSelf(t *testing.T) {
	t.Run("a row quit skips blf top, in the box too", func(t *testing.T) {
		m := withSelf(listModel(t, claude()...), 12)
		assertBox(t, press(m, keyForceX),
			"",
			"Force quit all of claude?",
			"",
			"2 processes · frees about 2.8 GB",
			"Unsaved work will be lost",
			"",
			" y  force quit all    esc cancel",
			"",
		)
		if got := sentByPid(m, keyForceX, keyY); !slices.Equal(got, []sentCall{killCall(10), killCall(11)}) {
			t.Errorf("calls = %v", got)
		}
	})

	t.Run("with only blf top left, only the note shows", func(t *testing.T) {
		self := func() Process { return child(mine(20, "/opt/bin/blf"), 1, mb) }
		tests := map[string]func(t *testing.T) Model{
			"row": func(t *testing.T) Model { return listModel(t, self()) },
			"process line": func(t *testing.T) Model {
				other := child(mine(21, "/opt/bin/blf"), 1, mb/2)
				return press(listModel(t, self(), other), keyRight, keyDown)
			},
			"tree leaf": func(t *testing.T) Model { return treeModel(t, 96, self()) },
		}
		for name, model := range tests {
			t.Run(name, func(t *testing.T) {
				for _, key := range []tea.KeyPressMsg{keyX, keyForceX} {
					m, cmd := pressKey(withSelf(model(t), 20), key)
					if m.confirm != nil || cmd != nil {
						t.Errorf("%s: box %+v", key, m.confirm)
					}
					assertBottom(t, m, "Press q to close blf top")
				}
			})
		}
	})

	t.Run("a branch leaves blf top out of the count and memory", func(t *testing.T) {
		m := withSelf(treeModel(t, 96, claudeTree()...), 12)
		assertBox(t, press(m, keyX),
			"",
			"Quit claude?",
			"",
			" y   only this process        2.0 GB",
			"",
			" a   it and 2 under it        2.8 GB",
			"This also closes blf top",
			"",
			"f force quit   esc cancel",
			"",
		)
		if got := sentByPid(m, keyX, keyA); !slices.Equal(got, []sentCall{quitCall(10), termCall(11), termCall(14)}) {
			t.Errorf("calls = %v", got)
		}
	})

	t.Run("a parent that is blf top offers only a", func(t *testing.T) {
		m := withSelf(treeModel(t, 96, claudeTree()...), 10)
		assertBox(t, press(m, keyX),
			"",
			"Quit claude?",
			"",
			" a   3 under it               1.1 GB",
			"",
			"f force quit   esc cancel",
			"",
		)
		ignored, cmd := pressKey(press(m, keyX), keyY)
		if ignored.confirm == nil || cmd != nil {
			t.Errorf("y: box %+v", ignored.confirm)
		}
		if got := sentByPid(m, keyX, keyY, keyA); !slices.Equal(got, []sentCall{termCall(11), termCall(12), termCall(14)}) {
			t.Errorf("calls = %v", got)
		}
	})

	t.Run("a parent that is blf top with one process under it offers it", func(t *testing.T) {
		m := withSelf(treeModel(t, 96,
			child(mine(20, "/opt/bin/blf"), 1, mb),
			child(mine(21, "/opt/bin/under"), 20, mb),
		), 20)
		if got := sentByPid(m, keyX, keyY, keyA); !slices.Equal(got, []sentCall{termCall(21)}) {
			t.Errorf("calls = %v", got)
		}
	})

	t.Run("a parent with only blf top under it gets the leaf box", func(t *testing.T) {
		m := withSelf(treeModel(t, 96,
			child(mine(20, "/opt/bin/worker"), 1, 200*mb),
			child(mine(21, "/opt/bin/blf"), 20, mb),
		), 21)
		assertBox(t, press(m, keyX),
			"", "Quit worker?", "", "1 process · frees about 200 MB",
			"This also closes blf top", "",
			" y  quit    f force quit   esc cancel", "")
		if got := sentByPid(m, keyX, keyA, keyY); !slices.Equal(got, []sentCall{termCall(20)}) {
			t.Errorf("calls = %v", got)
		}
	})

	// terminal is a terminal with a shell that runs blf top, and another terminal.
	terminal := func() []Process {
		return []Process{
			child(mine(10, "/opt/bin/term"), 1, 400*mb),
			child(mine(11, "/bin/zsh"), 10, 20*mb),
			child(mine(12, "/opt/bin/blf"), 11, 10*mb),
			child(mine(30, "/opt/bin/other"), 1, mb),
		}
	}
	const warning = "This also closes blf top"

	t.Run("warns when a target is an ancestor", func(t *testing.T) {
		tests := []struct {
			name string
			keys []tea.KeyPressMsg
			want bool
		}{
			{"the terminal", []tea.KeyPressMsg{keyX}, true},
			{"the shell", []tea.KeyPressMsg{keyRight, keyDown, keyX}, true},
			{"another terminal", []tea.KeyPressMsg{keyDown, keyX}, false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				m := press(withSelf(treeModel(t, 96, terminal()...), 12), tt.keys...)
				if m.confirm == nil {
					t.Fatalf("no box, note %q", m.note)
				}
				if got := slices.Contains(boxContent(m), warning); got != tt.want {
					t.Errorf("box = %q", boxContent(m))
				}
			})
		}
	})

	t.Run("the warning is yellow, between the busy line and the lost work", func(t *testing.T) {
		m := withSelf(treeModelWithCPU(t, map[int]float64{11: 0.5}, terminal()...), 12)
		m = press(m, keyForceX)
		assertBox(t, m,
			"",
			"Force quit term?",
			"",
			" y   only this process        400 MB",
			"",
			" a   it and 1 under it        420 MB",
			"1 is busy right now: zsh (0.5 cores)",
			warning,
			"Unsaved work will be lost",
			"",
			"esc cancel",
			"",
		)
		if got := strings.Join(m.confirm.lines(96, 40), "\n"); !strings.Contains(got, yellowStyle.Render(warning)) {
			t.Errorf("box = %q", got)
		}
	})

	t.Run("a loop of parents ends", func(t *testing.T) {
		procs := []Process{
			child(mine(11, "/bin/zsh"), 12, 20*mb),
			child(mine(12, "/opt/bin/blf"), 11, 10*mb),
			child(mine(30, "/opt/bin/other"), 1, 400*mb),
		}
		m := press(withSelf(listModel(t, procs...), 12), keyX)
		if m.confirm == nil || slices.Contains(boxContent(m), warning) {
			t.Errorf("box = %q", boxContent(m))
		}
	})
}

// quitTree presses the keys, confirms with the last one and delivers the results.
func quitTree(m Model, keys ...tea.KeyPressMsg) Model {
	last := len(keys) - 1
	m, cmd := pressKey(press(m, keys[:last]...), keys[last])
	for _, msg := range runAll(cmd) {
		if sent, ok := msg.(sentMsg); ok {
			next, _ := m.Update(sent)
			m = next.(Model)
		}
	}
	return m
}

func TestQuitTreeMarks(t *testing.T) {
	// openAll opens claude and Helper, and stays on claude. daemon starts open
	// with them, as the only parent below Helper that has one child.
	openAll := func(m Model) Model {
		return press(m, keyRight, keyDown, keyRight, keyDown, keyRight, keyUp, keyUp)
	}
	// without is claudeTree with the processes of the pids ended.
	without := func(pids ...int) []Process {
		return slices.DeleteFunc(claudeTree(), func(p Process) bool { return slices.Contains(pids, p.ID.PID) })
	}

	t.Run("y marks only the process", func(t *testing.T) {
		m := quitTree(treeModel(t, 96, claudeTree()...), keyX, keyY)
		assertMarks(t, m, "▸ claude  quitting…  own 2.0 GB")
		assertMarks(t, openAll(m), "▾ claude  quitting…  own 2.0 GB")
		// What is under it has no part in it.
		assertMarks(t, readAfter(t, m, time.Second, without(10)...))
	})

	t.Run("a marks each signalled process", func(t *testing.T) {
		m := quitTree(treeModel(t, 96, claudeTree()...), keyX, keyA)
		assertMarks(t, openAll(m),
			"▾ claude  quitting…  own 2.0 GB",
			"└  ▾ Helper  quitting…  own 768 MB",
			"   │  └    under  quitting…",
			"   └    tool  quitting…",
		)
	})

	t.Run("a mark replaces the grey note", func(t *testing.T) {
		worker := mine(20, "/opt/bin/worker", "worker", "--once")
		m := treeModel(t, 96, child(worker, 1, 200*mb))
		assertNames(t, m, "  worker  --once")
		assertMarks(t, quitTree(m, keyX, keyY), "  worker  quitting…")
	})

	t.Run("a closed parent keeps the mark while a hidden process is alive", func(t *testing.T) {
		m := press(treeModel(t, 96, claudeTree()...), keyX)
		// The parent itself gets no signal, so only what is under it counts.
		m.cfg.Sender.(*fakeSender).quitErrs = map[int]error{10: errors.New("failed")}
		m = quitTree(m, keyA)
		assertMarks(t, m, "▸ claude  quitting…  own 2.0 GB")
		// under is no longer below claude, and still counts for its branch.
		assertMarks(t, readAfter(t, m, time.Second, without(11, 12)...), "  claude  quitting…")
		assertMarks(t, readAfter(t, m, stillRunningAfter, without(11, 12)...), "  claude  still running")
		assertMarks(t, readAfter(t, m, time.Second, without(11, 12, 14)...))
	})

	t.Run("still running wins on a branch", func(t *testing.T) {
		procs := append(claudeTree(), child(mine(15, claudeApp), 11, mb))
		m := press(treeModel(t, 96, procs...), keyX)
		m.cfg.Sender.(*fakeSender).replies = map[int]int{15: QuitNoAnswer}
		assertMarks(t, quitTree(m, keyA), "▸ claude  still running  own 2.0 GB")
	})

	t.Run("each child of a gone parent shows its own mark", func(t *testing.T) {
		m := quitTree(treeModel(t, 96, claudeTree()...), keyX, keyA)
		m = readAfter(t, m, time.Second, without(10)...)
		assertMarks(t, m, "▸ Helper  quitting…  own 768 MB")
		m = readAfter(t, m, time.Second, without(10, 11)...)
		assertMarks(t, m, "  tool  quitting…")
	})

	t.Run("a grouped quit marks the signalled tree lines only", func(t *testing.T) {
		m := press(treeModel(t, 96, claudeTree()...), keyTab)
		m = press(quitTree(m, keyForceX, keyY), keyTab)
		m = readAfter(t, m, time.Second, without(10)...)
		assertMarks(t, openAll(m),
			"▾ Helper  quitting…  own 768 MB",
			"└    tool  quitting…",
		)
	})

	t.Run("x on a quitting branch only notes it", func(t *testing.T) {
		m := quitTree(treeModel(t, 96, claudeTree()...), keyX, keyA)
		m, cmd := pressKey(m, keyX)
		if m.confirm != nil || cmd != nil {
			t.Errorf("box = %+v", m.confirm)
		}
		assertBottom(t, m, "claude is already quitting")
	})

	t.Run("x on a still running branch forces it, with both choices", func(t *testing.T) {
		m := quitTree(treeModel(t, 96, claudeTree()...), keyX, keyA)
		m = press(readAfter(t, m, stillRunningAfter, claudeTree()...), keyX)
		assertBox(t, m,
			"",
			"Force quit claude?",
			"",
			" y   only this process        2.0 GB",
			"",
			" a   it and 3 under it        3.1 GB",
			"Unsaved work will be lost",
			"",
			"esc cancel",
			"",
		)
	})

	t.Run("a mark widens x on no other line", func(t *testing.T) {
		tests := []struct {
			name string
			quit []tea.KeyPressMsg
			next []tea.KeyPressMsg
		}{
			{"child of a quit process", []tea.KeyPressMsg{keyX, keyY}, []tea.KeyPressMsg{keyRight, keyDown, keyX}},
			{"parent of a quit branch", []tea.KeyPressMsg{keyRight, keyDown, keyX, keyA}, []tea.KeyPressMsg{keyUp, keyX}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				m := quitTree(treeModel(t, 96, claudeTree()...), tt.quit...)
				m = press(readAfter(t, m, stillRunningAfter, claudeTree()...), tt.next...)
				if m.confirm == nil || m.confirm.force {
					t.Errorf("box = %+v, note %q", m.confirm, m.note)
				}
			})
		}
	})

	t.Run("a branch keeps its mark when one of its processes is quit again", func(t *testing.T) {
		m := press(treeModel(t, 96, claudeTree()...), keyRight, keyDown, keyX)
		m.cfg.Sender.(*fakeSender).signalErrs = map[int]error{11: errors.New("failed")}
		m = quitTree(m, keyA)
		// Force quit tool, the last line below Helper.
		m = quitTree(press(m, keyRight, keyDown, keyDown), keyForceX, keyY)
		m = readAfter(t, m, time.Second, without(14)...)
		assertMarks(t, m,
			"└  ▾ Helper  quitting…  own 768 MB",
			"   └    tool  quitting…",
		)
	})

	t.Run("a mark outlasts the own note on a tight line", func(t *testing.T) {
		m := treeModel(t, 64,
			child(mine(20, "/opt/bin/worker"), 1, 200*mb),
			child(mine(21, "/opt/bin/under"), 20, mb),
		)
		m = quitTree(m, keyX, keyY)
		if got := screenText(m); !strings.Contains(got, "worker  quitting…") {
			t.Errorf("screen:\n%s", got)
		}
	})
}
