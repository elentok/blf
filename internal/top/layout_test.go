package top

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const longName = "a-program-with-a-very-long-name-that-never-fits-a-narrow-name-column"

// layoutModel shows more rows than any tested height holds. The first one has a
// long name, an owner note and an open process line.
func layoutModel(t *testing.T, width, height int) Model {
	t.Helper()
	snap := headerData(100, 100)
	owner := mine(10, "/usr/local/bin/owner").Process
	child := mine(11, "/usr/local/bin/"+longName).Process
	child.PPID = 10
	kid := mine(12, "/usr/local/bin/kid").Process
	kid.PPID, kid.Memory = 10, 2*gb
	snap.Processes = []Process{owner, child, kid}
	for i := range 30 {
		snap.Processes = append(snap.Processes, mine(100+i, fmt.Sprintf("/usr/local/bin/tool%02d", i)).Process)
	}
	m, _ := newTestModel(width, height, fakeRead{snap: snap})
	return deliverRead(t, m)
}

// lineWith is the first screen line that has the text.
func lineWith(t *testing.T, m Model, text string) string {
	t.Helper()
	for _, line := range screenLines(m) {
		if strings.Contains(line, text) {
			return line
		}
	}
	t.Fatalf("no line with %q:\n%s", text, screenText(m))
	return ""
}

// lineName is the name column, at any width, of the first line that has the text.
func lineName(t *testing.T, m Model, text string) string {
	t.Helper()
	line := []rune(lineWith(t, m, text))
	return strings.TrimRight(string(line[4:4+nameWidth(m.width)]), " ")
}

func TestLayout(t *testing.T) {
	t.Run("narrow header", func(t *testing.T) {
		want := "  CPU " + cells(9) + "  …   Mem " + cells(9) + " 15.2/24 GB"
		if got := screenLines(layoutModel(t, 79, 30))[1]; got != want {
			t.Fatalf("bars at 79 = %q, want %q", got, want)
		}
		m := twoReads(t, headerData(1000, 1000), headerData(1043, 1057))
		want = "  CPU " + cells(9) + "  43%   Mem " + cells(9) + " 15.2/24 GB"
		if got := screenLines(resize(m, 50, 30))[1]; got != want {
			t.Fatalf("bars with a percent = %q, want %q", got, want)
		}
	})

	t.Run("wide header keeps its text at 80", func(t *testing.T) {
		m := twoReads(t, headerData(1000, 1000), headerData(1043, 1057))
		got := screenLines(resize(m, 80, 30))[1]
		for _, want := range []string{"43% · 5.2 of 12 cores", "Memory ", "15.2 / 24 GB"} {
			if !strings.Contains(got, want) {
				t.Fatalf("bars at 80 = %q, want %q", got, want)
			}
		}
		if w := ansi.StringWidth(got); w > 80 {
			t.Fatalf("bars at 80 are %d wide", w)
		}
	})

	t.Run("owner note and row bar go under 80", func(t *testing.T) {
		for _, tt := range []struct {
			width, name int
			narrow      bool
		}{{79, 79 - 24, true}, {80, 80 - 42, false}, {160, 160 - 42, false}} {
			m := press(layoutModel(t, tt.width, 30), keyRight)
			heading := lineWith(t, m, "APP")
			if got, want := strings.Index(heading, "MEMORY"), 4+tt.name+4; got != want {
				t.Errorf("width %d: MEMORY at %d, want %d", tt.width, got, want)
			}
			if got := strings.Contains(screenText(m), "under owner"); got == tt.narrow {
				t.Errorf("width %d: owner note shown = %v", tt.width, got)
			}
			row := screenLines(m)[slices.Index(screenLines(m), heading)+1]
			if got := strings.Contains(row, "━"); got == tt.narrow {
				t.Errorf("width %d: row bar shown = %v in %q", tt.width, got, row)
			}
		}
		if row := lineWith(t, layoutModel(t, 60, 30), "a-program"); !strings.Contains(row, "…") {
			t.Errorf("long name is not cut: %q", row)
		}
	})

	t.Run("blank lines between rows go under 30", func(t *testing.T) {
		for height, blank := range map[int]bool{29: false, 30: true} {
			lines := screenLines(layoutModel(t, 96, height))
			first := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "APP") }) + 1
			if got := lines[first+1] == ""; got != blank {
				t.Errorf("height %d: blank line between rows = %v", height, got)
			}
			if lines[0] != "" || !strings.Contains(lines[2], "swap") {
				t.Errorf("height %d: top lines = %q", height, lines[:3])
			}
		}
	})

	t.Run("swap and spacer lines go under 16", func(t *testing.T) {
		lines := screenLines(layoutModel(t, 96, 15))
		for i, want := range []string{"CPU", "Grouped", "APP"} {
			if !strings.Contains(lines[i], want) {
				t.Errorf("height 15: line %d = %q, want %q", i, lines[i], want)
			}
		}
		if text := strings.Join(lines, "\n"); strings.Contains(text, "swap") || slices.Contains(lines, "") {
			t.Errorf("height 15 has a swap or blank line:\n%s", text)
		}
		lines = screenLines(layoutModel(t, 96, 16))
		if lines[0] != "" || !strings.Contains(lines[2], "swap") || lines[3] != "" {
			t.Errorf("height 16: top lines = %q", lines[:4])
		}
	})

	t.Run("every size fits and scrolls", func(t *testing.T) {
		for _, width := range []int{50, 60, 79, 80, 96, 160} {
			for _, height := range []int{12, 15, 16, 29, 30} {
				for _, keys := range [][]tea.KeyPressMsg{{keyRight}, {keyTab}, {keyX}, {keyHelp}} {
					m := press(layoutModel(t, width, height), keys...)
					lines := screenLines(m)
					if len(lines) > height {
						t.Errorf("%dx%d %v: %d lines", width, height, keys, len(lines))
					}
					for _, line := range lines {
						if ansi.StringWidth(line) > width {
							t.Errorf("%dx%d %v: too wide %q", width, height, keys, line)
						}
					}
				}
				m := layoutModel(t, width, height)
				lineWith(t, m, "↓ ")
				m = press(m, keyEnd)
				if !strings.Contains(m.View().Content, "▌") {
					t.Errorf("%dx%d: the last row is not shown", width, height)
				}
			}
		}
	})

	t.Run("too small", func(t *testing.T) {
		for _, size := range [][2]int{{49, 30}, {96, 11}} {
			m := layoutModel(t, size[0], size[1])
			if got := screenText(m); got != "terminal too small" {
				t.Errorf("%v: screen = %q", size, got)
			}
		}
		for _, size := range [][2]int{{50, 30}, {96, 12}} {
			if got := screenText(layoutModel(t, size[0], size[1])); strings.Contains(got, "too small") {
				t.Errorf("%v: screen = %q", size, got)
			}
		}
	})

	states := map[string][]tea.KeyPressMsg{
		"list":   {keyEnd},
		"box":    {keyX},
		"help":   {keyHelp},
		"typing": {keySlash},
	}
	for name, keys := range states {
		t.Run("too small keeps the "+name, func(t *testing.T) {
			m := press(layoutModel(t, 96, 30), keys...)
			before := screenText(m)
			m = resize(m, 49, 11)
			for _, key := range []tea.KeyPressMsg{keyY, keyA, keyX, keySlash, keyHelp, keyTab, keyUp, keyEsc, keyEnter} {
				var cmd tea.Cmd
				if m, cmd = pressKey(m, key); cmd != nil {
					t.Fatalf("%s returned a command", key)
				}
			}
			next, _ := m.Update(tea.PasteMsg{Content: "pasted"})
			if got := screenText(resize(next.(Model), 96, 30)); got != before {
				t.Fatalf("after the resize back:\n%s\nwant:\n%s", got, before)
			}
			for _, key := range []tea.KeyPressMsg{keyQ, keyCtrlC} {
				_, cmd := pressKey(m, key)
				if cmd == nil || cmd() != tea.Quit() {
					t.Errorf("%s does not exit", key)
				}
			}
		})
	}

	t.Run("tree indent is 2 under 80", func(t *testing.T) {
		for width, want := range map[int][]string{
			79: {"▾ fish", "└ ▾ zsh", "  └ ▾ go", "    ├   compile", "    └   compile"},
			80: openChain,
		} {
			m := press(treeModel(t, width, chain()...), keyRight, keyEnd, keyRight, keyEnd)
			var got []string
			for _, line := range body(screenLines(m))[listStart:] {
				got = append(got, strings.TrimRight(string([]rune(line)[4:4+nameWidth(width)]), " "))
			}
			if !slices.Equal(got, want) {
				t.Errorf("width %d: names = %q, want %q", width, got, want)
			}
		}
	})

	t.Run("narrow tree shows the own note on the selected line only", func(t *testing.T) {
		m := press(treeModel(t, 79, chain()...), keyRight)
		assertNames(t, m, "▾ fish  own 10 MB", "└ ▾ zsh", "  └ ▸ go")
		assertNames(t, press(m, keyDown), "▾ fish", "└ ▾ zsh  own 20 MB", "  └ ▸ go")
	})

	t.Run("narrow tree line cuts the grey note first", func(t *testing.T) {
		shell := mine(10, "/opt/bin/longprogramname")
		shell.Cwd = "/some/working/folder"
		procs := []Process{child(shell, 1, 10*mb), child(mine(11, "/opt/bin/kid"), 10, 10*mb)}
		base := treeModelWithCPU(t, map[int]float64{10: 0.4}, procs...)
		for width, want := range map[int]string{
			70: "▸ longprogramname  /so…  own 10 MB · 0.4 cores",
			63: "▸ longprogramname  /some/wo…  own 10 MB",
			52: "▸ longprogramname  own 10 MB",
			50: "▸ longprogramname",
		} {
			if got := lineName(t, resize(base, width, 40), "longpro"); got != want {
				t.Errorf("width %d: %q, want %q", width, got, want)
			}
		}
	})

	t.Run("still running outlasts the name on a narrow screen", func(t *testing.T) {
		program := func(pid int) Proc { return mine(pid, "/opt/bin/"+longName) }
		stillRunning := func(m Model, procs []Process) Model {
			return readAfter(t, quitTree(m, keyX, keyY), stillRunningAfter, procs...)
		}

		single := []Process{child(program(10), 1, mb)}
		m := stillRunning(press(treeModel(t, 50, single...), keyTab), single)
		if got, want := lineName(t, m, "a-pr"), "  a-progra…  still running"; got != want {
			t.Errorf("grouped row: %q, want %q", got, want)
		}

		pair := []Process{child(program(10), 1, 2*mb), child(program(11), 10, mb)}
		m = press(stillRunning(press(treeModel(t, 50, pair...), keyTab), pair), keyRight)
		if got, want := lineName(t, m, "└ "), "    └ a-pr…  still running"; got != want {
			t.Errorf("process line: %q, want %q", got, want)
		}

		m = stillRunning(treeModel(t, 50, pair...), pair)
		if got, want := lineName(t, m, "a-pr"), "▸ a-progra…  still running"; got != want {
			t.Errorf("tree line: %q, want %q", got, want)
		}
	})

	t.Run("the tallest confirm box drops its padding to fit", func(t *testing.T) {
		// A branch of a same-named app with a busy process, above blf top.
		base := withSelf(treeModelWithCPU(t, map[int]float64{11: 0.5},
			child(mine(10, "/Applications/Foo.app/Contents/MacOS/Foo"), 1, 2*gb),
			child(mine(11, "/Applications/Foo.app/Contents/MacOS/other"), 10, gb),
			child(mine(12, "/opt/bin/blf"), 11, mb),
			child(mine(20, testHome+"/Applications/Foo.app/Contents/MacOS/Foo"), 1, mb),
		), 12)
		want := []string{
			"Force quit Foo?",
			"/Applications",
			"",
			" y   only this process        2.0 GB",
			" a   it and 1 under it        3.0 GB",
			"1 is busy right now: other (0.5 cores)",
			"This also closes blf top",
			"Unsaved work will be lost",
			"",
			"esc cancel",
		}
		assertBox(t, press(resize(base, 50, 12), keyForceX), want...)
		// From here the blank line between the choices fits, and then the padding.
		spaced := slices.Insert(slices.Clone(want), 4, "")
		assertBox(t, press(resize(base, 50, 13), keyForceX), spaced...)
		assertBox(t, press(resize(base, 50, 14), keyForceX), spaced...)
		padded := append(append([]string{""}, spaced...), "")
		assertBox(t, press(resize(base, 50, 15), keyForceX), padded...)
	})

	t.Run("a narrow row box keeps the folder and every key", func(t *testing.T) {
		base := openedList(t,
			listProc(mine(10, "/Applications/Foo.app/Contents/MacOS/Foo"), 2*gb, 0),
			listProc(mine(11, "/Applications/Foo.app/Contents/MacOS/other"), gb, 0),
			listProc(mine(20, testHome+"/Applications/Foo.app/Contents/MacOS/Foo"), mb, 0),
		)
		assertBox(t, press(resize(base, 50, 12), keyX),
			"",
			"Quit all of Foo?",
			"/Applications",
			"",
			"2 processes · frees about 3.0 GB",
			"",
			" y  quit all   f force quit  esc cancel",
			"",
		)
	})

	t.Run("help line drops entries from the end", func(t *testing.T) {
		all := []string{"↑↓ move", "←→ open", "x quit", "X force quit", "/ search", "s sort", "tab view", "q exit", "? help"}
		for _, tt := range []struct {
			width, kept int
			gap         string
		}{
			{160, 8, "   "},
			{80, 6, "   "},
			{79, 7, "  "},
			{50, 4, "  "},
		} {
			lines := screenLines(layoutModel(t, tt.width, 30))
			got := strings.TrimRight(lines[len(lines)-1], " ")
			want := " " + strings.Join(append(slices.Clone(all[:tt.kept]), "? help"), tt.gap)
			if got != want {
				t.Errorf("width %d: help line = %q, want %q", tt.width, got, want)
			}
		}
	})
}
