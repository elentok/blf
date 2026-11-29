package top

import (
	"fmt"
	"os"
	"slices"
	"strconv"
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

// mockTreeLine is one list line of the tree mock. A line with an arrow is a
// parent. filled is the cells of the memory bar, and 0 is the half cell.
type mockTreeLine struct {
	guide, arrow, name, note, own, memory string
	filled                                int
	cores                                 string
}

// render draws the line with a name column of nameWidth cells. A narrow line has
// no memory bar.
func (l mockTreeLine) render(t *testing.T, nameWidth int, narrow, selected bool) string {
	t.Helper()
	on := func(color string) lipgloss.Style {
		if selected {
			return fg(color).Background(lipgloss.Color(mockSelected))
		}
		return fg(color)
	}
	fill := func(n int) string {
		switch {
		case n == 0:
			return ""
		case selected:
			return lipgloss.NewStyle().Background(lipgloss.Color(mockSelected)).Render(blank(n))
		}
		return blank(n)
	}

	line := fill(4)
	if selected {
		line = fill(2) + on(mockLavender).Render("▌ ")
	}
	if l.guide != "" {
		line += on(mockGuide).Render(l.guide)
	}
	arrow, parent := l.arrow, l.arrow != ""
	if !parent {
		arrow = "  "
	}
	line += on(mockSub).Render(arrow) + on(mockText).Bold(parent).Render(l.name)
	used := ansi.StringWidth(l.guide + arrow + l.name)
	for _, note := range []struct{ color, text string }{{mockDim, l.note}, {mockSub, l.own}} {
		if note.text != "" {
			line += on(note.color).Render("  " + note.text)
			used += 2 + ansi.StringWidth(note.text)
		}
	}
	line += fill(nameWidth-used) + on(mockText).Bold(true).Render(fmt.Sprintf("%10s", l.memory))

	if !narrow {
		track := mockSelected
		if selected {
			track = mockGuide
		}
		filled, bar := l.filled, "━"
		if filled == 0 {
			filled, bar = 1, "╸"
		}
		line += fill(2) + on(mockLavender).Render(strings.Repeat(bar, filled))
		if filled < 16 {
			line += on(track).Render(cells(16 - filled))
		}
	}

	color := mockDim
	if l.cores != "·" {
		value, err := strconv.ParseFloat(l.cores, 64)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case value >= 0.7:
			color = mockRed
		case value >= 0.25:
			color = mockYellow
		default:
			color = mockText
		}
	}
	return line + on(color).Render(fmt.Sprintf("%8s", l.cores)) + fill(2)
}

// treeList renders the list lines of a tree state.
func treeList(t *testing.T, nameWidth int, narrow bool, selected int, lines []mockTreeLine) []string {
	t.Helper()
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.render(t, nameWidth, narrow, i == selected)
	}
	return out
}

// treeHead is the part of a tree frame above the list. The header differs between
// the two widths.
func treeHead(width int) []string {
	narrow := width < 80
	bar := func(color string, filled, size int) string {
		return span(color, cells(filled)) + span(mockSelected, cells(size-filled))
	}
	header := "  " + span(mockSub, "CPU ") + bar(mockBlue, 8, 18) + "  " +
		boldSpan(mockText, "43% · 5.2 of 12 cores") + "    " + span(mockSub, "Memory ") +
		bar(mockLavender, 11, 18) + "  " + boldSpan(mockText, "15.2") + span(mockSub, " / 24 GB")
	nameWidth, barWidth := 54, 18
	if narrow {
		header = "  " + span(mockSub, "CPU ") + bar(mockBlue, 4, 9) + "  " + boldSpan(mockText, "43%") +
			"   " + span(mockSub, "Mem ") + bar(mockLavender, 6, 9) + " " + boldSpan(mockText, "15.2") +
			span(mockSub, "/24 GB")
		nameWidth, barWidth = 36, 0
	}
	return []string{
		"",
		header,
		"  " + span(mockDim, "swap 342 MB · pressure ") + span(mockGreen, "normal"),
		"",
		"  " + span(mockDim, "Grouped") + "   " + fg(mockLavender).Bold(true).Underline(true).Render("Tree") +
			blank(width-34) + span(mockDim, "sorted by memory") + "  ",
		"",
		span(mockDim, "    PROCESS"+blank(nameWidth-7)) + boldSpan(mockLavender, "  MEMORY ▾") +
			span(mockDim, blank(barWidth)) + span(mockDim, "   CORES") + span(mockDim, "  "),
	}
}

// mockHelpLine is the styled help line of a screen of the given width.
func mockHelpLine(width, gap int, entries ...[2]string) string {
	base := lipgloss.Color(mockBase)
	onBase := func(n int) string { return lipgloss.NewStyle().Background(base).Render(blank(n)) }
	words := fg(mockSub).Background(base)
	line, used := onBase(1), 1
	for i, entry := range entries {
		if i > 0 {
			line += onBase(gap)
			used += gap
		}
		line += fg(mockLavender).Bold(true).Background(base).Render(entry[0]) + words.Render(" ") + words.Render(entry[1])
		used += ansi.StringWidth(entry[0] + " " + entry[1])
	}
	return line + onBase(width-used)
}

func wideHelpLine() string {
	return mockHelpLine(96, 3, [2]string{"↑↓", "move"}, [2]string{"←→", "open"}, [2]string{"x", "quit"},
		[2]string{"X", "force quit"}, [2]string{"/", "search"}, [2]string{"s", "sort"},
		[2]string{"tab", "view"}, [2]string{"q", "exit"}, [2]string{"?", "help"})
}

// assertFrame compares each line of a 30-line frame.
func assertFrame(t *testing.T, frame string, want []string) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	if len(lines) != 30 || len(want) != 30 {
		t.Fatalf("lines = %d, want %d, both 30", len(lines), len(want))
	}
	for i, line := range lines {
		if line != want[i] {
			t.Errorf("line %d:\n got %q\nwant %q", i, line, want[i])
		}
	}
}

// assertQuitBox checks the frame of m: the faded frame of before, and over it a
// red box with the content, which starts on line top.
func assertQuitBox(t *testing.T, before, m Model, top int, content []string) {
	t.Helper()
	lines := strings.Split(m.View().Content, "\n")
	under := strings.Split(screenText(before), "\n")
	if len(lines) != 30 {
		t.Fatalf("lines = %d, want 30", len(lines))
	}

	// The box is centred, and its width includes the border.
	const left, right = 17, 17 + 62
	bottom := top + len(content) + 1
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

	for _, index := range []int{top, bottom} {
		if want := boxEnd(index); !strings.Contains(lines[index], faded(beside(index))+span(mockRed, want)) {
			t.Errorf("red box, line %d: %q, want %q in red", index, lines[index], want)
		}
	}
	for i, text := range content {
		index := top + 1 + i
		side := span(mockRed, "│")
		want := side + blank(3) + text + blank(57-ansi.StringWidth(text)) + side
		if !strings.Contains(lines[index], want) {
			t.Errorf("box, line %d:\n got %q\nwant %q", index, lines[index], want)
		}
	}
}

// button is a red button of a confirm box.
func button(text string) string {
	return fg(mockBase).Background(lipgloss.Color(mockRed)).Bold(true).Render(text)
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

		check("help line", 29, wideHelpLine())
	})

	t.Run("top-tree-closed", func(t *testing.T) {
		frame := treeMockModel(t).View().Content
		writeFrame(t, "top-tree-closed", frame)

		want := append(treeHead(96), treeList(t, 54, false, 0, []mockTreeLine{
			{arrow: "▸ ", name: "kitty", own: "own 382 MB · 0.2 cores", memory: "2.9 GB", filled: 16, cores: "2.8"},
			{arrow: "▸ ", name: "gx", note: "server", own: "own 253 MB · 0.2 cores", memory: "1.7 GB", filled: 9, cores: "0.2"},
			{name: "mediaanalysisd", memory: "1.4 GB", filled: 8, cores: "1.7"},
			{arrow: "▸ ", name: "Spotify", own: "own 165 MB · 0.1 cores", memory: "421 MB", filled: 2, cores: "0.1"},
			{name: "Safari Web Content", note: "github.com", memory: "412 MB", filled: 2, cores: "0.1"},
			{name: "Safari Web Content", note: "news.ycombinator.com", memory: "288 MB", filled: 2, cores: "·"},
			{name: "WindowServer", note: "system", memory: "262 MB", filled: 1, cores: "0.3"},
			{name: "Safari", memory: "208 MB", filled: 1, cores: "·"},
			{name: "corespotlightd", memory: "100 MB", filled: 1, cores: "·"},
			{name: "kernel_task", note: "system", memory: "71 MB", cores: "0.2"},
			{name: "loginwindow", memory: "54 MB", cores: "·"},
			{name: "UASharedPasteboard", memory: "40 MB", cores: "·"},
		})...)
		// Every row fits, so no line says that more are below.
		want = append(want, make([]string, 29-len(want))...)
		assertFrame(t, frame, append(want, wideHelpLine()))
	})

	t.Run("top-tree-open", func(t *testing.T) {
		frame := openBranches(t).View().Content
		writeFrame(t, "top-tree-open", frame)

		want := append(treeHead(96), treeList(t, 54, false, 2, []mockTreeLine{
			{arrow: "▾ ", name: "kitty", own: "own 382 MB · 0.2 cores", memory: "2.9 GB", filled: 16, cores: "2.8"},
			{guide: "├  ", arrow: "▾ ", name: "fish", note: "~/dev/blf", own: "own 14 MB", memory: "2.0 GB", filled: 11, cores: "2.5"},
			{guide: "│  └  ", arrow: "▾ ", name: "claude", note: "fix login test", own: "own 647 MB · 0.4 cores", memory: "1.9 GB", filled: 11, cores: "2.5"},
			{guide: "│     ├  ", arrow: "▸ ", name: "zsh", note: "-c go test ./...", own: "own 6 MB", memory: "846 MB", filled: 5, cores: "2.0"},
			{guide: "│     ├  ", name: "vite", note: "vite", memory: "310 MB", filled: 2, cores: "0.1"},
			{guide: "│     └  ", name: "gopls", note: "mcp", memory: "180 MB", filled: 1, cores: "·"},
			{guide: "├  ", arrow: "▸ ", name: "fish", note: "~/dev/gx", own: "own 12 MB", memory: "471 MB", filled: 3, cores: "0.1"},
			{guide: "└  ", arrow: "▸ ", name: "fish", note: "~/notes", own: "own 11 MB", memory: "107 MB", filled: 1, cores: "·"},
			{arrow: "▾ ", name: "gx", note: "server", own: "own 253 MB · 0.2 cores", memory: "1.7 GB", filled: 9, cores: "0.2"},
			{guide: "├  ", name: "claude", note: "gx queue", memory: "437 MB", filled: 2, cores: "·"},
			{guide: "├  ", name: "claude", note: "resume 0f721e1e", memory: "397 MB", filled: 2, cores: "·"},
			{guide: "├  ", name: "claude", note: "resume d0c6777d", memory: "349 MB", filled: 2, cores: "·"},
			{guide: "└  ", name: "claude", note: "resume 05fd858f", memory: "319 MB", filled: 2, cores: "·"},
			{name: "mediaanalysisd", memory: "1.4 GB", filled: 8, cores: "1.7"},
			{arrow: "▸ ", name: "Spotify", own: "own 165 MB · 0.1 cores", memory: "421 MB", filled: 2, cores: "0.1"},
			{name: "Safari Web Content", note: "github.com", memory: "412 MB", filled: 2, cores: "0.1"},
			{name: "Safari Web Content", note: "news.ycombinator.com", memory: "288 MB", filled: 2, cores: "·"},
			{name: "WindowServer", note: "system", memory: "262 MB", filled: 1, cores: "0.3"},
			{name: "Safari", memory: "208 MB", filled: 1, cores: "·"},
			{name: "corespotlightd", memory: "100 MB", filled: 1, cores: "·"},
			{name: "kernel_task", note: "system", memory: "71 MB", cores: "0.2"},
		})...)
		assertFrame(t, frame, append(want, span(mockDim, "    ↓ 2 more"), wideHelpLine()))
	})

	t.Run("top-tree-narrow-chain", func(t *testing.T) {
		frame := openLongChain(t).View().Content
		writeFrame(t, "top-tree-narrow-chain", frame)

		want := append(treeHead(60), treeList(t, 36, true, 2, []mockTreeLine{
			{arrow: "▾ ", name: "kitty", memory: "2.9 GB", cores: "2.8"},
			{guide: "├ ", arrow: "▾ ", name: "fish", note: "~/dev/blf", memory: "2.0 GB", cores: "2.5"},
			{guide: "│ └ ", arrow: "▾ ", name: "claude", own: "own 647 MB · 0.4 cores", memory: "1.9 GB", cores: "2.5"},
			{guide: "│   ├ ", arrow: "▾ ", name: "zsh", note: "-c go test ./...", memory: "846 MB", cores: "2.0"},
			{guide: "│   │ └ ", arrow: "▾ ", name: "go", note: "test ./...", memory: "840 MB", cores: "2.0"},
			{guide: "│   │   ├ ", name: "compile", note: "internal/top", memory: "340 MB", cores: "0.9"},
			{guide: "│   │   └ ", name: "compile", note: "internal/launc…", memory: "290 MB", cores: "0.8"},
			{guide: "│   ├ ", name: "vite", note: "vite", memory: "310 MB", cores: "0.1"},
			{guide: "│   └ ", name: "gopls", note: "mcp", memory: "180 MB", cores: "·"},
			{guide: "├ ", arrow: "▸ ", name: "fish", note: "~/dev/gx", memory: "471 MB", cores: "0.1"},
			{guide: "└ ", arrow: "▸ ", name: "fish", note: "~/notes", memory: "107 MB", cores: "·"},
			{arrow: "▸ ", name: "gx", note: "server", memory: "1.7 GB", cores: "0.2"},
			{name: "mediaanalysisd", memory: "1.4 GB", cores: "1.7"},
			{arrow: "▸ ", name: "Spotify", memory: "421 MB", cores: "0.1"},
			{name: "Safari Web Content", note: "github.com", memory: "412 MB", cores: "0.1"},
			{name: "Safari Web Content", note: "news.ycombina…", memory: "288 MB", cores: "·"},
			{name: "WindowServer", note: "system", memory: "262 MB", cores: "0.3"},
			{name: "Safari", memory: "208 MB", cores: "·"},
			{name: "corespotlightd", memory: "100 MB", cores: "·"},
			{name: "kernel_task", note: "system", memory: "71 MB", cores: "0.2"},
			{name: "loginwindow", memory: "54 MB", cores: "·"},
			{name: "UASharedPasteboard", memory: "40 MB", cores: "·"},
		})...)
		assertFrame(t, frame, append(want, mockHelpLine(60, 2, [2]string{"↑↓", "move"}, [2]string{"←→", "open"},
			[2]string{"x", "quit"}, [2]string{"X", "force quit"}, [2]string{"/", "search"}, [2]string{"?", "help"})))
	})

	t.Run("top-tree-quit", func(t *testing.T) {
		before := openBranches(t)
		m, _ := pressKey(before, keyX)
		writeFrame(t, "top-tree-quit", m.View().Content)

		choice := func(key, label, memory string) string {
			return button(" "+key+" ") + span(mockText, fmt.Sprintf("%-25s", "  "+label)) +
				span(mockSub, fmt.Sprintf("%8s", memory))
		}
		assertQuitBox(t, before, m, 9, []string{
			"",
			span(mockText, "Quit ") + boldSpan(mockPeach, "claude  fix login test") + span(mockText, "?"),
			"",
			choice("y", "only this process", "647 MB"),
			"",
			choice("a", "it and 6 under it", "1.9 GB"),
			span(mockYellow, "4 are busy right now: internal/top (0.9 cores)"),
			"",
			boldSpan(mockLavender, "f") + span(mockSub, " force quit") + "   " +
				boldSpan(mockLavender, "esc") + span(mockSub, " cancel"),
			"",
		})
	})

	t.Run("top-grouped-quit", func(t *testing.T) {
		before := groupedModel(t)
		m, _ := pressKey(before, keyX)
		writeFrame(t, "top-grouped-quit", m.View().Content)

		assertQuitBox(t, before, m, 10, []string{
			"",
			span(mockText, "Quit all of ") + boldSpan(mockPeach, "claude") + span(mockText, "?"),
			"",
			span(mockSub, "11 processes · frees about 4.1 GB"),
			span(mockYellow, "1 is busy right now: fix login test (0.3 cores)"),
			"",
			button(" y  quit all ") + "   " + boldSpan(mockLavender, "f") + span(mockSub, " force quit") + "   " +
				boldSpan(mockLavender, "esc") + span(mockSub, " cancel"),
			"",
		})
	})
}
