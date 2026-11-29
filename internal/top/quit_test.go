package top

import (
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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
