package top

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

var (
	keyUp   = tea.KeyPressMsg{Code: tea.KeyUp}
	keyDown = tea.KeyPressMsg{Code: tea.KeyDown}
	keyJ    = tea.KeyPressMsg{Code: 'j', Text: "j"}
	keyK    = tea.KeyPressMsg{Code: 'k', Text: "k"}
	keyG    = tea.KeyPressMsg{Code: 'g', Text: "g"}
	keyEnd  = tea.KeyPressMsg{Code: 'g', ShiftedCode: 'G', Text: "G", Mod: tea.ModShift}
	keyS    = tea.KeyPressMsg{Code: 's', Text: "s"}
)

func press(m Model, keys ...tea.KeyPressMsg) Model {
	for _, key := range keys {
		m, _ = pressKey(m, key)
	}
	return m
}

// reads delivers the first of the snapshots to a model of the given height, and
// returns a function that delivers the next one two seconds later, or after the
// freeze that a movement key started.
func reads(t *testing.T, height int, snaps ...Snapshot) (Model, func(Model) Model) {
	t.Helper()
	var script []fakeRead
	for _, snap := range snaps {
		script = append(script, fakeRead{snap: snap})
	}
	m, clock := newTestModel(96, height, script...)
	return deliverRead(t, m), func(m Model) Model {
		wait := 2 * time.Second
		if m.frozen {
			wait = freezeTime
		}
		for _, msg := range clock.Advance(wait) {
			next, _ := m.Update(msg)
			m = next.(Model)
		}
		return deliverRead(t, m)
	}
}

func processes(procs ...Process) Snapshot { return Snapshot{Processes: procs} }

// program is a process of yours in a row of its own name.
func program(pid int, name string, memory uint64) Process {
	return listProc(mine(pid, "/opt/bin/"+name), memory, 0)
}

// worker is one of the processes of the "worker" row, told apart by its folder.
func worker(pid int, memory uint64) Process {
	p := mine(pid, "/opt/bin/worker")
	p.Cwd = fmt.Sprintf("/w%d", pid)
	return listProc(p, memory, 0)
}

// listed is the name column of the list lines on screen, blank lines dropped. The
// selected line starts with ">".
func listed(m Model) []string {
	var out []string
	for _, line := range screenLines(m)[listStart:] {
		if line == "" {
			continue
		}
		runes := []rune(line)
		marker := " "
		if runes[2] == '▌' {
			marker = ">"
		}
		out = append(out, marker+strings.TrimRight(string(runes[4:min(len(runes), 58)]), " "))
	}
	return out
}

func assertListed(t *testing.T, m Model, want ...string) {
	t.Helper()
	if got := listed(m); !slices.Equal(got, want) {
		t.Errorf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func assertSelected(t *testing.T, m Model, want string) {
	t.Helper()
	for _, line := range listed(m) {
		if got, selected := strings.CutPrefix(line, ">"); selected {
			if got != want {
				t.Errorf("selected %q, want %q", got, want)
			}
			return
		}
	}
	t.Errorf("no selected line, want %q:\n%s", want, strings.Join(listed(m), "\n"))
}

// loaded is a read of a 10-core Mac with 10 GB, where each program has used the
// given CPU time.
func loaded(alpha, beta, gamma time.Duration) Snapshot {
	snap := processes(
		listProc(mine(1, "/opt/bin/alpha"), 3*gb, alpha),
		listProc(mine(2, "/opt/bin/beta"), 1*gb, beta),
		listProc(mine(3, "/opt/bin/gamma"), 2*gb, gamma),
	)
	snap.Totals = Totals{Cores: 10, MemoryTotal: ptr(10 * gb)}
	return snap
}

// sortLooks checks the sort name, the arrow in the heading and which row numbers
// are bold. A number is "memory" or "cores" of one row.
func sortLooks(t *testing.T, m Model, name, arrow string, bold ...string) {
	t.Helper()
	lines := screenLines(m)
	if view := lines[listStart-3]; !strings.HasSuffix(strings.TrimRight(view, " "), "sorted by "+name) {
		t.Errorf("view line = %q, want sorted by %s", view, name)
	}
	heading, content := lines[listStart-1], m.View().Content
	if got := strings.Count(heading, "▾"); got != min(1, len(arrow)) {
		t.Errorf("heading %q has %d arrows", heading, got)
	}
	if arrow != "" {
		width := map[string]int{"MEMORY": memoryWidth, "CORES": coresWidth}[arrow]
		styled := fg("#b4befe").Bold(true).Render(fmt.Sprintf("%*s", width, arrow+" ▾"))
		if !strings.Contains(content, styled) {
			t.Errorf("missing heading %q in %q", styled, content)
		}
	}
	// beta and gamma are never selected here, so their cells have no background.
	cells := map[string]struct {
		color, text string
		width       int
	}{
		"beta memory":  {colorText, "1.0 GB", memoryWidth},
		"gamma memory": {colorText, "2.0 GB", memoryWidth},
		"beta cores":   {colorRed, "5.0", coresWidth},
		"gamma cores":  {colorRed, "1.0", coresWidth},
	}
	for cell, c := range cells {
		if !strings.Contains(heading+content, c.text) {
			t.Fatalf("%s: no %q on screen", cell, c.text)
		}
		styled := fg(c.color).Bold(true).Render(fmt.Sprintf("%*s", c.width, c.text))
		if got, want := strings.Contains(content, styled), slices.Contains(bold, cell); got != want {
			t.Errorf("sorted by %s: %s bold = %v, want %v", name, cell, got, want)
		}
	}
}

func TestSortSearchKeys(t *testing.T) {
	// Cores over the two seconds: alpha 0.5, beta 5, gamma 1.
	first := loaded(0, 0, 0)
	second := loaded(time.Second, 10*time.Second, 2*time.Second)

	t.Run("s cycles impact, CPU and memory", func(t *testing.T) {
		m, next := reads(t, 30, first, second)
		m = next(m)

		// Impact: beta by its cores (0.5), alpha and gamma by memory (0.3, 0.2).
		assertListed(t, m, ">  beta", "   alpha", "   gamma")
		m = press(m, keyEnd, keyUp) // select alpha
		assertListed(t, m, "   beta", ">  alpha", "   gamma")
		sortLooks(t, m, "impact", "", "beta cores", "gamma memory")

		m = press(m, keyS)
		assertListed(t, m, "   beta", "   gamma", ">  alpha")
		sortLooks(t, m, "CPU", "CORES", "beta cores", "gamma cores")

		m = press(m, keyS)
		assertListed(t, m, ">  alpha", "   gamma", "   beta")
		sortLooks(t, m, "memory", "MEMORY", "beta memory", "gamma memory")

		m = press(m, keyS)
		assertListed(t, m, "   beta", ">  alpha", "   gamma")
		sortLooks(t, m, "impact", "", "beta cores", "gamma memory")
	})

	t.Run("impact uses memory only before the second CPU sample", func(t *testing.T) {
		m, next := reads(t, 30, first, second)
		assertListed(t, m, ">  alpha", "   gamma", "   beta")
		bold := boldStyle.Render(fmt.Sprintf("%*s", memoryWidth, "1.0 GB"))
		if content := m.View().Content; !strings.Contains(content, bold) {
			t.Errorf("missing bold memory %q in %q", bold, content)
		}
		assertListed(t, next(m), ">  beta", "   alpha", "   gamma")
	})

	t.Run("impact keeps the totals a later read misses", func(t *testing.T) {
		missing := second
		missing.Totals = Totals{}
		m, next := reads(t, 30, first, missing)
		assertListed(t, next(m), ">  beta", "   alpha", "   gamma")
	})

	t.Run("impact without total memory ranks by memory bytes", func(t *testing.T) {
		a, b := first, second
		a.Totals, b.Totals = Totals{Cores: 10}, Totals{Cores: 10}
		m, next := reads(t, 30, a, b)
		assertListed(t, next(m), ">  alpha", "   gamma", "   beta")
	})

	t.Run("process lines are never bold and use the same order", func(t *testing.T) {
		m, _ := reads(t, 30, processes(worker(1, 100*mb), worker(2, 200*mb)))
		m = press(m, keyRight, keyS, keyS)
		assertListed(t, m, ">▾ worker  2", "     ├ /w2", "     └ /w1")
		bold := fg(colorSubtext).Bold(true).Render(fmt.Sprintf("%*s", memoryWidth, "200 MB"))
		if content := m.View().Content; strings.Contains(content, bold) {
			t.Errorf("bold process memory in %q", content)
		}
	})

	t.Run("ties sort by name, then lowest pid", func(t *testing.T) {
		app := func(pid int, folder string) Process {
			return listProc(mine(pid, folder+"/Ed.app/Contents/MacOS/Ed"), 100*mb, 0)
		}
		m, _ := reads(t, 30, processes(
			program(1, "zed", 100*mb), app(9, "/a"), app(7, "/b"), program(2, "abc", 100*mb),
		))
		for range 3 {
			var got []int
			for _, row := range m.rows {
				got = append(got, row.Procs[0].ID.PID)
			}
			if want := []int{7, 9, 2, 1}; !slices.Equal(got, want) {
				t.Errorf("order = %v, want %v", got, want)
			}
			m = press(m, keyS)
		}
	})

	t.Run("movement keys stop at the ends and skip blank lines", func(t *testing.T) {
		m, _ := reads(t, 30, processes(worker(1, 300*mb), worker(2, 200*mb), program(3, "other", mb)))
		m = press(m, keyRight)
		for _, step := range []struct {
			key  tea.KeyPressMsg
			want string
		}{
			{keyUp, "▾ worker  2"},
			{keyK, "▾ worker  2"},
			{keyJ, "    ├ /w1"},
			{keyDown, "    └ /w2"},
			{keyJ, "  other"},
			{keyJ, "  other"},
			{keyDown, "  other"},
			{keyK, "    └ /w2"},
			{keyUp, "    ├ /w1"},
			{keyEnd, "  other"},
			{keyG, "▾ worker  2"},
		} {
			m = press(m, step.key)
			assertSelected(t, m, step.want)
		}
	})

	before := processes(program(1, "one", 300*mb), program(2, "two", 200*mb), program(3, "three", 100*mb))
	after := processes(program(1, "one", 100*mb), program(2, "two", 200*mb), program(3, "three", 300*mb))

	t.Run("a selection never moved stays on top", func(t *testing.T) {
		m, next := reads(t, 30, before, after)
		assertListed(t, next(m), ">  three", "   two", "   one")
	})

	t.Run("sort does not start following", func(t *testing.T) {
		m, next := reads(t, 30, first, second)
		m = press(next(m), keyS, keyS)
		assertListed(t, m, ">  alpha", "   gamma", "   beta")
	})

	t.Run("a moved selection follows its row", func(t *testing.T) {
		m, next := reads(t, 30, before, after)
		m = next(press(m, keyUp))
		assertListed(t, m, "   three", "   two", ">  one")
		assertSelected(t, press(m, keyS), "  one")
	})

	t.Run("open and close start following", func(t *testing.T) {
		for _, key := range []tea.KeyPressMsg{keyRight, keyLeft, keyEnter} {
			m, next := reads(t, 30, before, after)
			assertListed(t, next(press(m, key)), "   three", "   two", ">  one")
		}
	})

	t.Run("a moved selection follows its process", func(t *testing.T) {
		m, next := reads(t, 30,
			processes(worker(1, 300*mb), worker(2, 200*mb)),
			processes(worker(1, 100*mb), worker(2, 200*mb)),
		)
		m = press(m, keyRight, keyJ)
		assertSelected(t, m, "    ├ /w1")
		assertListed(t, next(m), " ▾ worker  2", "     ├ /w2", ">    └ /w1")
	})

	t.Run("a reused pid is another process", func(t *testing.T) {
		reused := worker(1, 100*mb)
		reused.ID.Start++
		m, next := reads(t, 30,
			processes(worker(1, 300*mb), worker(2, 200*mb)),
			processes(reused, worker(2, 200*mb)),
		)
		m = press(m, keyRight, keyJ)
		assertSelected(t, next(m), "    ├ /w2")
	})

	t.Run("a gone item keeps the position and following", func(t *testing.T) {
		m, next := reads(t, 30,
			before,
			processes(program(1, "one", 300*mb), program(3, "three", 100*mb)),
			processes(program(1, "one", 100*mb), program(3, "three", 300*mb)),
		)
		m = next(press(m, keyJ))
		assertListed(t, m, "   one", ">  three")
		assertListed(t, next(m), ">  three", "   one")
	})

	t.Run("a gone last item selects the new last line", func(t *testing.T) {
		m, next := reads(t, 30, before, processes(program(1, "one", 300*mb), program(2, "two", 200*mb)))
		assertListed(t, next(press(m, keyEnd)), "   one", ">  two")
	})

	t.Run("a gone item never chosen leaves the selection on top", func(t *testing.T) {
		m, next := reads(t, 30, before,
			processes(program(2, "two", 200*mb), program(3, "three", 100*mb)),
			processes(program(2, "two", 200*mb), program(3, "three", 300*mb)),
		)
		assertListed(t, next(next(m)), ">  three", "   two")
	})

	t.Run("a followed process stays visible above N more", func(t *testing.T) {
		crowd := func(first uint64) Snapshot {
			procs := []Process{worker(1, first)}
			for pid := 2; pid <= 7; pid++ {
				procs = append(procs, worker(pid, uint64(10-pid)*100*mb))
			}
			return processes(procs...)
		}
		m, next := reads(t, 40, crowd(900*mb), crowd(mb))
		m = next(press(m, keyRight, keyJ))
		assertListed(t, m,
			" ▾ worker  7",
			"     ├ /w2", "     ├ /w3", "     ├ /w4", "     ├ /w5", "     ├ /w6",
			">    ├ /w1",
			"     └ 1 more · 300 MB",
		)
		assertListed(t, press(m, keyJ),
			" ▾ worker  7",
			"     ├ /w2", "     ├ /w3", "     ├ /w4", "     ├ /w5", "     ├ /w6",
			">    └ 2 more · 301 MB",
		)
		assertSelected(t, press(m, keyK), "    ├ /w6")
	})

	t.Run("each movement key freezes for 5 seconds after the last one", func(t *testing.T) {
		keys := map[string]tea.KeyPressMsg{
			"up": keyUp, "down": keyDown, "j": keyJ, "k": keyK, "g": keyG, "G": keyEnd,
		}
		for name, key := range keys {
			t.Run(name, func(t *testing.T) {
				alpha := fakeRead{snap: processes(program(1, "alpha", gb))}
				beta := fakeRead{snap: processes(program(2, "beta", gb))}
				s := started(t, alpha, alpha, beta, beta)
				// A read is in flight as the person moves.
				s.startsAfter(2 * time.Second)
				s.send(key)
				s.finish()
				assertListed(t, s.m, ">  alpha")
				s.advance(4 * time.Second)
				s.send(key)
				// The first freeze would have ended during this wait.
				s.startsAfter(5 * time.Second)
				s.finish()
				assertListed(t, s.m, ">  beta")
			})
		}
	})

	t.Run("a short screen scrolls to the selection", func(t *testing.T) {
		var procs []Process
		for i := 1; i <= 6; i++ {
			procs = append(procs, program(i, fmt.Sprintf("p%d", i), uint64(10-i)*100*mb))
		}
		// 14 lines leave six for the list, between the heading and the last line.
		m, _ := reads(t, 14, processes(procs...))
		for _, step := range []struct {
			keys []tea.KeyPressMsg
			want []string
		}{
			{nil, []string{">  p1", "   p2", "   p3", " ↓ 3 more"}},
			{[]tea.KeyPressMsg{keyJ, keyJ}, []string{"   p1", "   p2", ">  p3", " ↓ 3 more"}},
			{[]tea.KeyPressMsg{keyJ}, []string{"   p2", "   p3", ">  p4", " ↓ 2 more"}},
			{[]tea.KeyPressMsg{keyEnd}, []string{"   p4", "   p5", ">  p6"}},
			{[]tea.KeyPressMsg{keyK, keyK}, []string{">  p4", "   p5", "   p6"}},
			{[]tea.KeyPressMsg{keyK}, []string{">  p3", "   p4", "   p5", " ↓ 1 more"}},
			{[]tea.KeyPressMsg{keyG}, []string{">  p1", "   p2", "   p3", " ↓ 3 more"}},
		} {
			m = press(m, step.keys...)
			assertListed(t, m, step.want...)
			if got := len(screenLines(m)); got > 13 {
				t.Errorf("screen has %d lines, want the last one free", got)
			}
		}
		marker := dimStyle.Render("    ↓ 3 more")
		if content := m.View().Content; !strings.Contains(content, marker) {
			t.Errorf("missing %q in %q", marker, content)
		}
	})
}
