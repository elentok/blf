package top

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// treeModel is a model on the tree view after one read of a 12-core, 24 GB Mac.
func treeModel(t *testing.T, width int, procs ...Process) Model {
	t.Helper()
	snap := headerData(0, 0)
	snap.Processes = procs
	m, _ := newTestModel(width, 40, fakeRead{snap: snap})
	m.cfg.Home = testHome
	return press(deliverRead(t, m), keyTab)
}

// treeModelWithCPU is treeModel after a second read, one second later, in which
// each process has used the given cores.
func treeModelWithCPU(t *testing.T, cores map[int]float64, procs ...Process) Model {
	t.Helper()
	first, second := headerData(0, 0), headerData(1, 1)
	first.Processes = procs
	for _, p := range procs {
		p.CPUTime += time.Duration(cores[p.ID.PID] * float64(time.Second))
		second.Processes = append(second.Processes, p)
	}
	m, clock := newTestModel(96, 40, fakeRead{snap: first}, fakeRead{snap: second})
	m.cfg.Home = testHome
	m = press(deliverRead(t, m), keyTab)
	clock.Advance(time.Second)
	return deliverRead(t, m)
}

// treeNumbers are the name, memory and cores of each list line.
func treeNumbers(m Model) []string {
	var out []string
	for i, line := range body(screenLines(m))[listStart:] {
		runes := []rune(line)
		out = append(out, strings.Join([]string{
			nameColumns(m)[i],
			strings.TrimSpace(string(runes[58:68])),
			strings.TrimSpace(string(runes[86:94])),
		}, " | "))
	}
	return out
}

func assertNumbers(t *testing.T, m Model, want ...string) {
	t.Helper()
	if got := treeNumbers(m); !slices.Equal(got, want) {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// assertMarked checks the name column of the line with the selection marker.
func assertMarked(t *testing.T, m Model, want string) {
	t.Helper()
	for _, line := range screenLines(m) {
		if strings.Contains(line, "▌") {
			if got := strings.TrimRight(string([]rune(line)[4:58]), " "); got != want {
				t.Errorf("selected %q, want %q", got, want)
			}
			return
		}
	}
	t.Errorf("no selected line, want %q", want)
}

func resize(m Model, width, height int) Model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return next.(Model)
}

// chain is fish → zsh → go → two compile processes.
func chain() []Process {
	return []Process{
		child(mine(10, "/bin/fish"), 1, 10*mb),
		child(mine(11, "/bin/zsh"), 10, 20*mb),
		child(mine(12, "/opt/bin/go"), 11, 30*mb),
		child(mine(13, "/opt/bin/compile"), 12, 50*mb),
		child(mine(14, "/opt/bin/compile"), 12, 40*mb),
	}
}

var openChain = []string{
	"▾ fish  own 10 MB",
	"└  ▾ zsh  own 20 MB",
	"   └  ▾ go  own 30 MB",
	"      ├    compile",
	"      └    compile",
}

func TestTree(t *testing.T) {
	t.Run("tab switches views", func(t *testing.T) {
		m := treeModel(t, 96,
			child(mine(10, "/bin/fish"), 1, 100*mb),
			child(mine(11, "/opt/bin/tool"), 10, 20*mb),
			child(mine(20, "/opt/bin/other"), 1, 60*mb),
		)
		lines := screenLines(m)
		if got := strings.Fields(lines[4]); !slices.Equal(got, []string{"Grouped", "Tree", "sorted", "by", "impact"}) {
			t.Errorf("view line %q", lines[4])
		}
		content := m.View().Content
		for _, want := range []string{dimStyle.Render("Grouped"), activeViewStyle.Render("Tree")} {
			if !strings.Contains(content, want) {
				t.Errorf("view line lacks %q", want)
			}
		}
		if got := strings.Fields(lines[listStart-1]); !slices.Equal(got, []string{"PROCESS", "MEMORY", "CORES"}) {
			t.Errorf("heading %q", lines[listStart-1])
		}
		assertList(t, m,
			listLine("▌ ", "▸ fish  own 100 MB", "120 MB", 16, "…"),
			listLine("  ", "  other", "60 MB", 8, "…"),
		)
		m = press(m, keyTab)
		if !strings.Contains(m.View().Content, activeViewStyle.Render("Grouped")) {
			t.Error("tab did not go back to the grouped view")
		}
		if got := strings.Fields(screenLines(m)[listStart-1])[0]; got != "APP" {
			t.Errorf("heading starts with %q", got)
		}
	})

	t.Run("each view keeps its selection and open lines", func(t *testing.T) {
		m := treeModel(t, 96, chain()...)
		m = press(m, keyRight, keyDown)
		m = press(m, keyTab)
		assertNames(t, m, "▸ compile  2  under fish", "  go  under fish", "  zsh  under fish", "  fish")
		assertNames(t, press(m, keyDown, keyTab), "▾ fish  own 10 MB", "└  ▾ zsh  own 20 MB", "   └  ▸ go  own 30 MB")
		assertMarked(t, press(m, keyDown, keyTab), "└  ▾ zsh  own 20 MB")
		if got := press(m, keyDown, keyTab, keyTab); got.selected != 1 {
			t.Errorf("grouped selection %d, want 1", got.selected)
		}
	})

	t.Run("a tree view ignores the search keys", func(t *testing.T) {
		m := treeModel(t, 96, chain()...)
		m = press(m, keyTab, keySlash)
		for _, r := range "zsh" {
			m = press(m, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		m = press(m, keyEnter, keyTab)
		assertNames(t, m, "▸ fish  own 10 MB")
		if got := screenLines(m); strings.TrimRight(got[len(got)-1], " ") != helpLine {
			t.Errorf("bottom line %q", got[len(got)-1])
		}
		m = press(m, keySlash, keyEsc)
		if m.search.typing || m.search.text != "zsh" {
			t.Errorf("search typing %v, text %q", m.search.typing, m.search.text)
		}
	})

	t.Run("top-level lines", func(t *testing.T) {
		m := treeModel(t, 96,
			child(system(1, "/sbin/launchd"), 0, 90*mb),
			child(system(0, "/kernel_task"), 0, 80*mb),
			child(mine(10, "/opt/bin/under"), 1, 70*mb),
			child(mine(20, "/opt/bin/orphan"), 999, 60*mb),
			child(mine(30, "/opt/bin/self"), 30, 50*mb),
			child(mine(40, "/opt/bin/loopa"), 41, 40*mb),
			child(mine(41, "/opt/bin/loopb"), 40, 30*mb),
			child(mine(42, "/opt/bin/hanger"), 41, 20*mb),
		)
		assertNames(t, m,
			"  launchd  system",
			"  kernel_task  system",
			"  under",
			"  orphan",
			"▸ loopb  own 30 MB",
			"  self",
			"  loopa",
		)
		assertNames(t, press(m, keyEnd, keyUp, keyUp, keyRight),
			"  launchd  system",
			"  kernel_task  system",
			"  under",
			"  orphan",
			"▾ loopb  own 30 MB",
			"└    hanger",
			"  self",
			"  loopa",
		)
	})

	t.Run("totals", func(t *testing.T) {
		procs := []Process{
			child(mine(10, "/bin/fish"), 1, 100*mb),
			child(mine(11, "/opt/bin/mid"), 10, 20*mb),
			child(mine(12, "/opt/bin/leaf"), 11, 10*mb),
		}
		m := treeModelWithCPU(t, map[int]float64{10: 0.5, 11: 0.3, 12: 0.2}, procs...)
		assertNumbers(t, press(m, keyRight),
			"▾ fish  own 100 MB · 0.5 cores | 130 MB | 1.0",
			"└  ▾ mid  own 20 MB · 0.3 cores | 30 MB | 0.5",
			"   └    leaf | 10 MB | 0.2",
		)

		// A process new in the second read has no CPU number.
		first, second := headerData(0, 0), headerData(1, 1)
		first.Processes = procs[:1]
		second.Processes = procs[:2]
		m, clock := newTestModel(96, 40, fakeRead{snap: first}, fakeRead{snap: second})
		m = press(deliverRead(t, m), keyTab)
		clock.Advance(time.Second)
		m = press(deliverRead(t, m), keyRight)
		assertNumbers(t, m,
			"▾ fish  own 100 MB | 120 MB | ·",
			"└    mid | 20 MB | …",
		)
	})

	t.Run("a total without any known CPU", func(t *testing.T) {
		assertNumbers(t, treeModel(t, 96, chain()...), "▸ fish  own 10 MB | 150 MB | …")
	})

	t.Run("own note below the idle cores", func(t *testing.T) {
		m := treeModelWithCPU(t, map[int]float64{10: 0.04, 11: 1}, chain()[:2]...)
		assertNames(t, m, "▸ fish  own 10 MB")
		m = treeModelWithCPU(t, map[int]float64{10: 0.05}, chain()[:2]...)
		assertNames(t, m, "▸ fish  own 10 MB · 0.1 cores")
	})

	t.Run("names and notes", func(t *testing.T) {
		shell := mine(10, "/bin/fish", "-fish")
		shell.Cwd = testHome + "/dev"
		script := mine(11, "/opt/bin/node", "node", testHome+"/dev/server.js", "--port", "80")
		script.Cwd = "/tmp"
		one := mine(20, "/Applications/Dup.app/Contents/MacOS/dup", "dup", "--x")
		one.Cwd = "/"
		two := mine(21, testHome+"/Apps/Dup.app/Contents/MacOS/dup")
		daemon := system(30, "/usr/libexec/python3")
		daemon.Command = "/usr/libexec/python3 /opt/watch.py"
		m := treeModel(t, 96,
			child(shell, 1, 90*mb),
			child(script, 10, 80*mb),
			child(one, 1, 40*mb),
			child(two, 1, 30*mb),
			child(daemon, 1, 20*mb),
		)
		m = press(m, keyRight)
		assertNames(t, m,
			"▾ fish  ~/dev  own 90 MB",
			"└    dev  /tmp  ~/dev/server.js --port 80",
			"  dup  /Applications  /  --x",
			"  dup  ~/Apps",
			"  python3  system",
		)
		content := press(m, keyEnd).View().Content
		if !strings.Contains(content, boldStyle.Render("fish")) {
			t.Error("a parent name is not bold")
		}
		if !strings.Contains(content, textStyle.Render("dup")) {
			t.Error("a leaf name is bold")
		}
		for _, want := range []string{dimStyle.Render("  ~/dev"), subStyle.Render("  own 90 MB"), guideStyle.Render("└  ")} {
			if !strings.Contains(content, want) {
				t.Errorf("screen lacks %q", ansi.Strip(want))
			}
		}
	})

	t.Run("short of room", func(t *testing.T) {
		shell := mine(10, "/opt/bin/longprogramname")
		shell.Cwd = "/some/working/folder"
		procs := []Process{child(shell, 1, 10*mb), child(mine(11, "/opt/bin/kid"), 10, 10*mb)}
		cores := map[int]float64{10: 0.4}
		tests := []struct {
			width int
			want  string // the name column
		}{
			{96, "▸ longprogramname  /some/worki…  own 10 MB · 0.4 cores"},
			{82, "▸ longprogramname  own 10 MB · 0.4 cores"},
			{81, "▸ longprogramname  /some/wo…  own 10 MB"},
			{70, "▸ longprogramname  own 10 MB"},
			{64, "▸ longprog…  own 10 MB"},
		}
		for _, test := range tests {
			m := resize(treeModelWithCPU(t, cores, procs...), test.width, 40)
			line := []rune(screenLines(m)[listStart])
			if got := strings.TrimRight(string(line[4:4+nameWidth(test.width)]), " "); got != test.want {
				t.Errorf("width %d: %q, want %q", test.width, got, test.want)
			}
		}
	})

	t.Run("chain opens in one step", func(t *testing.T) {
		m := treeModel(t, 96, chain()...)
		m = press(m, keyRight)
		assertNames(t, m, "▾ fish  own 10 MB", "└  ▾ zsh  own 20 MB", "   └  ▸ go  own 30 MB")
		m = press(m, keyEnd, keyL)
		assertNames(t, m, openChain...)

		m = press(m, keyG, keyH)
		assertNames(t, m, "▸ fish  own 10 MB")
		m = press(m, keyEnter)
		assertNames(t, m, openChain...)
		assertNames(t, press(m, keyRight), openChain...)
		assertNames(t, press(m, keyEnter), "▸ fish  own 10 MB")
		assertNames(t, press(m, keyLeft), "▸ fish  own 10 MB")
	})

	t.Run("left goes to the parent", func(t *testing.T) {
		m := press(treeModel(t, 96, chain()...), keyRight, keyEnd, keyRight)
		leaf := press(m, keyEnd)
		assertNames(t, press(leaf, keyEnter), openChain...)
		assertMarked(t, press(leaf, keyEnter), "      └    compile")
		m = press(leaf, keyLeft)
		assertMarked(t, m, "   └  ▾ go  own 30 MB")
		m = press(m, keyH)
		assertMarked(t, m, "   └  ▸ go  own 30 MB")
		m = press(m, keyH)
		assertMarked(t, m, "└  ▾ zsh  own 20 MB")

		top := press(treeModel(t, 96, chain()...), keyLeft)
		assertMarked(t, top, "▸ fish  own 10 MB")
		if top.followed == nil {
			t.Error("left did not start following")
		}
		if got := press(treeModel(t, 96, chain()[0]), keyEnter); got.followed == nil {
			t.Error("enter did not start following")
		}
	})

	t.Run("open state follows the process", func(t *testing.T) {
		reused := chain()
		reused[0].ID.Start++
		first, same, other := headerData(0, 0), headerData(0, 0), headerData(0, 0)
		first.Processes, same.Processes, other.Processes = chain(), chain(), reused
		m, _ := newTestModel(96, 40, fakeRead{snap: first}, fakeRead{snap: same}, fakeRead{snap: other})
		m = press(deliverRead(t, m), keyTab, keyRight)
		m = deliverRead(t, m)
		if got := nameColumns(m); len(got) != 3 {
			t.Errorf("after the same read: %q", got)
		}
		assertNames(t, deliverRead(t, m), "▸ fish  own 10 MB")
	})

	t.Run("siblings are sorted by total", func(t *testing.T) {
		procs := []Process{
			child(mine(10, "/bin/root"), 1, 10*mb),
			child(mine(20, "/opt/bin/busy"), 10, 10*mb),
			child(mine(21, "/opt/bin/holder"), 10, 50*mb),
			child(mine(22, "/opt/bin/held"), 21, 500*mb),
			child(mine(23, "/opt/bin/middle"), 10, 100*mb),
			child(mine(32, "/opt/bin/tie"), 10, mb),
			child(mine(31, "/opt/bin/tie"), 10, mb),
			child(mine(33, "/opt/bin/also"), 10, mb),
			child(mine(40, "/opt/bin/kid"), 31, 0),
		}
		m := treeModelWithCPU(t, map[int]float64{20: 3, 22: 0.05, 23: 0.1}, procs...)
		m = press(m, keyRight)
		ties := []string{"├    also", "├  ▸ tie  own 1 MB", "└    tie"}
		assertOrder := func(m Model, first ...string) {
			t.Helper()
			assertNames(t, m, append(append([]string{"▾ root  own 10 MB"}, first...), ties...)...)
		}
		busy, holder, middle := "├    busy", "├  ▸ holder  own 50 MB", "├    middle"
		assertOrder(m, busy, holder, middle)

		followed := press(m, keyDown, keyDown)
		assertMarked(t, followed, holder)
		followed = press(followed, keyS) // CPU
		assertOrder(followed, busy, middle, holder)
		assertMarked(t, followed, holder)
		followed = press(followed, keyS) // memory
		assertOrder(followed, holder, middle, busy)
		assertMarked(t, followed, holder)

		if !strings.Contains(followed.View().Content, sortedStyle.Render("  MEMORY ▾")) {
			t.Error("the memory heading has no arrow")
		}
		if !strings.Contains(followed.View().Content, textStyle.Bold(true).Render("    100 MB")) {
			t.Error("the sorted numbers are not bold")
		}
	})

	t.Run("scroll and more below", func(t *testing.T) {
		var procs []Process
		for pid := 10; pid < 30; pid++ {
			procs = append(procs, child(mine(pid, "/opt/bin/tool"), 1, uint64(100-pid)*mb))
		}
		m := resize(treeModel(t, 96, procs...), 96, 16)
		lines := body(screenLines(m))
		if got := strings.TrimSpace(lines[len(lines)-1]); got != "↓ 13 more" {
			t.Errorf("last line %q", got)
		}
		m = press(m, keyEnd)
		if got := nameColumns(m); len(got) != 8 || m.top != 12 {
			t.Errorf("%d lines from %d", len(got), m.top)
		}
		if got := press(m, keyTab); got.top != 0 {
			t.Errorf("grouped scroll %d", got.top)
		}
		if got := press(m, keyTab, keyTab); got.top != 12 {
			t.Errorf("tree scroll %d", got.top)
		}
	})
}
