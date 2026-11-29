package top

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// session drives the model the way the program does: timers reach it when their
// time comes, and a read it starts stays in flight until the test finishes it.
type session struct {
	t       *testing.T
	m       Model
	clock   *fakeClock
	running tea.Cmd // the read in flight
}

// start is a session whose first read is in flight.
func start(t *testing.T, script ...fakeRead) *session {
	t.Helper()
	m, clock := newTestModel(96, 30, script...)
	return &session{t: t, m: m, clock: clock, running: m.Init()}
}

// started is a session with both of the first reads done, so the normal interval
// applies from now.
func started(t *testing.T, script ...fakeRead) *session {
	t.Helper()
	s := start(t, script...)
	s.finish()
	s.advance(500 * time.Millisecond)
	s.finish()
	return s
}

func (s *session) send(msg tea.Msg) {
	s.t.Helper()
	next, cmd := s.m.Update(msg)
	s.m = next.(Model)
	if cmd == nil {
		return
	}
	// The fake clock returns no command, so this one is a read.
	if s.running != nil {
		s.t.Fatalf("a second read started after %#v", msg)
	}
	s.running = cmd
}

func (s *session) advance(d time.Duration) {
	s.t.Helper()
	for _, msg := range s.clock.Advance(d) {
		s.send(msg)
	}
}

func (s *session) finish() {
	s.t.Helper()
	if s.running == nil {
		s.t.Fatal("no read is running")
	}
	msg := s.running()
	if _, ok := msg.(readMsg); !ok {
		s.t.Fatalf("the running command returned %#v, want a read", msg)
	}
	s.running = nil
	s.send(msg)
}

// confirm presses y on a box of one target. The program runs the commands of a
// batch together: here the send runs, and the read after it stays in flight.
// While a read runs, y has to return the send alone.
func (s *session) confirm() {
	s.t.Helper()
	next, cmd := s.m.Update(keyY)
	s.m = next.(Model)
	if cmd == nil {
		s.t.Fatal("y returned no command")
	}
	msg := cmd()
	if s.running == nil {
		batch, ok := msg.(tea.BatchMsg)
		if !ok || len(batch) != 2 {
			s.t.Fatalf("y returned %#v, want the send and a read", msg)
		}
		msg, s.running = batch[0](), batch[1]
	}
	if _, ok := msg.(sentMsg); !ok {
		s.t.Fatalf("y returned %#v, want the send", msg)
	}
}

// readsAfter expects the next read to start exactly after d, and finishes it.
func (s *session) readsAfter(d time.Duration) {
	s.t.Helper()
	s.startsAfter(d)
	s.finish()
}

func (s *session) startsAfter(d time.Duration) {
	s.t.Helper()
	if s.running != nil {
		s.t.Fatal("a read is already running")
	}
	s.advance(d - time.Millisecond)
	if s.running != nil {
		s.t.Fatalf("a read started before %v", d)
	}
	s.advance(time.Millisecond)
	if s.running == nil {
		s.t.Fatalf("no read started after %v", d)
	}
}

func (s *session) noRead(why string) {
	s.t.Helper()
	if s.running != nil {
		s.t.Fatalf("a read is running %s", why)
	}
}

func (s *session) lastLine() string {
	lines := screenLines(s.m)
	return strings.TrimRight(lines[len(lines)-1], " ")
}

// quiet is a script of reads that all succeed.
func quiet(n int) []fakeRead {
	script := make([]fakeRead, n)
	for i := range script {
		script[i] = fakeRead{snap: headerData(0, 0)}
	}
	return script
}

// oneRow is a script of reads that list one process, so x opens a box.
func oneRow(n int) []fakeRead {
	script := make([]fakeRead, n)
	for i := range script {
		script[i] = fakeRead{snap: processes(program(1, "alpha", gb))}
	}
	return script
}

func TestRefresh(t *testing.T) {
	t.Run("the first two reads are half a second apart", func(t *testing.T) {
		s := start(t, quiet(3)...)
		s.finish()
		s.readsAfter(500 * time.Millisecond)
		s.readsAfter(2 * time.Second)
	})

	t.Run("reads every 2 seconds after the previous one ends", func(t *testing.T) {
		s := started(t, quiet(4)...)
		s.startsAfter(2 * time.Second)
		s.advance(time.Minute)
		s.finish()
		s.readsAfter(2 * time.Second)
	})

	t.Run("reads every 10 seconds after a blur", func(t *testing.T) {
		s := started(t, quiet(5)...)
		s.advance(time.Second)
		s.send(tea.BlurMsg{})
		// The replaced 2 second timer fires and does nothing.
		s.readsAfter(10 * time.Second)
		s.readsAfter(10 * time.Second)
	})

	t.Run("a blur during a read slows the next one", func(t *testing.T) {
		s := started(t, quiet(4)...)
		s.startsAfter(2 * time.Second)
		s.send(tea.BlurMsg{})
		s.finish()
		s.readsAfter(10 * time.Second)
	})

	t.Run("focus reads at once and returns to 2 seconds", func(t *testing.T) {
		s := started(t, quiet(8)...)
		s.send(tea.BlurMsg{})
		s.advance(time.Second)
		s.send(tea.FocusMsg{})
		if s.running == nil {
			t.Fatal("focus started no read")
		}
		s.finish()
		// The replaced 10 second timer is due during these and does nothing.
		for range 5 {
			s.readsAfter(2 * time.Second)
		}
	})

	t.Run("focus during a read counts that read", func(t *testing.T) {
		s := started(t, quiet(4)...)
		s.send(tea.BlurMsg{})
		s.startsAfter(10 * time.Second)
		s.send(tea.FocusMsg{})
		s.finish()
		s.readsAfter(2 * time.Second)
	})

	t.Run("focus without a blur changes nothing", func(t *testing.T) {
		s := started(t, quiet(3)...)
		s.advance(time.Second)
		s.send(tea.FocusMsg{})
		s.noRead("after a first focus report")
		s.readsAfter(time.Second)
	})

	t.Run("the terminal is asked to report focus", func(t *testing.T) {
		m, _ := newTestModel(96, 30)
		if !m.View().ReportFocus {
			t.Fatal("focus reporting is off")
		}
	})

	t.Run("a read that ends during a freeze changes nothing", func(t *testing.T) {
		s := started(t,
			fakeRead{snap: processes(program(1, "alpha", gb))},
			fakeRead{snap: processes(program(1, "alpha", gb))},
			fakeRead{err: errors.New("dropped")},
			fakeRead{snap: processes(program(1, "alpha", gb))})
		s.startsAfter(2 * time.Second)
		s.send(keyJ)
		before := s.m.View().Content
		s.finish()
		if got := s.m.View().Content; got != before {
			t.Fatalf("screen changed:\n%q\nwant:\n%q", got, before)
		}
		s.readsAfter(5 * time.Second)
		s.readsAfter(2 * time.Second)
	})

	t.Run("an older read still running as the freeze ends is applied", func(t *testing.T) {
		s := started(t,
			fakeRead{snap: processes(program(1, "alpha", gb))},
			fakeRead{snap: processes(program(1, "alpha", gb))},
			fakeRead{snap: processes(program(2, "beta", gb))},
			fakeRead{snap: processes(program(2, "beta", gb))})
		s.startsAfter(2 * time.Second)
		s.send(keyJ)
		s.advance(5 * time.Second)
		s.finish()
		assertListed(t, s.m, ">  beta")
		s.readsAfter(2 * time.Second)
	})

	t.Run("focus during a freeze does not read", func(t *testing.T) {
		s := started(t, quiet(3)...)
		s.send(tea.BlurMsg{})
		s.send(keyJ)
		s.send(tea.FocusMsg{})
		s.noRead("during the freeze")
		s.readsAfter(5 * time.Second)
	})

	t.Run("a blur during a freeze adds no timer", func(t *testing.T) {
		s := started(t, quiet(4)...)
		s.send(keyJ)
		s.send(tea.BlurMsg{})
		s.readsAfter(5 * time.Second)
		s.readsAfter(10 * time.Second)
	})

	t.Run("open and sort do not freeze", func(t *testing.T) {
		for name, key := range map[string]tea.KeyPressMsg{"open": keyRight, "close": keyLeft, "sort": keyS} {
			t.Run(name, func(t *testing.T) {
				s := started(t, quiet(3)...)
				s.send(key)
				s.readsAfter(2 * time.Second)
			})
		}
	})

	t.Run("no read starts while a confirm box is open", func(t *testing.T) {
		s := started(t, oneRow(2)...)
		s.send(keyX)
		s.advance(time.Minute)
		s.noRead("behind the box")
	})

	t.Run("a freeze that ends behind a confirm box starts no read", func(t *testing.T) {
		s := started(t, oneRow(2)...)
		s.send(keyJ)
		s.send(keyX)
		s.advance(time.Minute)
		s.noRead("behind the box")
	})

	t.Run("a read that ends while a confirm box is open is dropped", func(t *testing.T) {
		s := started(t, append(oneRow(2), fakeRead{err: errors.New("dropped")})...)
		s.startsAfter(2 * time.Second)
		s.send(keyX)
		before := s.m.View().Content
		s.finish()
		if got := s.m.View().Content; got != before {
			t.Fatalf("screen changed:\n%q\nwant:\n%q", got, before)
		}
		s.advance(time.Minute)
		s.noRead("behind the box")
	})

	t.Run("cancelling a confirm box reads at once", func(t *testing.T) {
		for name, key := range map[string]tea.KeyPressMsg{"n": keyN, "esc": keyEsc} {
			t.Run(name, func(t *testing.T) {
				s := started(t, oneRow(4)...)
				s.send(keyX)
				s.send(key)
				s.finish()
				s.readsAfter(2 * time.Second)
			})
		}
	})

	t.Run("cancelling a confirm box waits for a running freeze", func(t *testing.T) {
		for name, key := range map[string]tea.KeyPressMsg{"n": keyN, "esc": keyEsc} {
			t.Run(name, func(t *testing.T) {
				s := started(t, oneRow(3)...)
				s.send(keyJ)
				s.send(keyX)
				s.send(key)
				s.noRead("during the freeze")
				s.readsAfter(5 * time.Second)
			})
		}
	})

	t.Run("confirming ends the freeze and reads at once", func(t *testing.T) {
		s := started(t, oneRow(6)...)
		s.send(keyJ)
		s.send(keyX)
		s.confirm()
		s.finish()
		// The old freeze timer is due during these and does nothing.
		for range 3 {
			s.readsAfter(2 * time.Second)
		}
	})

	t.Run("closing a confirm box during a read reads again after it", func(t *testing.T) {
		closers := map[string]func(*session){
			"cancel":  func(s *session) { s.send(keyEsc) },
			"confirm": (*session).confirm,
		}
		for name, closeBox := range closers {
			t.Run(name, func(t *testing.T) {
				s := started(t, oneRow(5)...)
				s.startsAfter(2 * time.Second)
				s.send(keyX)
				closeBox(s)
				s.finish()
				if s.running == nil {
					t.Fatal("no read started when the running one ended")
				}
				s.finish()
				s.readsAfter(2 * time.Second)
			})
		}
	})

	t.Run("focus and blur behind a confirm box start no read", func(t *testing.T) {
		s := started(t, oneRow(2)...)
		s.send(keyX)
		for _, msg := range []tea.Msg{tea.BlurMsg{}, tea.FocusMsg{}, tea.BlurMsg{}} {
			s.send(msg)
			s.noRead("behind the box")
			s.advance(time.Minute)
			s.noRead("behind the box")
		}
	})

	t.Run("a failed process list keeps the last screen", func(t *testing.T) {
		good := fakeRead{snap: processes(program(1, "alpha", gb))}
		s := started(t, good, good, fakeRead{err: errors.New("process list: denied")}, good)
		before := body(screenLines(s.m))
		s.readsAfter(2 * time.Second)
		after := body(screenLines(s.m))
		if got, want := s.lastLine(), "Read failed: process list: denied"; got != want {
			t.Errorf("note = %q, want %q", got, want)
		}
		if got, want := strings.Join(after[:len(before)], "\n"), strings.Join(before, "\n"); got != want {
			t.Errorf("screen:\n%s\nwant:\n%s", got, want)
		}
		s.readsAfter(2 * time.Second)
		if got := s.lastLine(); got != "Read failed: process list: denied" {
			t.Errorf("a good read cleared the note: %q", got)
		}
	})

	t.Run("a failed first read shows only the note", func(t *testing.T) {
		s := start(t, fakeRead{err: errors.New("denied")}, quiet(1)[0])
		s.finish()
		lines := screenLines(s.m)
		if len(lines) != 30 || strings.Join(lines[:29], "") != "" {
			t.Fatalf("screen = %q, want 29 blank lines and the note", lines)
		}
		if got := s.lastLine(); got != "Read failed: denied" {
			t.Fatalf("note = %q", got)
		}
		s.readsAfter(500 * time.Millisecond)
		if !strings.Contains(screenText(s.m), "swap 342 MB") {
			t.Errorf("the next read was not shown:\n%s", screenText(s.m))
		}
	})

	t.Run("a failed part applies the rest without system processes", func(t *testing.T) {
		all := headerData(0, 0)
		all.Processes = []Process{program(1, "alpha", gb), listProc(system(2, "/usr/sbin/daemon"), gb, 0)}
		withoutPS := headerData(0, 0)
		withoutPS.Processes = []Process{program(1, "alpha", gb)}
		withoutPS.Totals.Swap = nil
		withoutPS.Failures = []error{errors.New("swap: denied"), errors.New("ps: denied")}
		s := started(t, fakeRead{snap: all}, fakeRead{snap: all}, fakeRead{snap: withoutPS})
		if !strings.Contains(screenText(s.m), "daemon") {
			t.Fatalf("no system row to lose:\n%s", screenText(s.m))
		}
		s.readsAfter(2 * time.Second)
		text := screenText(s.m)
		if strings.Contains(text, "daemon") || !strings.Contains(text, "alpha") {
			t.Errorf("want alpha without the system row:\n%s", text)
		}
		if got, want := screenLines(s.m)[2], "  swap ? · pressure normal"; got != want {
			t.Errorf("swap line = %q, want %q", got, want)
		}
		if got, want := s.lastLine(), "Read failed: swap: denied (and 1 more)"; got != want {
			t.Errorf("note = %q, want %q", got, want)
		}
	})

	t.Run("one failed part names no others and the newest note wins", func(t *testing.T) {
		one := headerData(0, 0)
		one.Failures = []error{errors.New("swap: denied")}
		s := start(t, fakeRead{err: errors.New("denied")}, fakeRead{snap: one})
		s.finish()
		s.readsAfter(500 * time.Millisecond)
		if got, want := s.lastLine(), "Read failed: swap: denied"; got != want {
			t.Errorf("note = %q, want %q", got, want)
		}
	})

	t.Run("the note is one styled line cut to the width", func(t *testing.T) {
		s := start(t, fakeRead{err: errors.New("first\nsecond " + strings.Repeat("x", 100))})
		s.finish()
		lines := strings.Split(s.m.View().Content, "\n")
		last := lines[len(lines)-1]
		text := ansi.Strip(last)
		if len(lines) != 30 || ansi.StringWidth(text) != 96 || !strings.HasSuffix(text, "…") {
			t.Fatalf("%d lines, note %q", len(lines), text)
		}
		if !strings.HasPrefix(text, "Read failed: first second x") {
			t.Errorf("note = %q", text)
		}
		if want := fg("#cdd6f4").Background(lipgloss.Color("#1e1e2e")).Width(96).Render(text); last != want {
			t.Errorf("note = %q, want %q", last, want)
		}
	})

	t.Run("the next key clears the note and still acts", func(t *testing.T) {
		snap := processes(program(1, "alpha", 2*gb), program(2, "beta", gb))
		snap.Failures = []error{errors.New("swap: denied")}
		s := start(t, fakeRead{snap: snap}, fakeRead{snap: snap})
		s.finish()
		s.send(tea.BlurMsg{})
		s.send(tea.FocusMsg{})
		s.send(tea.WindowSizeMsg{Width: 96, Height: 30})
		if got := s.lastLine(); got != "Read failed: swap: denied" {
			t.Fatalf("note after focus and size messages = %q", got)
		}
		s.send(keyJ)
		if strings.Contains(screenText(s.m), "Read failed") {
			t.Errorf("note still shown:\n%s", screenText(s.m))
		}
		assertSelected(t, s.m, "  beta")
	})
}
