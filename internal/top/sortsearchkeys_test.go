package top

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
	for _, line := range body(screenLines(m))[listStart:] {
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

var (
	keySlash     = tea.KeyPressMsg{Code: '/', Text: "/"}
	keyHelp      = tea.KeyPressMsg{Code: '/', ShiftedCode: '?', Text: "?", Mod: tea.ModShift}
	keyEsc       = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyTab       = tea.KeyPressMsg{Code: tea.KeyTab}
	keyBackspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
	keyQ         = tea.KeyPressMsg{Code: 'q', Text: "q"}
	keyCtrlC     = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

const helpLine = " ↑↓ move   ←→ open   x quit   X force quit   / search   s sort   tab view   q exit   ? help"

// typed is the key presses that write a text.
func typed(text string) []tea.KeyPressMsg {
	var keys []tea.KeyPressMsg
	for _, r := range text {
		key := tea.KeyPressMsg{Code: r, Text: string(r)}
		if r == ' ' {
			key.Code = tea.KeySpace
		}
		keys = append(keys, key)
	}
	return keys
}

func search(m Model, text string) Model { return press(press(m, keySlash), typed(text)...) }

// bottomLine is the last line of a screen of the given height.
func bottomLine(t *testing.T, m Model) string {
	t.Helper()
	lines := screenLines(m)
	if len(lines) != m.height {
		t.Fatalf("screen has %d lines, want %d", len(lines), m.height)
	}
	return strings.TrimRight(lines[len(lines)-1], " ")
}

func assertBottom(t *testing.T, m Model, want string) {
	t.Helper()
	if got := bottomLine(t, m); got != want {
		t.Errorf("bottom line = %q, want %q", got, want)
	}
}

func assertExits(t *testing.T, m Model, key tea.KeyPressMsg) {
	t.Helper()
	_, cmd := pressKey(m, key)
	if cmd == nil {
		t.Fatalf("%s: no command, want exit", key)
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("%s does not exit", key)
	}
}

// crowded is a row of eight workers, seven of them in a /w folder, and one other
// program.
func crowded() Snapshot {
	var procs []Process
	for pid := 1; pid <= 7; pid++ {
		procs = append(procs, worker(pid, uint64(10-pid)*100*mb))
	}
	odd := worker(8, 100*mb)
	odd.Cwd = "/x"
	return processes(append(procs, odd, program(9, "other", mb))...)
}

// matching are the lines of a crowded row filtered to the /w folders.
var matching = []string{
	">▾ worker  8",
	"     ├ /w1", "     ├ /w2", "     ├ /w3", "     ├ /w4", "     ├ /w5", "     ├ /w6",
	"     └ /w7",
}

func searchMatches(t *testing.T) {
	app := mine(1, "/Applications/Editor.app/Contents/MacOS/Editor", "Editor")
	helper := mine(2, "/Applications/Editor.app/Contents/Frameworks/Helper",
		"/x/Editor Helper", "--port=4000")
	helper.Cwd = "/Users/me/src/Blue"
	script := mine(3, "/opt/bin/node", "node", "/Users/me/tools/serve.js", "--watch")
	daemon := system(4, "/usr/sbin/mdworker")
	daemon.Command = "/usr/sbin/mdworker -s Spotlight"
	snap := processes(
		listProc(app, 4*gb, 0), listProc(helper, 3*gb, 0),
		listProc(script, 2*gb, 0), listProc(daemon, gb, 0),
	)
	m, _ := newTestModel(96, 30, fakeRead{snap: snap})
	m.cfg.Home = "/Users/me"
	m = deliverRead(t, m)

	const (
		editor     = ">▾ Editor  2"
		helperLine = "     └ Editor Helper  ~/src/Blue  --port=4000"
		serve      = ">  serve"
	)
	both := []string{editor, "     ├ Editor  under", helperLine}
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"EDITOR", nil}, // the row name shows every process
		{"editor helper", []string{editor, helperLine}},
		{"src/blue", []string{editor, helperLine}},
		{"~/SRC", []string{editor, helperLine}},
		{"/users/me/src", []string{editor, helperLine}},
		{"PORT=4000", []string{editor, helperLine}},
		{"SERVE", []string{serve}},
		{"--watch", []string{serve}},
		{"~/tools", []string{serve}},
		{"/Users/me/tools", []string{serve}},
		{"spotLIGHT", []string{">  mdworker  system"}},
		{"-s spot", []string{">  mdworker  system"}},
		{"zzz", []string{">no matches"}},
	} {
		t.Run(tc.query, func(t *testing.T) {
			got := search(m, tc.query)
			switch {
			case tc.query == "EDITOR":
				if lines := listed(got); len(lines) != len(both) || lines[0] != editor {
					t.Errorf("list = %q, want the whole Editor row", lines)
				}
			case tc.query == "zzz":
				if lines := listed(got); len(lines) != 1 || strings.TrimSpace(lines[0]) != "no matches" {
					t.Errorf("list = %q, want no matches", lines)
				}
			default:
				assertListed(t, got, tc.want...)
			}
		})
	}
}

func searchRows(t *testing.T) {
	t.Run("a matching row opens with every match and keeps its totals", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		unfiltered := screenLines(m)
		got := search(m, "/w")
		assertListed(t, got, matching...)
		lines := screenLines(got)
		if !slices.Equal(lines[:listStart], unfiltered[:listStart]) {
			t.Errorf("header changed:\n%s", strings.Join(lines[:listStart], "\n"))
		}
		if want := strings.Replace(unfiltered[listStart], "▸", "▾", 1); lines[listStart] != want {
			t.Errorf("row = %q, want %q", lines[listStart], want)
		}
	})

	t.Run("the person can close a matching row and open it again", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		m = press(search(m, "/w"), keyEnter)
		for _, key := range []tea.KeyPressMsg{keyLeft, keyEnter} {
			assertListed(t, press(m, key), ">▸ worker  8")
		}
		closed := press(m, keyLeft)
		assertListed(t, press(closed, keyRight), matching...)
		assertListed(t, press(m, keyJ, keyLeft), ">▸ worker  8")
	})

	t.Run("clearing the search restores the open state", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		assertListed(t, press(search(m, "/w"), keyEsc), ">▸ worker  8", "   other")

		opened := press(m, keyRight)
		before := listed(opened)
		cleared := press(search(opened, "/w"), keyEnter, keyLeft, keyEsc)
		assertListed(t, cleared, before...)
	})

	t.Run("search does not start following", func(t *testing.T) {
		before := processes(program(1, "ant", 300*mb), program(2, "axe", 200*mb))
		after := processes(program(1, "ant", 100*mb), program(2, "axe", 200*mb))
		m, next := reads(t, 30, before, after)
		assertListed(t, next(press(search(m, "a"), keyEnter)), ">  axe", "   ant")
	})

	t.Run("a followed row the filter hides leaves the position", func(t *testing.T) {
		m, _ := reads(t, 30, processes(
			program(1, "ant", 300*mb), program(2, "bee", 200*mb), program(3, "bat", 100*mb),
		))
		m = search(press(m, keyJ), "a")
		assertListed(t, m, "   ant", ">  bat")
	})
}

func searchTyping(t *testing.T) {
	t.Run("command keys, backspace and paste go into the text", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		m = press(m, keySlash)
		for _, key := range typed("jkqsxX?gGhl ") {
			next, cmd := pressKey(m, key)
			if cmd != nil {
				t.Fatalf("%q ran a command", key.Text)
			}
			m = next
		}
		assertBottom(t, m, " / jkqsxX?gGhl ▏")
		m = press(m, keyBackspace, keyBackspace)
		assertBottom(t, m, " / jkqsxX?gGh▏")
		next, _ := m.Update(tea.PasteMsg{Content: "ü x\n"})
		m = press(next.(Model), keyBackspace)
		assertBottom(t, m, " / jkqsxX?gGhü ▏")
		for _, key := range []tea.KeyPressMsg{keyTab, keyLeft, keyRight} {
			assertBottom(t, press(m, key), " / jkqsxX?gGhü ▏")
		}
		prompt := lavenderStyle.Bold(true).Background(lipgloss.Color("#1e1e2e")).Render("/ ")
		if content := m.View().Content; !strings.Contains(content, prompt) {
			t.Errorf("missing prompt %q in %q", prompt, content)
		}
		assertExits(t, m, keyCtrlC)
	})

	t.Run("a long text keeps its end and the cursor", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		m = search(m, strings.Repeat("a", 100)+"end")
		if got := bottomLine(t, m); !strings.HasPrefix(got, " / …a") || !strings.HasSuffix(got, "aend▏") {
			t.Errorf("bottom line = %q", got)
		}
	})

	t.Run("up and down move and freeze", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		m = search(m, "/w")
		moved := press(m, keyDown)
		assertSelected(t, moved, "    ├ /w1")
		if !moved.frozen {
			t.Error("down did not freeze")
		}
		assertSelected(t, press(moved, keyUp), "▾ worker  8")
	})

	t.Run("enter keeps the filter and esc clears it", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		kept := press(search(m, "/w"), keyEnter)
		assertListed(t, kept, matching...)
		assertBottom(t, kept, " / /w   esc clear")
		again := press(kept, keySlash)
		assertBottom(t, again, " / /w▏")
		assertBottom(t, press(again, typed("7")...), " / /w7▏")
		for _, cleared := range []Model{press(kept, keyEsc), press(again, keyEsc)} {
			assertListed(t, cleared, ">▸ worker  8", "   other")
			assertBottom(t, cleared, helpLine)
		}
		empty := press(m, keySlash, keyEnter)
		assertBottom(t, empty, helpLine)
		assertListed(t, empty, ">▸ worker  8", "   other")
	})

	t.Run("a note waits for the end of typing and the newest shows", func(t *testing.T) {
		for name, end := range map[string]tea.KeyPressMsg{"enter": keyEnter, "esc": keyEsc} {
			t.Run(name, func(t *testing.T) {
				ok := fakeRead{snap: crowded()}
				s := started(t, ok, ok,
					fakeRead{err: errors.New("first")}, fakeRead{err: errors.New("second")})
				s.send(keySlash)
				s.send(typed("w")[0])
				for range 2 {
					s.readsAfter(2 * time.Second)
					assertBottom(t, s.m, " / w▏")
				}
				s.send(end)
				assertBottom(t, s.m, "Read failed: second")
				s.send(keyS)
				want := map[string]string{"enter": " / w   esc clear", "esc": helpLine}[name]
				assertBottom(t, s.m, want)
			})
		}
	})
}

// boxTexts are the entries of the help box as it shows them.
var boxTexts = []string{
	"↑ ↓ j k    move", "g G        top, bottom", "→ l        open",
	"← h        close or go to parent", "enter      open or close",
	"tab        switch view", "s          sort", "/          search",
	"esc        clear search", "x          quit", "X          force quit",
	"?          help", "q ctrl+c   exit",
}

func helpAndBox(t *testing.T) {
	t.Run("the help line spans the width", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		assertBottom(t, m, helpLine)
		base := lipgloss.Color("#1e1e2e")
		content := m.View().Content
		for _, want := range []string{
			fg("#b4befe").Bold(true).Background(base).Render("? "),
			fg("#a6adc8").Background(base).Render("help"),
		} {
			if want = strings.Replace(want, "? ", "?", 1); !strings.Contains(content, want) {
				t.Errorf("missing %q in %q", want, content)
			}
		}
		lines := screenLines(m)
		if got := lipgloss.Width(lines[len(lines)-1]); got != 96 {
			t.Errorf("help line is %d wide", got)
		}
	})

	t.Run("the box lists every key over the faded list", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		plain := screenLines(m)
		m = press(m, keyHelp)
		text := screenText(m)
		want := []string{"╭", "╯", "│ Keys "}
		for _, key := range boxTexts {
			want = append(want, "│ "+key+" ")
		}
		for _, want := range want {
			if !strings.Contains(text, want) {
				t.Errorf("missing %q in:\n%s", want, text)
			}
		}
		content := m.View().Content
		faint := textStyle.Faint(true).Render(plain[1])
		if !strings.Contains(content, faint) {
			t.Errorf("missing faint %q in %q", faint, content)
		}
		selected := lipgloss.NewStyle().Background(lipgloss.Color("#313244")).Render("x")
		if background, _, _ := strings.Cut(selected, "x"); strings.Contains(content, background) {
			t.Errorf("selection background behind the box: %q", content)
		}
		border := fg("#585b70").Render("│")
		if !strings.Contains(content, border) {
			t.Errorf("missing border %q", border)
		}
	})

	t.Run("a short screen shows every key in a closed box", func(t *testing.T) {
		for _, height := range []int{12, 15} {
			m, _ := reads(t, height, crowded())
			// The narrowest screen that shows the list.
			next, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: height})
			lines := screenLines(press(next.(Model), keyHelp))
			text := strings.Join(lines, "\n")
			want := append([]string{"╭", "╮", "╰", "╯", "│ Keys "}, boxTexts...)
			for _, want := range want {
				if !strings.Contains(text, want) {
					t.Errorf("height %d: missing %q in:\n%s", height, want, text)
				}
			}
			if len(lines) != height {
				t.Errorf("height %d: %d lines", height, len(lines))
			}
			for _, line := range lines {
				if lipgloss.Width(line) > 50 {
					t.Errorf("height %d: too wide: %q", height, line)
				}
			}
		}
	})

	t.Run("only its own keys act", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		box := press(m, keyHelp)
		for _, key := range []tea.KeyPressMsg{
			keyUp, keyDown, keyJ, keyK, keyG, keyEnd, keyS, keySlash, keyEnter, keyLeft,
			keyRight, keyTab,
		} {
			next, cmd := pressKey(box, key)
			if cmd != nil || next.frozen || next.View().Content != box.View().Content {
				t.Errorf("%s acted in the box", key)
			}
			assertListed(t, press(next, keyEsc), listed(m)...)
		}
		for _, key := range []tea.KeyPressMsg{keyHelp, keyEsc} {
			if got := press(box, key).View().Content; got != m.View().Content {
				t.Errorf("%s did not close the box", key)
			}
		}
		assertExits(t, box, keyQ)
		assertExits(t, box, keyCtrlC)
	})

	t.Run("esc in the box keeps the search", func(t *testing.T) {
		m, _ := reads(t, 30, crowded())
		m = press(search(m, "/w"), keyEnter, keyHelp, keyEsc)
		assertBottom(t, m, " / /w   esc clear")
	})

	t.Run("reads continue behind it", func(t *testing.T) {
		before := fakeRead{snap: processes(program(1, "alpha", gb))}
		after := fakeRead{snap: processes(program(2, "beta", gb))}
		s := started(t, before, before, after)
		s.send(keyHelp)
		s.readsAfter(2 * time.Second)
		if text := screenText(s.m); !strings.Contains(text, "Keys") {
			t.Errorf("box closed by a read:\n%s", text)
		}
		s.send(keyEsc)
		assertListed(t, s.m, ">  beta")
	})
}

func TestSortSearchKeys(t *testing.T) {
	t.Run("search matches", searchMatches)
	t.Run("searched rows", searchRows)
	t.Run("search typing", searchTyping)
	t.Run("help", helpAndBox)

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
		for i := 1; i <= 10; i++ {
			procs = append(procs, program(i, fmt.Sprintf("p%d", i), uint64(20-i)*100*mb))
		}
		// 16 lines leave eight for the list, between the heading and the last line.
		m, _ := reads(t, 16, processes(procs...))
		// listed is the rows from first to last, with one of them selected.
		listed := func(first, last, selected int, more ...string) []string {
			var lines []string
			for i := first; i <= last; i++ {
				mark := "   "
				if i == selected {
					mark = ">  "
				}
				lines = append(lines, fmt.Sprintf("%sp%d", mark, i))
			}
			return append(lines, more...)
		}
		for _, step := range []struct {
			keys []tea.KeyPressMsg
			want []string
		}{
			{nil, listed(1, 7, 1, " ↓ 3 more")},
			{[]tea.KeyPressMsg{keyJ, keyJ, keyJ, keyJ, keyJ, keyJ}, listed(1, 7, 7, " ↓ 3 more")},
			{[]tea.KeyPressMsg{keyJ}, listed(2, 8, 8, " ↓ 2 more")},
			{[]tea.KeyPressMsg{keyEnd}, listed(3, 10, 10)},
			{[]tea.KeyPressMsg{keyK, keyK, keyK, keyK, keyK, keyK, keyK}, listed(3, 10, 3)},
			{[]tea.KeyPressMsg{keyK}, listed(2, 8, 2, " ↓ 2 more")},
			{[]tea.KeyPressMsg{keyG}, listed(1, 7, 1, " ↓ 3 more")},
		} {
			m = press(m, step.keys...)
			assertListed(t, m, step.want...)
			if got := len(body(screenLines(m))); got > 15 {
				t.Errorf("screen has %d lines, want the last one free", got)
			}
		}
		marker := dimStyle.Render("    ↓ 3 more")
		if content := m.View().Content; !strings.Contains(content, marker) {
			t.Errorf("missing %q in %q", marker, content)
		}
	})
}
