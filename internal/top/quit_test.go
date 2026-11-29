package top

import (
	"errors"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	keyX      = tea.KeyPressMsg{Code: 'x', Text: "x"}
	keyForceX = tea.KeyPressMsg{Code: 'x', ShiftedCode: 'X', Text: "X", Mod: tea.ModShift}
	keyY      = tea.KeyPressMsg{Code: 'y', Text: "y"}
	keyN      = tea.KeyPressMsg{Code: 'n', Text: "n"}
	keyF      = tea.KeyPressMsg{Code: 'f', Text: "f"}
)

const (
	claudeApp  = "/Applications/claude.app/Contents/MacOS/claude"
	claudeHelp = "/Applications/claude.app/Contents/Frameworks/Helper.app/Contents/MacOS/Helper"
	claudeTool = "/Applications/claude.app/Contents/Resources/bin/tool"
	webApp     = "/System/Library/CoreServices/Web App.app/Contents/MacOS/Web App"
	mailBundle = testHome + "/Applications/Mail.app"
)

// claude is an app row of three processes, 3 GB together, the app the biggest.
func claude() []Process {
	return []Process{
		listProc(mine(10, claudeApp), 2*gb, 0),
		listProc(mine(11, claudeHelp), 768*mb, 0),
		listProc(mine(12, claudeTool), 256*mb, 0),
	}
}

// runAll runs a command, and the commands of a batch, and returns the messages.
func runAll(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, runAll(c)...)
	}
	return out
}

// confirmed presses y and returns the calls the sender got, by pid, and the
// results that went back to the model.
func confirmed(m Model) ([]sentCall, []sentMsg) {
	_, cmd := pressKey(m, keyY)
	var results []sentMsg
	for _, msg := range runAll(cmd) {
		if sent, ok := msg.(sentMsg); ok {
			results = append(results, sent)
		}
	}
	return sentCalls(m), results
}

func sentCalls(m Model) []sentCall { return m.cfg.Sender.(*fakeSender).calls }

// boxContent is what the open box says, one entry per line inside the border,
// without the indent and trailing spaces.
func boxContent(m Model) []string {
	var out []string
	for _, line := range screenLines(m) {
		_, rest, found := strings.Cut(line, "│")
		if end := strings.LastIndex(rest, "│"); found && end >= 0 {
			out = append(out, strings.TrimRight(strings.TrimPrefix(rest[:end], "   "), " "))
		}
	}
	return out
}

func assertBox(t *testing.T, m Model, want ...string) {
	t.Helper()
	if got := boxContent(m); !slices.Equal(got, want) {
		t.Errorf("box:\n%s\nwant:\n%s\nscreen:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), screenText(m))
	}
}

func quitCall(pid int) sentCall { return sentCall{kind: "quit", pid: pid} }
func termCall(pid int) sentCall { return sentCall{kind: "signal", pid: pid, sig: syscall.SIGTERM} }
func killCall(pid int) sentCall { return sentCall{kind: "signal", pid: pid, sig: syscall.SIGKILL} }

// answered presses y and gives the model the results of the sends.
func answered(m Model) Model {
	m, cmd := pressKey(m, keyY)
	for _, msg := range runAll(cmd) {
		if sent, ok := msg.(sentMsg); ok {
			next, _ := m.Update(sent)
			m = next.(Model)
		}
	}
	return m
}

// readAfter delivers a read of the processes after the wait.
func readAfter(t *testing.T, m Model, wait time.Duration, procs ...Process) Model {
	t.Helper()
	reader := m.cfg.Reader.(*fakeReader)
	// The read that y starts may have run past the end of the script.
	played := append(reader.script, make([]fakeRead, reader.reads)...)[:reader.reads]
	reader.script = append(played, fakeRead{snap: processes(procs...)})
	m.cfg.Clock.(*fakeClock).Advance(wait)
	return deliverRead(t, m)
}

// assertMarks compares the list lines that have a mark.
func assertMarks(t *testing.T, m Model, want ...string) {
	t.Helper()
	var got []string
	for _, line := range nameColumns(m) {
		if strings.Contains(line, "quitting…") || strings.Contains(line, "still running") {
			got = append(got, line)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("marked lines = %q, want %q\nscreen:\n%s", got, want, screenText(m))
	}
}

// assertListTimers fails on any timer but the refresh and freeze ones.
func assertListTimers(t *testing.T, m Model) {
	t.Helper()
	for _, timer := range m.cfg.Clock.(*fakeClock).timers {
		switch timer.msg.(type) {
		case refreshMsg, thawMsg:
		default:
			t.Errorf("timer for %T", timer.msg)
		}
	}
}

func TestQuitReplies(t *testing.T) {
	const refusal = "claude did not quit. Check its window."
	tests := []struct {
		name       string
		reply      int
		err        error
		note, mark string
	}{
		{"accepted", QuitAccepted, nil, "", "▸ claude  3  quitting…"},
		{"refused", QuitRefused, nil, refusal, "▸ claude  3  still running"},
		{"no answer", QuitNoAnswer, nil, "", "▸ claude  3  still running"},
		{"another code", -50, nil, "1 process did not quit", ""},
		{"a sender error", QuitAccepted, errors.New("failed"), "1 process did not quit", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := press(listModel(t, claude()...), keyX)
			sender := m.cfg.Sender.(*fakeSender)
			sender.replies = map[int]int{10: tt.reply}
			sender.quitErrs = map[int]error{10: tt.err}
			m = answered(m)
			assertListTimers(t, m)
			if m.note != tt.note {
				t.Errorf("note = %q, want %q", m.note, tt.note)
			}
			if got := bottomLine(t, m); tt.note != "" && got != tt.note {
				t.Errorf("bottom line = %q, want %q", got, tt.note)
			}
			if tt.mark == "" {
				assertMarks(t, m)
			} else {
				assertMarks(t, m, tt.mark)
			}
			if want := []sentCall{quitCall(10)}; !slices.Equal(sentCalls(m), want) {
				t.Errorf("calls = %v, want %v", sentCalls(m), want)
			}
		})
	}

	t.Run("not an app gets SIGTERM", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyX)
		m.cfg.Sender.(*fakeSender).replies = map[int]int{10: QuitNotAnApp}
		m = answered(m)
		if want := []sentCall{quitCall(10), termCall(10)}; !slices.Equal(sentCalls(m), want) || m.note != "" {
			t.Errorf("calls = %v, note %q", sentCalls(m), m.note)
		}
		assertMarks(t, m, "▸ claude  3  quitting…")
	})

	t.Run("not an app that is gone at the SIGTERM is a success", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyX)
		sender := m.cfg.Sender.(*fakeSender)
		sender.replies = map[int]int{10: QuitNotAnApp}
		sender.signalErrs = map[int]error{10: ErrProcessGone}
		m = answered(m)
		if want := []sentCall{quitCall(10), termCall(10)}; !slices.Equal(sentCalls(m), want) || m.note != "" {
			t.Errorf("calls = %v, note %q", sentCalls(m), m.note)
		}
	})

	t.Run("not an app that ended meanwhile is a success", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyX)
		sender := m.cfg.Sender.(*fakeSender)
		sender.replies = map[int]int{10: QuitNotAnApp}
		reader := m.cfg.Reader.(*fakeReader)
		// The process ends while the quit request runs.
		sender.onQuit = func() { reader.dead = map[Identity]bool{claude()[0].ID: true} }
		m = answered(m)
		if want := []sentCall{quitCall(10)}; !slices.Equal(sentCalls(m), want) || m.note != "" {
			t.Errorf("calls = %v, note %q", sentCalls(m), m.note)
		}
	})
}

func TestQuitMarks(t *testing.T) {
	t.Run("a quit row marks its row and the signalled line", func(t *testing.T) {
		m := press(answered(press(listModel(t, claude()...), keyX)), keyRight)
		assertMarks(t, m, "▾ claude  3  quitting…", "    ├ claude  quitting…")
	})

	t.Run("still running at the first read after 5 seconds", func(t *testing.T) {
		m := answered(press(listModel(t, claude()...), keyX))
		m = readAfter(t, m, 5*time.Second-time.Millisecond, claude()...)
		assertMarks(t, m, "▸ claude  3  quitting…")
		m.cfg.Clock.(*fakeClock).Advance(time.Minute)
		assertMarks(t, m, "▸ claude  3  quitting…")
		m = readAfter(t, m, 0, claude()...)
		assertMarks(t, m, "▸ claude  3  still running")
		if want := fg("#f9e2af").Background(trackStyle.GetForeground()).Render("  still running"); !strings.Contains(m.View().Content, want) {
			t.Errorf("missing %q in %q", want, m.View().Content)
		}
		assertListTimers(t, m)
	})

	t.Run("marks go with the processes", func(t *testing.T) {
		m := answered(press(listModel(t, claude()...), keyX))
		// The signalled process is gone, so the row has no mark left.
		m = readAfter(t, m, time.Second, claude()[1:]...)
		assertMarks(t, m)
		// The same identity again gets none either.
		assertMarks(t, readAfter(t, m, time.Second, claude()...))
	})

	t.Run("a reused pid gets no mark", func(t *testing.T) {
		m := answered(press(listModel(t, program(10, "tool", mb)), keyX))
		reused := program(10, "tool", mb)
		reused.ID.Start++
		assertMarks(t, readAfter(t, m, time.Second, reused))
	})

	t.Run("a quit line never marks its row", func(t *testing.T) {
		m := answered(press(openedList(t, claude()...), keyDown, keyDown, keyX))
		assertMarks(t, m, "    ├ Helper  quitting…")
	})

	t.Run("the line left alone in its row keeps its mark", func(t *testing.T) {
		m := answered(press(openedList(t, claude()...), keyDown, keyDown, keyX))
		// The row line stands for its one process now.
		assertMarks(t, readAfter(t, m, time.Second, claude()[1]), "  claude  quitting…")
	})

	t.Run("a mark replaces the folder note", func(t *testing.T) {
		m := openedList(t,
			listProc(mine(10, "/Applications/Foo.app/Contents/MacOS/Foo"), 2*gb, 0),
			listProc(mine(20, testHome+"/Applications/Foo.app/Contents/MacOS/Foo"), mb, 0),
		)
		assertMarks(t, answered(press(m, keyX)), "  Foo  quitting…")
	})

	t.Run("a mark replaces the owner note of a process line", func(t *testing.T) {
		procs := append(claude(), worker(50, mb))
		procs[2].PPID = 50
		m := press(openedList(t, procs...), keyDown, keyDown, keyDown)
		if names := nameColumns(m); !slices.Contains(names, "    └ tool  under worker") {
			t.Fatalf("names = %q", names)
		}
		assertMarks(t, answered(press(m, keyX)), "    └ tool  quitting…")
	})

	t.Run("still running wins", func(t *testing.T) {
		two := append(claude(), listProc(mine(13, claudeApp), mb, 0))
		m := press(listModel(t, two...), keyX)
		m.cfg.Sender.(*fakeSender).replies = map[int]int{13: QuitNoAnswer}
		assertMarks(t, answered(m), "▸ claude  4  still running")
	})
}

func TestQuitAgain(t *testing.T) {
	// stuck is a claude row that was quit and refused, opened.
	stuck := func(t *testing.T) Model {
		m := press(listModel(t, claude()...), keyX)
		m.cfg.Sender.(*fakeSender).replies = map[int]int{10: QuitRefused}
		return press(answered(m), keyRight)
	}
	forced := []string{"", "Force quit all of claude?", "", "3 processes · frees about 3.0 GB",
		"Unsaved work will be lost", "", " y  force quit all    esc cancel", ""}

	t.Run("x on a still running row forces", func(t *testing.T) {
		assertBox(t, press(stuck(t), keyX), forced...)
	})

	t.Run("the force quit box lists the current processes", func(t *testing.T) {
		more := append(claude(), listProc(mine(13, claudeTool), gb, 0))
		m := press(readAfter(t, stuck(t), time.Second, more...), keyX)
		if m.confirm == nil || !m.confirm.force || len(m.confirm.targets) != 4 {
			t.Errorf("box = %+v", m.confirm)
		}
	})

	t.Run("x on a quitting line only notes it", func(t *testing.T) {
		m := answered(press(openedList(t, claude()...), keyDown, keyDown, keyX))
		calls := len(sentCalls(m))
		m, cmd := pressKey(m, keyX)
		if m.confirm != nil || cmd != nil || len(sentCalls(m)) != calls {
			t.Errorf("box %+v, calls %v", m.confirm, sentCalls(m))
		}
		assertBottom(t, m, "Helper is already quitting")
	})

	t.Run("x on a still running line forces that line", func(t *testing.T) {
		m := press(stuck(t), keyDown, keyX)
		if m.confirm == nil || !m.confirm.force || len(m.confirm.targets) != 1 {
			t.Errorf("box = %+v", m.confirm)
		}
	})

	t.Run("x on a quitting item only notes it", func(t *testing.T) {
		m := answered(press(listModel(t, claude()...), keyX))
		calls := len(sentCalls(m))
		m, cmd := pressKey(m, keyX)
		if m.confirm != nil || cmd != nil || len(sentCalls(m)) != calls {
			t.Errorf("box %+v, calls %v", m.confirm, sentCalls(m))
		}
		if got := bottomLine(t, m); got != "claude is already quitting" {
			t.Errorf("note = %q", got)
		}
		assertBox(t, press(m, keyForceX), forced...)
	})

	t.Run("a marked line leaves its row and siblings alone", func(t *testing.T) {
		for name, keys := range map[string][]tea.KeyPressMsg{"row": {keyUp, keyUp}, "sibling": {keyUp}} {
			for _, wait := range []time.Duration{0, time.Minute} {
				m := answered(press(openedList(t, claude()...), keyDown, keyDown, keyX))
				m = readAfter(t, m, wait, claude()...)
				m = press(m, append(keys, keyX)...)
				if m.confirm == nil || m.confirm.force {
					t.Errorf("%s after %s: box = %+v", name, wait, m.confirm)
				}
			}
		}
	})

	t.Run("a line quit again keeps the row mark", func(t *testing.T) {
		m := answered(press(stuck(t), keyDown, keyForceX))
		assertMarks(t, m, "▾ claude  3  quitting…", "    ├ claude  quitting…")
	})
}

func TestQuitShortNames(t *testing.T) {
	long := listProc(mine(20, "/opt/bin/worker", "worker", strings.Repeat("a", 200)), 200*mb, 0)
	parent := []Process{long, child(mine(21, "/opt/bin/under"), 20, mb)}
	lines := []struct {
		name  string
		model func(t *testing.T) Model
	}{
		{"process line", func(t *testing.T) Model {
			return press(openedList(t, long, worker(21, mb)), keyDown)
		}},
		{"tree line", func(t *testing.T) Model { return treeModel(t, 96, long) }},
		{"tree line with a branch", func(t *testing.T) Model { return treeModel(t, 96, parent...) }},
	}
	for _, line := range lines {
		t.Run(line.name+" already quitting", func(t *testing.T) {
			m := quitTree(line.model(t), keyX, keyY)
			assertBottom(t, press(m, keyX), "worker is already quitting")
		})
		t.Run(line.name+" already gone", func(t *testing.T) {
			m := line.model(t)
			m.cfg.Reader.(*fakeReader).dead = map[Identity]bool{long.ID: true}
			assertBottom(t, quitTree(m, keyX, keyY), "worker was already gone")
		})
	}
}

func TestQuitFailureNotes(t *testing.T) {
	t.Run("one gone target is named", func(t *testing.T) {
		m := press(listModel(t, program(10, "tool", mb)), keyX)
		m.cfg.Reader.(*fakeReader).dead = map[Identity]bool{program(10, "tool", mb).ID: true}
		m = answered(m)
		if got := bottomLine(t, m); got != "tool was already gone" {
			t.Errorf("note = %q", got)
		}
		assertMarks(t, m)
	})

	tests := []struct {
		name string
		errs map[int]error
		note string
	}{
		{"one of three gone", map[int]error{11: ErrProcessGone}, "1 process was already gone"},
		{"all gone", map[int]error{10: ErrProcessGone, 11: ErrProcessGone, 12: ErrProcessGone},
			"3 processes were already gone"},
		{"two failed", map[int]error{10: errors.New("no"), 12: errors.New("no")}, "2 processes did not quit"},
		{"failed and gone", map[int]error{10: errors.New("no"), 11: ErrProcessGone},
			"1 process did not quit · 1 process was already gone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := press(listModel(t, claude()...), keyForceX)
			m.cfg.Sender.(*fakeSender).signalErrs = tt.errs
			m = answered(m)
			if m.note != tt.note {
				t.Errorf("note = %q, want %q", m.note, tt.note)
			}
			if want := []sentCall{killCall(10), killCall(11), killCall(12)}; !slices.Equal(sentCalls(m), want) {
				t.Errorf("calls = %v", sentCalls(m))
			}
		})
	}

	t.Run("a refusal among other failures is counted", func(t *testing.T) {
		two := append(claude(), listProc(mine(13, claudeApp), mb, 0))
		m := press(listModel(t, two...), keyX)
		m.cfg.Sender.(*fakeSender).replies = map[int]int{10: QuitRefused, 13: -50}
		if m = answered(m); m.note != "2 processes did not quit" {
			t.Errorf("note = %q", m.note)
		}
	})

	t.Run("a note waits for the end of a typed search and goes on a key", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyX)
		m.cfg.Sender.(*fakeSender).replies = map[int]int{10: QuitRefused}
		m, cmd := pressKey(m, keyY)
		m = press(m, keySlash)
		for _, msg := range runAll(cmd) {
			if sent, ok := msg.(sentMsg); ok {
				next, _ := m.Update(sent)
				m = next.(Model)
			}
		}
		const note = "claude did not quit. Check its window."
		if got := bottomLine(t, m); got == note {
			t.Errorf("note shows during the search")
		}
		m = press(m, keyEnter)
		if got := bottomLine(t, m); got != note {
			t.Errorf("note after enter = %q", got)
		}
		if m = press(m, keyHelp); m.note != "" || !m.help {
			t.Errorf("note %q, help %v", m.note, m.help)
		}
	})
}

func TestQuit(t *testing.T) {
	t.Run("the quit box of an app row", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyX)
		assertBox(t, m,
			"",
			"Quit all of claude?",
			"",
			"3 processes · frees about 3.0 GB",
			"",
			" y  quit all    f force quit   esc cancel",
			"",
		)
		if calls := sentCalls(m); len(calls) > 0 {
			t.Errorf("sent before y: %v", calls)
		}
	})

	t.Run("X and f open the force quit box", func(t *testing.T) {
		for name, keys := range map[string][]tea.KeyPressMsg{"X": {keyForceX}, "x f": {keyX, keyF}, "X f": {keyForceX, keyF}} {
			t.Run(name, func(t *testing.T) {
				assertBox(t, press(listModel(t, claude()...), keys...),
					"",
					"Force quit all of claude?",
					"",
					"3 processes · frees about 3.0 GB",
					"Unsaved work will be lost",
					"",
					" y  force quit all    esc cancel",
					"",
				)
			})
		}
	})

	t.Run("a row of one process", func(t *testing.T) {
		m := listModel(t, program(10, "tool", 200*mb))
		assertBox(t, press(m, keyX),
			"", "Quit tool?", "", "1 process · frees about 200 MB", "",
			" y  quit    f force quit   esc cancel", "")
		assertBox(t, press(m, keyForceX),
			"", "Force quit tool?", "", "1 process · frees about 200 MB", "Unsaved work will be lost", "",
			" y  force quit    esc cancel", "")
	})

	t.Run("a process line is named by its line text, cut at the end", func(t *testing.T) {
		long := mine(10, "/opt/bin/worker", "worker", "--first", strings.Repeat("a", 60))
		long.Cwd = testHome + "/dir"
		m := openedList(t, listProc(long, 300*mb, 0), worker(11, 100*mb))
		assertBox(t, press(m, keyDown, keyX),
			"", "Quit ~/dir  --first "+strings.Repeat("a", 32)+"…?", "", "1 process · frees about 300 MB", "",
			" y  quit    f force quit   esc cancel", "")
	})

	t.Run("names the busiest of the busy targets", func(t *testing.T) {
		tests := []struct {
			name         string
			tool, helper time.Duration // CPU time over the two seconds
			want         []string
		}{
			{"none", 0, 400 * time.Millisecond, nil},
			{"one at the limit", 500 * time.Millisecond, 0, []string{"1 is busy right now: tool (0.2 cores)"}},
			{"two", 600 * time.Millisecond, 1800 * time.Millisecond, []string{"2 are busy right now: Helper (0.9 cores)"}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				later := claude()
				later[1].CPUTime, later[2].CPUTime = tt.helper, tt.tool
				m, next := reads(t, 40, processes(claude()...), processes(later...))
				m = press(next(m), keyX)
				var got []string
				for _, line := range boxContent(m) {
					if strings.Contains(line, "busy") {
						got = append(got, line)
					}
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("busy lines = %q, want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("shows the folder of a same-named app", func(t *testing.T) {
		m := openedList(t,
			listProc(mine(10, "/Applications/Foo.app/Contents/MacOS/Foo"), 2*gb, 0),
			listProc(mine(11, "/Applications/Foo.app/Contents/MacOS/other"), gb, 0),
			listProc(mine(20, testHome+"/Applications/Foo.app/Contents/MacOS/Foo"), mb, 0),
		)
		for name, keys := range map[string][]tea.KeyPressMsg{"row": {keyX}, "process line": {keyDown, keyX}} {
			t.Run(name, func(t *testing.T) {
				if got := boxContent(press(m, keys...)); len(got) < 3 || got[2] != "/Applications" {
					t.Errorf("box = %q", got)
				}
			})
		}
		t.Run("home", func(t *testing.T) {
			if got := boxContent(press(m, keyEnd, keyX)); len(got) < 3 || got[2] != "~/Applications" {
				t.Errorf("box = %q", got)
			}
		})
	})

	t.Run("colors", func(t *testing.T) {
		later := claude()
		later[2].CPUTime = time.Second
		m, next := reads(t, 40, processes(claude()...), processes(later...))
		m = next(m)
		plain := screenLines(m)
		content := press(m, keyX).View().Content
		for _, want := range []string{
			fg("#f38ba8").Render("│"),
			fg("#fab387").Bold(true).Render("claude"),
			fg("#a6adc8").Render("3 processes · frees about 3.0 GB"),
			fg("#f9e2af").Render("1 is busy right now: tool (0.5 cores)"),
			fg("#1e1e2e").Background(redStyle.GetForeground()).Bold(true).Render(" y  quit all "),
			fg("#b4befe").Bold(true).Render("f"),
			fg("#b4befe").Bold(true).Render("esc"),
			fg("#a6adc8").Render(" cancel"),
			textStyle.Faint(true).Render(plain[1]),
		} {
			if !strings.Contains(content, want) {
				t.Errorf("missing %q in %q", want, content)
			}
		}
		if strings.Contains(content, "48;2;49;50;68") {
			t.Errorf("selection background behind the box: %q", content)
		}
	})

	t.Run("the box is at most 60 columns inside and centred", func(t *testing.T) {
		for _, width := range []int{96, 50} {
			m := listModel(t, claude()...)
			next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
			inner := min(60, width-4)
			border := "╭" + strings.Repeat("─", inner) + "╮"
			column := -1
			for _, line := range screenLines(press(next.(Model), keyX)) {
				if before, _, found := strings.Cut(line, border); found {
					column = ansi.StringWidth(before)
				}
			}
			if want := (width - inner - 2) / 2; column != want {
				t.Errorf("width %d: border at column %d, want %d", width, column, want)
			}
		}
	})

	t.Run("n and esc close the box and send nothing", func(t *testing.T) {
		for _, key := range []tea.KeyPressMsg{keyN, keyEsc} {
			m, cmd := pressKey(press(listModel(t, claude()...), keyX), key)
			runAll(cmd)
			if m.confirm != nil || len(sentCalls(m)) > 0 {
				t.Errorf("%s: box %v, calls %v", key, m.confirm, sentCalls(m))
			}
		}
	})

	t.Run("only the box keys and ctrl+c act", func(t *testing.T) {
		open := press(listModel(t, claude()...), keyX)
		before := screenText(open)
		for _, key := range []tea.KeyPressMsg{keyEnter, keyQ, keyJ, keyDown, keyEnd, keyTab, keyS, keySlash, keyHelp, keyRight, keyX, keyForceX} {
			m, cmd := pressKey(open, key)
			if cmd != nil || screenText(m) != before || len(sentCalls(m)) > 0 {
				t.Errorf("%s acted:\n%s", key, screenText(m))
			}
		}
		assertExits(t, open, keyCtrlC)
	})

	t.Run("sends to the targets", func(t *testing.T) {
		mail := mine(30, webApp, webApp, "--bundlepath", mailBundle)
		mailService := service(31, "/System/Library/Frameworks/WebKit.framework/XPCServices/Web.xpc/Contents/MacOS/Web", 30)
		tests := []struct {
			name  string
			procs []Process
			keys  []tea.KeyPressMsg
			want  []sentCall
		}{
			{"quit of an app row asks the app", claude(), []tea.KeyPressMsg{keyX}, []sentCall{quitCall(10)}},
			{"quit asks each running copy", append(claude(), listProc(mine(13, claudeApp), mb, 0)),
				[]tea.KeyPressMsg{keyX}, []sentCall{quitCall(10), quitCall(13)}},
			{"quit of a row without its app", claude()[1:], []tea.KeyPressMsg{keyX}, []sentCall{termCall(11), termCall(12)}},
			{"quit of a Safari web app", []Process{listProc(mail, gb, 0), listProc(mailService, mb, 0)},
				[]tea.KeyPressMsg{keyX}, []sentCall{quitCall(30)}},
			{"quit of the app's line", claude(), []tea.KeyPressMsg{keyRight, keyDown, keyX}, []sentCall{quitCall(10)}},
			{"quit of a helper's line", claude(), []tea.KeyPressMsg{keyRight, keyDown, keyDown, keyX}, []sentCall{termCall(11)}},
			{"quit of a program row", []Process{worker(1, gb), worker(2, mb)},
				[]tea.KeyPressMsg{keyX}, []sentCall{termCall(1), termCall(2)}},
			{"quit of a script runner", []Process{listProc(mine(5,
				"/opt/Python.app/Contents/MacOS/Python", "Python", "/w/job.py"), gb, 0)},
				[]tea.KeyPressMsg{keyX}, []sentCall{termCall(5)}},
			{"force quit", claude(), []tea.KeyPressMsg{keyForceX}, []sentCall{killCall(10), killCall(11), killCall(12)}},
			{"force quit from the quit box", claude(), []tea.KeyPressMsg{keyX, keyF},
				[]sentCall{killCall(10), killCall(11), killCall(12)}},
			{"force quit of one line", claude(), []tea.KeyPressMsg{keyRight, keyDown, keyForceX}, []sentCall{killCall(10)}},
			{"processes behind N more", workers(7), []tea.KeyPressMsg{keyRight, keyUp, keyX},
				[]sentCall{termCall(1), termCall(2), termCall(3), termCall(4), termCall(5), termCall(6), termCall(7)}},
			{"processes hidden by a kept search", []Process{worker(1, gb), worker(2, mb)},
				slices.Concat([]tea.KeyPressMsg{keySlash}, typed("/w1"), []tea.KeyPressMsg{keyEnter, keyX}),
				[]sentCall{termCall(1), termCall(2)}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				m := press(listModel(t, tt.procs...), tt.keys...)
				if m.confirm == nil {
					t.Fatalf("no box:\n%s", screenText(m))
				}
				calls, _ := confirmed(m)
				if !slices.Equal(calls, tt.want) {
					t.Errorf("calls = %v, want %v", calls, tt.want)
				}
			})
		}
	})

	t.Run("a replaced process gets no call and counts as gone", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyForceX)
		m.cfg.Reader.(*fakeReader).dead = map[Identity]bool{claude()[1].ID: true}
		calls, results := confirmed(m)
		if want := []sentCall{killCall(10), killCall(12)}; !slices.Equal(calls, want) {
			t.Errorf("calls = %v, want %v", calls, want)
		}
		if len(results) != 3 || results[1].target.ID != claude()[1].ID || results[1].outcome != sendGone {
			t.Errorf("results = %+v", results)
		}
	})

	t.Run("a process gone at the signal counts as gone", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyForceX)
		m.cfg.Sender.(*fakeSender).signalErrs = map[int]error{11: ErrProcessGone}
		_, results := confirmed(m)
		if len(results) != 3 || results[1].target.ID != claude()[1].ID || results[1].outcome != sendGone ||
			results[0].outcome != sendAccepted || results[2].outcome != sendAccepted {
			t.Errorf("results = %+v", results)
		}
	})

	t.Run("each result names its target", func(t *testing.T) {
		m := press(listModel(t, claude()...), keyX)
		m.cfg.Sender.(*fakeSender).replies = map[int]int{10: QuitRefused}
		failure := errors.New("not permitted")
		m.cfg.Sender.(*fakeSender).quitErrs = map[int]error{10: failure}
		_, results := confirmed(m)
		// The error wins over the reply.
		if len(results) != 1 || results[0].target.ID.PID != 10 || results[0].outcome != sendFailed {
			t.Errorf("results = %+v", results)
		}
	})

	t.Run("no box", func(t *testing.T) {
		withSystem := []Process{listProc(system(2, "/usr/sbin/syslogd"), gb, 0)}
		tests := []struct {
			name  string
			procs []Process
			keys  []tea.KeyPressMsg
		}{
			{"system row", withSystem, nil},
			{"N more line", workers(7), []tea.KeyPressMsg{keyRight, keyEnd}},
			{"empty list", nil, nil},
			{"typed search", claude(), []tea.KeyPressMsg{keySlash}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				for _, key := range []tea.KeyPressMsg{keyX, keyForceX} {
					if m := press(listModel(t, tt.procs...), append(tt.keys, key)...); m.confirm != nil {
						t.Errorf("%s opened a box:\n%s", key, screenText(m))
					}
				}
			})
		}
		t.Run("x is search text", func(t *testing.T) {
			if m := press(listModel(t, claude()...), keySlash, keyX, keyForceX); m.search.text != "xX" {
				t.Errorf("search = %q", m.search.text)
			}
		})
	})

	t.Run("x and X on an N more line do nothing", func(t *testing.T) {
		m := press(listModel(t, workers(7)...), keyRight, keyEnd)
		if lines := m.lines(); lines[m.selected].kind != hiddenLine {
			t.Fatalf("not on the N more line:\n%s", screenText(m))
		}
		for _, key := range []tea.KeyPressMsg{keyX, keyForceX} {
			got, cmd := pressKey(m, key)
			if got.confirm != nil || cmd != nil || got.note != "" || len(sentCalls(got)) > 0 {
				t.Errorf("%s: box %v, note %q, calls %v", key, got.confirm, got.note, sentCalls(got))
			}
		}
	})

	t.Run("x and X make the selection follow", func(t *testing.T) {
		for _, key := range []tea.KeyPressMsg{keyX, keyForceX} {
			m, next := reads(t, 40,
				processes(program(1, "alpha", 2*gb), program(2, "beta", gb)),
				processes(program(1, "alpha", gb), program(2, "beta", 2*gb)),
			)
			m = next(press(m, key, keyEsc))
			if got := listed(m); len(got) != 2 || !strings.HasPrefix(got[1], ">") || !strings.Contains(got[1], "alpha") {
				t.Errorf("%s: list = %q", key, got)
			}
		}
	})
}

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
