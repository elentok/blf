package top

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The colors are the mock's own, not the product constants, so that a changed
// constant fails here.
const (
	mockBase     = "#1e1e2e"
	mockSelected = "#313244" // also the track of a bar
	mockGuide    = "#45475a" // also the track on the selected line
	mockProcBar  = "#585b70"
	mockText     = "#cdd6f4"
	mockSub      = "#a6adc8"
	mockDim      = "#6c7086"
	mockLavender = "#b4befe"
	mockBlue     = "#89b4fa"
	mockGreen    = "#a6e3a1"
	mockYellow   = "#f9e2af"
	mockPeach    = "#fab387"
	mockRed      = "#f38ba8"
)

// span renders one mock segment: a text in a color.
func span(color, text string) string { return fg(color).Render(text) }

func boldSpan(color, text string) string { return fg(color).Bold(true).Render(text) }

func mockBar(color, track string, filled int) string {
	return span(color, cells(filled)) + span(track, cells(16-filled))
}

// halfBar is the bar of a number too small to fill one cell.
func halfBar() string { return span(mockLavender, "╸") + span(mockSelected, cells(15)) }

func blank(n int) string { return strings.Repeat(" ", n) }

// mockApp is an app or program of the grouped mock. memory is in MB, one number
// per process, and cores is what the first process uses.
type mockApp struct {
	path   string
	memory []uint64
	cores  float64
}

// split gives count processes the total, with the remainder on the first.
func split(total uint64, count int) []uint64 {
	each := total / uint64(count)
	out := slices.Repeat([]uint64{each}, count)
	out[0] += total - each*uint64(count)
	return out
}

// groupedModel has the names and numbers of the grouped mock, in memory order
// with the claude row open.
func groupedModel(t *testing.T) Model {
	t.Helper()
	// The mock names only the biggest ones. The rest are other processes of its
	// list, which add up to the app's total.
	claude := []struct {
		memory uint64
		cores  float64
		args   []string
	}{
		{647, 0.341, []string{"fix login test"}},
		{459, 0.012, []string{"blf top design"}},
		{438, 0, nil},
		{437, 0.004, []string{"gx queue"}},
		{397, 0, nil},
		{349, 0.001, nil},
		{319, 0, nil},
		{314, 0, nil},
		{307, 0, nil},
		{277, 0, nil},
		{242, 0, nil},
	}
	apps := []mockApp{
		{"/Applications/Safari.app/Contents/MacOS/Safari", split(1331, 9), 0.052},
		{"/opt/bin/mediaanalysisd", []uint64{1434}, 0.864},
		{"/Applications/Spotify.app/Contents/MacOS/Spotify", split(420, 5), 0.034},
		{"/Applications/kitty.app/Contents/MacOS/kitty", []uint64{382}, 0.068},
		{"/opt/bin/gx", split(340, 4), 0.126},
		{"/opt/bin/corespotlightd", []uint64{100}, 0.002},
		{"/opt/bin/loginwindow", []uint64{54}, 0},
		{"/opt/bin/UASharedPasteboard", []uint64{40}, 0},
	}

	// The ticks give the mock's busy share of the whole Mac.
	first, second := headerData(1000, 1000), headerData(1018, 1082)
	pid := 100
	add := func(path string, memory uint64, cores float64, args ...string) {
		pid++
		p := mine(pid, path, append([]string{path}, args...)...)
		p.PPID = 1
		first.Processes = append(first.Processes, listProc(p, memory*mb, 0))
		used := time.Duration(cores * float64(2*time.Second))
		second.Processes = append(second.Processes, listProc(p, memory*mb, used))
	}
	for _, p := range claude {
		add("/opt/bin/claude", p.memory, p.cores, p.args...)
	}
	for _, app := range apps {
		for i, memory := range app.memory {
			cores := 0.0
			if i == 0 {
				cores = app.cores
			}
			add(app.path, memory, cores)
		}
	}

	m := twoReads(t, first, second)
	m, _ = pressKey(m, keyS)
	m, _ = pressKey(m, keyS)
	m, _ = pressKey(m, keyRight)
	return m
}

// treeMockModel has the processes of the tree mock in the tree view, in memory
// order, with all parents closed.
func treeMockModel(t *testing.T) Model {
	t.Helper()
	// The ticks give the mock's busy share of the whole Mac.
	first, second := headerData(1000, 1000), headerData(1043, 1057)
	pid := 100
	// add appends a process under parent, with memory in MB, and returns its pid.
	add := func(parent int, p Proc, memory uint64, cores float64) int {
		pid++
		p.ID = Identity{PID: pid, Start: int64(pid)}
		p.PPID = parent
		first.Processes = append(first.Processes, listProc(p, memory*mb, 0))
		used := time.Duration(cores * float64(2*time.Second))
		second.Processes = append(second.Processes, listProc(p, memory*mb, used))
		return pid
	}
	run := func(parent int, memory uint64, cores float64, path string, args ...string) int {
		return add(parent, mine(0, path, append([]string{path}, args...)...), memory, cores)
	}
	shell := func(parent int, memory uint64, folder string) int {
		p := mine(0, "/bin/fish", "fish")
		// Notes are made on a read, before a test can set the home folder.
		p.Cwd = "~" + folder
		return add(parent, p, memory, 0)
	}

	kittyPID := run(1, 382, 0.2, kitty)
	dev := shell(kittyPID, 14, "/dev/blf")
	claude := run(dev, 647, 0.4, "/opt/bin/claude", "fix login test")
	zsh := run(claude, 6, 0, "/bin/zsh", "-c", "go test ./...")
	goTest := run(zsh, 210, 0.3, "/opt/bin/go", "test", "./...")
	run(goTest, 340, 0.9, "/opt/bin/compile", "internal/top")
	run(goTest, 290, 0.8, "/opt/bin/compile", "internal/launcher")
	run(claude, 310, 0.1, "/opt/bin/node", "vite")
	run(claude, 180, 0, "/opt/bin/gopls", "mcp")
	gxShell := shell(kittyPID, 12, "/dev/gx")
	run(gxShell, 459, 0.1, "/opt/bin/claude", "blf top design")
	notes := shell(kittyPID, 11, "/notes")
	run(notes, 96, 0, "/opt/bin/nvim", "todo.md")

	gx := run(1, 253, 0.2, "/opt/bin/gx", "server")
	for _, session := range []struct {
		memory uint64
		args   []string
	}{
		{437, []string{"gx queue"}},
		{397, []string{"resume 0f721e1e"}},
		{349, []string{"resume d0c6777d"}},
		{319, []string{"resume 05fd858f"}},
	} {
		run(gx, session.memory, 0, "/opt/bin/claude", session.args...)
	}

	run(1, 1434, 1.7, "/opt/bin/mediaanalysisd")
	run(1, 412, 0.1, "/opt/bin/Safari Web Content", "github.com")
	spotify := run(1, 165, 0.1, "/opt/bin/Spotify")
	for _, helper := range []string{"#1", "#2", "#3", "#4"} {
		run(spotify, 64, 0, "/opt/bin/Spotify Helper", helper)
	}
	run(1, 288, 0, "/opt/bin/Safari Web Content", "news.ycombinator.com")
	add(1, system(0, "/opt/bin/WindowServer"), 262, 0.3)
	run(1, 208, 0, "/opt/bin/Safari")
	run(1, 100, 0, "/opt/bin/corespotlightd")
	add(1, system(0, "/opt/bin/kernel_task"), 71, 0.2)
	run(1, 54, 0, "/opt/bin/loginwindow")
	run(1, 40, 0, "/opt/bin/UASharedPasteboard")

	return press(twoReads(t, first, second), keyTab, keyS, keyS)
}

// openBranches opens kitty, its first shell and claude, and then gx, and goes back
// to claude.
func openBranches(t *testing.T) Model {
	t.Helper()
	m := press(treeMockModel(t), keyRight, keyDown, keyRight, keyDown, keyRight)
	m = press(m, slices.Repeat([]tea.KeyPressMsg{keyDown}, 6)...)
	m = press(m, keyRight)
	return press(m, slices.Repeat([]tea.KeyPressMsg{keyUp}, 6)...)
}

// openLongChain opens the way down to the compile processes at 60 columns, and
// goes back to claude.
func openLongChain(t *testing.T) Model {
	t.Helper()
	m := press(treeMockModel(t), keyRight, keyDown, keyRight, keyDown, keyRight,
		keyDown, keyRight, keyDown, keyRight, keyUp, keyUp)
	return resize(m, 60, 30)
}

// writeFrame keeps the frame after the test, for a comparison with the mock.
func writeFrame(t *testing.T, name, frame string) {
	t.Helper()
	file, err := os.CreateTemp("", "blf-"+name+"-*.ansi")
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(frame + "\n")
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatalf("write %s: %v", file.Name(), err)
	}
	t.Logf("frame: %s", file.Name())
}

func TestMockStates(t *testing.T) {
	t.Run("top-grouped", func(t *testing.T) {
		frame := groupedModel(t).View().Content
		writeFrame(t, "top-grouped", frame)
		lines := strings.Split(frame, "\n")
		if len(lines) != 30 {
			t.Fatalf("lines = %d, want 30", len(lines))
		}
		check := func(part string, index int, want string) {
			t.Helper()
			if lines[index] != want {
				t.Errorf("%s, line %d:\n got %q\nwant %q", part, index, lines[index], want)
			}
		}

		headerCells := func(color string, filled int) string {
			return span(color, cells(filled)) + span(mockSelected, cells(18-filled))
		}
		check("header bars", 1, "  "+span(mockSub, "CPU ")+headerCells(mockBlue, 3)+"  "+
			boldSpan(mockText, "18% · 2.2 of 12 cores")+"    "+span(mockSub, "Memory ")+
			headerCells(mockLavender, 11)+"  "+boldSpan(mockText, "15.2")+span(mockSub, " / 24 GB"))
		check("swap and pressure", 2, "  "+span(mockDim, "swap 342 MB · pressure ")+span(mockGreen, "normal"))
		check("view line", 4, "  "+fg(mockLavender).Bold(true).Underline(true).Render("Grouped")+"   "+
			span(mockDim, "Tree")+blank(62)+span(mockDim, "sorted by memory")+"  ")
		check("column heading", 6, span(mockDim, "    APP"+blank(51))+boldSpan(mockLavender, "  MEMORY ▾")+
			span(mockDim, blank(18))+span(mockDim, "   CORES")+span(mockDim, "  "))

		// The open row is selected, so each of its parts has the background.
		on := func(color string) lipgloss.Style { return fg(color).Background(lipgloss.Color(mockSelected)) }
		fill := func(n int) string {
			return lipgloss.NewStyle().Background(lipgloss.Color(mockSelected)).Render(blank(n))
		}
		check("selected open row", 7, fill(2)+on(mockLavender).Render("▌ ")+on(mockSub).Render("▾ ")+
			on(mockText).Bold(true).Render("claude")+on(mockDim).Render("  11")+fill(42)+
			on(mockText).Bold(true).Render("    4.1 GB")+fill(2)+
			on(mockLavender).Render(cells(16))+
			on(mockYellow).Render("     0.4")+fill(2))

		dot := span(mockDim, "       ·")
		process := func(guide, text, memory string, cores string) string {
			return blank(8) + span(mockGuide, guide) + span(mockSub, text) + blank(48-ansi.StringWidth(text)) +
				span(mockSub, fmt.Sprintf("%10s", memory)) + "  " + mockBar(mockProcBar, mockSelected, 2) + cores + "  "
		}
		check("process line", 8, process("├ ", "fix login test", "647 MB", span(mockYellow, "     0.3")))
		check("process line", 9, process("├ ", "blf top design", "459 MB", dot))
		check("process line", 10, process("├ ", "claude", "438 MB", dot))
		check("process line", 11, process("├ ", "gx queue", "437 MB", dot))
		check("process line", 12, process("├ ", "claude", "397 MB", dot))
		check("N more line", 13, blank(8)+span(mockGuide, "└ ")+span(mockDim, "6 more · 1.8 GB")+blank(71))

		row := func(arrow, name, count, memory, bar, cores string) string {
			used := 2 + len(name) + len(count)
			if count != "" {
				count = span(mockDim, count)
			}
			return blank(4) + span(mockSub, arrow) + boldSpan(mockText, name) + count + blank(54-used) +
				boldSpan(mockText, fmt.Sprintf("%10s", memory)) + "  " + bar + cores + "  "
		}
		lavender := func(filled int) string { return mockBar(mockLavender, mockSelected, filled) }
		tenth := span(mockText, "     0.1")
		for i, want := range []string{
			row("  ", "mediaanalysisd", "", "1.4 GB", lavender(5), span(mockRed, "     0.9")),
			row("▸ ", "Safari", "  9", "1.3 GB", lavender(5), tenth),
			row("▸ ", "Spotify", "  5", "420 MB", lavender(2), dot),
			row("  ", "kitty", "", "382 MB", lavender(1), tenth),
			row("▸ ", "gx", "  4", "340 MB", lavender(1), tenth),
			row("  ", "corespotlightd", "", "100 MB", halfBar(), dot),
			row("  ", "loginwindow", "", "54 MB", halfBar(), dot),
		} {
			// A blank line comes before each of these rows.
			check("blank line between rows", 14+2*i, "")
			check("app row", 15+2*i, want)
		}
		check("more below", 28, span(mockDim, "    ↓ 1 more"))

		key := func(keys, text string) string {
			base := lipgloss.Color(mockBase)
			words := fg(mockSub).Background(base)
			return fg(mockLavender).Bold(true).Background(base).Render(keys) + words.Render(" ") + words.Render(text)
		}
		onBaseBlank := func(n int) string {
			return lipgloss.NewStyle().Background(lipgloss.Color(mockBase)).Render(blank(n))
		}
		help := onBaseBlank(1)
		for _, entry := range [][2]string{
			{"↑↓", "move"}, {"←→", "open"}, {"x", "quit"}, {"X", "force quit"}, {"/", "search"},
			{"s", "sort"}, {"tab", "view"}, {"q", "exit"},
		} {
			help += key(entry[0], entry[1]) + onBaseBlank(3)
		}
		help += key("?", "help")
		check("help line", 29, help+onBaseBlank(96-ansi.StringWidth(help)))
	})

	for name, build := range map[string]func(*testing.T) Model{
		"top-tree-closed":       treeMockModel,
		"top-tree-open":         openBranches,
		"top-tree-narrow-chain": openLongChain,
		"top-tree-quit": func(t *testing.T) Model {
			m, _ := pressKey(openBranches(t), keyX)
			return m
		},
	} {
		t.Run(name, func(t *testing.T) {
			writeFrame(t, name, build(t).View().Content)
		})
	}

	t.Run("top-grouped-quit", func(t *testing.T) {
		before := groupedModel(t)
		m, _ := pressKey(before, keyX)
		frame := m.View().Content
		writeFrame(t, "top-grouped-quit", frame)
		lines := strings.Split(frame, "\n")
		under := strings.Split(screenText(before), "\n")
		if len(lines) != 30 {
			t.Fatalf("lines = %d, want 30", len(lines))
		}

		// The box is centred, and its width includes the border.
		const top, bottom, left, right = 10, 19, 17, 17 + 62
		faded := func(text string) string { return fg(mockText).Faint(true).Render(text) }
		// beside is the part of a list line left of the box.
		beside := func(i int) string {
			part := ansi.Truncate(under[i], left, "")
			return part + blank(left-ansi.StringWidth(part))
		}
		boxEnd := func(i int) string {
			switch i {
			case top:
				return "╭" + strings.Repeat("─", 60) + "╮"
			case bottom:
				return "╰" + strings.Repeat("─", 60) + "╯"
			}
			return "│"
		}
		for i, line := range lines {
			if i < top || i > bottom {
				if want := faded(under[i]); line != want {
					t.Errorf("faded list, line %d:\n got %q\nwant %q", i, line, want)
				}
				continue
			}
			after := faded(ansi.TruncateLeft(under[i], right, ""))
			if !strings.HasPrefix(line, faded(beside(i))) || !strings.HasSuffix(line, span(mockRed, boxEnd(i))+after) {
				t.Errorf("faded list beside the box, line %d: %q", i, line)
			}
		}

		border := func(index int, want string) {
			t.Helper()
			if !strings.Contains(lines[index], faded(beside(index))+span(mockRed, want)) {
				t.Errorf("red box, line %d: %q, want %q in red", index, lines[index], want)
			}
		}
		border(top, boxEnd(top))
		border(bottom, boxEnd(bottom))

		button := func(text string) string {
			return fg(mockBase).Background(lipgloss.Color(mockRed)).Bold(true).Render(text)
		}
		for i, content := range []string{
			"",
			span(mockText, "Quit all of ") + boldSpan(mockPeach, "claude") + span(mockText, "?"),
			"",
			span(mockSub, "11 processes · frees about 4.1 GB"),
			span(mockYellow, "1 is busy right now: fix login test (0.3 cores)"),
			"",
			button(" y  quit all ") + "   " + boldSpan(mockLavender, "f") + span(mockSub, " force quit") + "   " +
				boldSpan(mockLavender, "esc") + span(mockSub, " cancel"),
			"",
		} {
			index := top + 1 + i
			side := span(mockRed, "│")
			want := side + blank(3) + content + blank(57-ansi.StringWidth(content)) + side
			if !strings.Contains(lines[index], want) {
				t.Errorf("box, line %d:\n got %q\nwant %q", index, lines[index], want)
			}
		}
	})
}
