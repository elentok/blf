package top

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func cells(n int) string { return strings.Repeat("━", n) }

// barsLine is the stripped bars row for the given labels.
func barsLine(cpuLabel, memory string) string {
	return "  CPU " + cells(18) + "  " + cpuLabel + "    Memory " + cells(18) + "  " + memory
}

func screenLines(m Model) []string { return strings.Split(screenText(m), "\n") }

// body drops the bottom line of a screen and the empty lines that fill it up.
func body(lines []string) []string {
	lines = lines[:len(lines)-1]
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// twoReads delivers two reads one interval apart.
func twoReads(t *testing.T, first, second Snapshot) Model {
	t.Helper()
	m, clock := newTestModel(96, 30, fakeRead{snap: first}, fakeRead{snap: second})
	m = deliverRead(t, m)
	clock.Advance(2 * time.Second)
	return deliverRead(t, m)
}

func TestHeaderBlankBeforeFirstRead(t *testing.T) {
	m, _ := newTestModel(96, 30)
	view := m.View()
	if view.Content != "" {
		t.Fatalf("content before first read = %q, want blank", view.Content)
	}
	if !view.AltScreen || view.MouseMode != tea.MouseModeNone {
		t.Fatalf("alt screen = %v, mouse = %v", view.AltScreen, view.MouseMode)
	}
}

func TestHeaderInitReadsOnce(t *testing.T) {
	m, clock := newTestModel(96, 30, fakeRead{snap: headerData(0, 0)})
	cmd := m.Init()
	if cmd == nil {
		t.Fatal("Init returned no command")
	}
	next, follow := m.Update(cmd())
	if follow != nil || len(clock.timers) != 1 {
		t.Fatalf("a read must only set the next timer, cmd = %v, timers = %d", follow, len(clock.timers))
	}
	if screenText(next.(Model)) == "" {
		t.Fatal("screen still blank after the read")
	}
}

func TestHeaderFirstRead(t *testing.T) {
	m, _ := newTestModel(96, 30, fakeRead{snap: headerData(100, 100)})
	m = deliverRead(t, m)

	want := []string{"", barsLine("…", "15.2 / 24 GB"), "  swap 342 MB · pressure normal", ""}
	got := screenLines(m)[:len(want)]
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("screen:\n%q\nwant:\n%q", got, want)
	}
	if !strings.Contains(m.View().Content, "CPU "+reset(subStyle)+bar(0, 18, blueStyle)) {
		t.Fatalf("CPU bar before the second sample is not empty: %q", m.View().Content)
	}
}

// reset is the sequence that closes a style, so a test can anchor on a label.
func reset(style interface{ Render(...string) string }) string {
	_, after, _ := strings.Cut(style.Render("x"), "x")
	return after
}

func TestHeaderCPU(t *testing.T) {
	tests := []struct {
		name       string
		busy, idle uint32 // delta over one interval
		label      string
		fraction   float64
		color      string
	}{
		{"blue", 43, 57, "43% · 5.2 of 12 cores", 0.43, colorBlue},
		{"below yellow", 594, 406, "59% · 7.1 of 12 cores", 0.594, colorBlue},
		{"yellow on the shown percent", 596, 404, "60% · 7.2 of 12 cores", 0.596, colorYellow},
		{"below red", 844, 156, "84% · 10.1 of 12 cores", 0.844, colorYellow},
		{"red on the shown percent", 846, 154, "85% · 10.2 of 12 cores", 0.846, colorRed},
		{"idle", 0, 100, "0% · 0.0 of 12 cores", 0, colorBlue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := twoReads(t, headerData(1000, 1000), headerData(1000+tt.busy, 1000+tt.idle))
			if got, want := screenLines(m)[1], barsLine(tt.label, "15.2 / 24 GB"); got != want {
				t.Fatalf("bars = %q, want %q", got, want)
			}
			if want := bar(tt.fraction, 18, fg(tt.color)); !strings.Contains(m.View().Content, want) {
				t.Fatalf("CPU bar missing %q in %q", want, m.View().Content)
			}
		})
	}
}

func TestHeaderCPUWrappedTicks(t *testing.T) {
	const top = ^uint32(0)
	m := twoReads(t, headerData(top-9, top-19), headerData(40, 30))
	// busy delta 50, idle delta 50
	if got := screenLines(m)[1]; !strings.Contains(got, "50% · 6.0 of 12 cores") {
		t.Fatalf("bars = %q", got)
	}
}

func process(pid int, start int64, cpu time.Duration) Process {
	return Process{ID: Identity{PID: pid, Start: start}, CPUTime: cpu}
}

func withProcesses(s Snapshot, procs ...Process) Snapshot {
	s.Processes = procs
	return s
}

func assertProcs(t *testing.T, m Model, want ...Proc) {
	t.Helper()
	if len(m.procs) != len(want) {
		t.Fatalf("procs = %+v, want %d", m.procs, len(want))
	}
	for i, w := range want {
		got := m.procs[i]
		if got.ID != w.ID || got.Cores != w.Cores || got.CPUKnown != w.CPUKnown {
			t.Errorf("proc %d = %+v cores %v known %v, want %+v cores %v known %v",
				i, got.ID, got.Cores, got.CPUKnown, w.ID, w.Cores, w.CPUKnown)
		}
	}
}

func proc(pid int, start int64, cores float64, known bool) Proc {
	return Proc{Process: Process{ID: Identity{PID: pid, Start: start}}, Cores: cores, CPUKnown: known}
}

func TestHeaderProcessCPU(t *testing.T) {
	first := withProcesses(headerData(0, 0),
		process(1, 10, time.Second),
		process(2, 20, 5*time.Second),
		process(3, 30, time.Second))
	second := withProcesses(headerData(1, 1),
		process(1, 10, 4*time.Second),
		process(2, 20, 4*time.Second), // went backwards
		process(3, 31, 9*time.Second)) // pid reused

	m, clock := newTestModel(96, 30, fakeRead{snap: first}, fakeRead{snap: second})
	m = deliverRead(t, m)
	assertProcs(t, m, proc(1, 10, 0, false), proc(2, 20, 0, false), proc(3, 30, 0, false))

	clock.Advance(2 * time.Second)
	m = deliverRead(t, m)
	assertProcs(t, m, proc(1, 10, 1.5, true), proc(2, 20, 0, true), proc(3, 31, 0, false))
}

func TestHeaderProcessEllipsis(t *testing.T) {
	snap := Snapshot{Processes: []Process{
		listProc(mine(1, "/opt/bin/sync"), 200*mb, 0),
		listProc(mine(2, "/opt/bin/sync"), 100*mb, 0),
	}}
	m, _ := newTestModel(96, 30, fakeRead{snap: snap})
	m, _ = pressKey(deliverRead(t, m), keyRight)

	assertList(t, m,
		listLine("▌ ", "▾ sync  2", "300 MB", 16, "…"),
		listLine("  ", "    ├ sync", "200 MB", 11, "…"),
		listLine("  ", "    └ sync", "100 MB", 5, "…"),
	)
	if want := dimStyle.Render("       …"); !strings.Contains(m.View().Content, want) {
		t.Errorf("unknown cores are not dim: %q", m.View().Content)
	}
}

func TestHeaderShortGapKeepsCPU(t *testing.T) {
	reads := []fakeRead{
		{snap: withProcesses(headerData(0, 0), process(1, 10, 0))},
		{snap: withProcesses(headerData(43, 57), process(1, 10, time.Second))},
		// 400ms later: new totals and a new process
		{snap: withProcesses(headerData(143, 57), process(1, 10, 3*time.Second), process(2, 20, time.Second))},
		// 2s after the second read: measured from the second read
		{snap: withProcesses(headerData(143, 157), process(1, 10, 5*time.Second), process(2, 20, 2*time.Second))},
	}
	reads[2].snap.Totals.MemoryUsed = ptr(20 * gb)
	m, clock := newTestModel(96, 30, reads...)
	m = deliverRead(t, m)
	clock.Advance(2 * time.Second)
	m = deliverRead(t, m)

	clock.Advance(400 * time.Millisecond)
	m = deliverRead(t, m)
	if got, want := screenLines(m)[1], barsLine("43% · 5.2 of 12 cores", "20.0 / 24 GB"); got != want {
		t.Fatalf("bars after short gap = %q, want %q", got, want)
	}
	assertProcs(t, m, proc(1, 10, 0.5, true), proc(2, 20, 0, false))

	clock.Advance(1600 * time.Millisecond)
	m = deliverRead(t, m)
	// ticks since the second read: busy 100, idle 100
	if got := screenLines(m)[1]; !strings.Contains(got, "50% · 6.0 of 12 cores") {
		t.Fatalf("bars = %q", got)
	}
	assertProcs(t, m, proc(1, 10, 2, true), proc(2, 20, 0, false))
}

func TestHeaderHalfSecondGapSamples(t *testing.T) {
	m, clock := newTestModel(96, 30,
		fakeRead{snap: headerData(0, 0)}, fakeRead{snap: headerData(43, 57)})
	m = deliverRead(t, m)
	clock.Advance(500 * time.Millisecond)
	m = deliverRead(t, m)
	if got := screenLines(m)[1]; !strings.Contains(got, "43% ·") {
		t.Fatalf("bars = %q", got)
	}
}

func TestHeaderFailedReadKeepsScreen(t *testing.T) {
	m, clock := newTestModel(96, 30,
		fakeRead{snap: headerData(0, 0)},
		fakeRead{snap: headerData(43, 57)},
		fakeRead{err: errors.New("no process list")})
	m = deliverRead(t, m)
	clock.Advance(2 * time.Second)
	m = deliverRead(t, m)
	// The bottom line is the last one, and the only one the note replaces.
	above := func(content string) string { return content[:strings.LastIndex(content, "\n")] }
	before := above(m.View().Content)
	clock.Advance(2 * time.Second)
	m = deliverRead(t, m)
	if got := above(m.View().Content); got != before {
		t.Fatalf("screen changed:\n%q\nwant:\n%q", got, before)
	}
	if got := screenLines(m); !strings.HasPrefix(got[len(got)-1], "Read failed: no process list") {
		t.Errorf("bottom line = %q, want the note", got[len(got)-1])
	}
}

func TestHeaderMemoryAndPressure(t *testing.T) {
	tests := []struct {
		name      string
		pressure  *Pressure
		word      string
		wordColor string
		barColor  string
	}{
		{"normal", ptr(Pressure(1)), "normal", colorGreen, colorLavender},
		{"warning", ptr(Pressure(2)), "warning", colorYellow, colorYellow},
		{"critical", ptr(Pressure(4)), "critical", colorRed, colorRed},
		{"missing", nil, "?", colorOverlay0, colorLavender},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := headerData(0, 0)
			snap.Totals.Pressure = tt.pressure
			m, _ := newTestModel(96, 30, fakeRead{snap: snap})
			m = deliverRead(t, m)
			if got, want := screenLines(m)[2], "  swap 342 MB · pressure "+tt.word; got != want {
				t.Fatalf("swap line = %q, want %q", got, want)
			}
			content := m.View().Content
			if want := fg(tt.wordColor).Render(tt.word); !strings.Contains(content, want) {
				t.Errorf("pressure word missing %q in %q", want, content)
			}
			if want := bar(15.2/24, 18, fg(tt.barColor)); !strings.Contains(content, want) {
				t.Errorf("memory bar missing %q in %q", want, content)
			}
		})
	}
}

func TestHeaderMissingTotals(t *testing.T) {
	tests := []struct {
		name  string
		unset func(*Totals)
		bars  string
		swap  string
	}{
		{name: "cpu", unset: func(t *Totals) { t.CPU = nil }, bars: barsLine("?", "15.2 / 24 GB")},
		{name: "memory total", unset: func(t *Totals) { t.MemoryTotal = nil }, bars: barsLine("…", "15.2 / ? GB")},
		{name: "memory used", unset: func(t *Totals) { t.MemoryUsed = nil }, bars: barsLine("…", "? / 24 GB")},
		{name: "swap", unset: func(t *Totals) { t.Swap = nil }, swap: "  swap ? · pressure normal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := headerData(0, 0)
			tt.unset(&snap.Totals)
			m, _ := newTestModel(96, 30, fakeRead{snap: snap})
			m = deliverRead(t, m)
			lines := screenLines(m)
			if tt.bars != "" && lines[1] != tt.bars {
				t.Errorf("bars = %q, want %q", lines[1], tt.bars)
			}
			if tt.swap != "" && lines[2] != tt.swap {
				t.Errorf("swap line = %q, want %q", lines[2], tt.swap)
			}
			if snap.Totals.MemoryTotal == nil || snap.Totals.MemoryUsed == nil {
				if want := bar(0, 18, lavenderStyle); !strings.Contains(m.View().Content, "Memory "+reset(subStyle)+want) {
					t.Errorf("memory bar is not empty: %q", m.View().Content)
				}
			}
		})
	}
}

func TestHeaderBar(t *testing.T) {
	color := fg(colorBlue)
	track := fg(colorSurface0)
	tests := []struct {
		name     string
		fraction float64
		want     string
	}{
		{"empty", 0, track.Render(cells(18))},
		{"tiny", 0.001, color.Render("╸") + track.Render(cells(17))},
		{"half", 0.5, color.Render(cells(9)) + track.Render(cells(9))},
		{"full", 1, color.Render(cells(18))},
		{"over", 1.5, color.Render(cells(18))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := bar(tt.fraction, 18, color); got != tt.want {
				t.Fatalf("bar = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHeaderFormatMemory(t *testing.T) {
	tests := map[uint64]string{
		0:             "0 MB",
		647 * mb:      "647 MB",
		999 * mb:      "999 MB",
		1000 * mb:     "1.0 GB",
		41 * gb / 10:  "4.1 GB",
		24 * gb:       "24.0 GB",
		342*mb + mb/4: "342 MB",
	}
	for bytes, want := range tests {
		if got := formatMemory(bytes); got != want {
			t.Errorf("formatMemory(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func TestHeaderQuitKeys(t *testing.T) {
	tests := map[string]tea.KeyPressMsg{
		"q":      {Code: 'q', Text: "q"},
		"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	}
	for name, key := range tests {
		t.Run(name, func(t *testing.T) {
			m, _ := newTestModel(96, 30)
			_, cmd := pressKey(m, key)
			if cmd == nil {
				t.Fatal("no command")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatal("command does not quit")
			}
		})
	}
}
