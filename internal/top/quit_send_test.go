package top

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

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
