package top

import (
	"errors"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	_ Reader = (*fakeReader)(nil)
	_ Sender = (*fakeSender)(nil)
	_ Clock  = (*fakeClock)(nil)
)

type fakeRead struct {
	snap Snapshot
	err  error
}

type fakeReader struct {
	script []fakeRead // one entry per read
	dead   map[Identity]bool
	reads  int
}

func (r *fakeReader) Read() (Snapshot, error) {
	r.reads++
	if r.reads > len(r.script) {
		return Snapshot{}, errors.New("fake reader: no scripted read left")
	}
	next := r.script[r.reads-1]
	return next.snap, next.err
}

func (r *fakeReader) Alive(id Identity) bool { return !r.dead[id] }

type sentCall struct {
	kind string // "signal" or "quit"
	pid  int
	sig  syscall.Signal
}

type fakeSender struct {
	calls      []sentCall
	signalErrs map[int]error // by pid
	replies    map[int]int   // quit replies by pid
	quitErrs   map[int]error // by pid
	onQuit     func()        // runs during a quit request, if set
}

func (s *fakeSender) Signal(pid int, sig syscall.Signal) error {
	s.calls = append(s.calls, sentCall{kind: "signal", pid: pid, sig: sig})
	return s.signalErrs[pid]
}

func (s *fakeSender) Quit(pid int) (int, error) {
	s.calls = append(s.calls, sentCall{kind: "quit", pid: pid})
	if s.onQuit != nil {
		s.onQuit()
	}
	return s.replies[pid], s.quitErrs[pid]
}

type fakeTimer struct {
	due time.Time
	msg tea.Msg
}

type fakeClock struct {
	now    time.Time
	timers []fakeTimer // recorded and not yet due
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) After(d time.Duration, msg tea.Msg) tea.Cmd {
	c.timers = append(c.timers, fakeTimer{due: c.now.Add(d), msg: msg})
	return nil
}

// Advance moves the clock and returns the messages of the timers now due.
func (c *fakeClock) Advance(d time.Duration) []tea.Msg {
	c.now = c.now.Add(d)
	var due []tea.Msg
	var left []fakeTimer
	for _, t := range c.timers {
		if t.due.After(c.now) {
			left = append(left, t)
		} else {
			due = append(due, t.msg)
		}
	}
	c.timers = left
	return due
}

// newTestModel builds a model at a window size, with fakes behind it.
func newTestModel(width, height int, script ...fakeRead) (Model, *fakeClock) {
	clock := newFakeClock()
	m := New(Config{Reader: &fakeReader{script: script}, Sender: &fakeSender{}, Clock: clock})
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return next.(Model), clock
}

// deliverRead runs one read at the clock's current time and applies it.
func deliverRead(t *testing.T, m Model) Model {
	t.Helper()
	next, _ := m.Update(m.readCmd()())
	return next.(Model)
}

func pressKey(m Model, key tea.KeyPressMsg) (Model, tea.Cmd) {
	next, cmd := m.Update(key)
	return next.(Model), cmd
}

func screenText(m Model) string { return ansi.Strip(m.View().Content) }

// selectLine selects a list line by its index, blank lines not counted.
func selectLine(m Model, index int) Model {
	m.selected = index
	return m
}

const (
	mb = uint64(1) << 20
	gb = uint64(1) << 30
)

func ptr[T any](v T) *T { return &v }

// headerData is a 12-core Mac with 15.2 of 24 GB used and the given CPU ticks.
func headerData(busy, idle uint32) Snapshot {
	return Snapshot{Totals: Totals{
		Cores:       12,
		CPU:         &CPUTicks{Busy: busy, Idle: idle},
		MemoryTotal: ptr(24 * gb),
		MemoryUsed:  ptr(152 * gb / 10),
		Swap:        ptr(342 * mb),
		Pressure:    ptr(Pressure(1)),
	}}
}
