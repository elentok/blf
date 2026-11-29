package top

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	focusedInterval = 2 * time.Second
	blurredInterval = 10 * time.Second
	// secondReadDelay brings the first CPU numbers soon. It is not shorter than
	// minSampleGap, so the second read still makes a CPU sample.
	secondReadDelay = minSampleGap
	freezeTime      = 5 * time.Second
)

// refreshMsg and thawMsg end the refresh timer and the freeze timer. A timer
// cannot be stopped, so only the id of the newest one counts.
type (
	refreshMsg struct{ id int }
	thawMsg    struct{ id int }
)

// paused says whether the screen has to stay as it is, for a freeze or for a
// confirm box.
func (m Model) paused() bool { return m.frozen || m.confirm != nil }

// startRead returns nil while a read runs or reads are paused. A pending refresh
// timer is replaced by the one the read sets when it ends.
func (m *Model) startRead() tea.Cmd {
	if m.reading || m.paused() {
		return nil
	}
	m.readAgain = false
	m.reading = true
	m.refreshID++
	return m.readCmd()
}

// readNow reads at once, or as soon as the running read ends, which started too
// early to show what changed since.
func (m *Model) readNow() tea.Cmd {
	m.readAgain = m.reading
	return m.startRead()
}

// schedule replaces the pending refresh timer.
func (m *Model) schedule() tea.Cmd {
	delay := focusedInterval
	switch {
	case m.applied < 2:
		delay = secondReadDelay
	case m.blurred:
		delay = blurredInterval
	}
	m.refreshID++
	return m.cfg.Clock.After(delay, refreshMsg{id: m.refreshID})
}

// focus handles a change of the terminal focus.
func (m *Model) focus(blurred bool) tea.Cmd {
	if m.blurred == blurred {
		return nil
	}
	m.blurred = blurred
	if !blurred {
		return m.startRead()
	}
	// The end of a read or of a pause sets the next timer.
	if m.reading || m.paused() {
		return nil
	}
	return m.schedule()
}

// freeze holds the numbers and the order still for a while.
func (m *Model) freeze() tea.Cmd {
	m.frozen = true
	m.freezeID++
	return m.cfg.Clock.After(freezeTime, thawMsg{id: m.freezeID})
}

// finishRead applies a read that has ended and sets the timer for the next one.
// During a pause the read is dropped, and the end of the pause reads again.
func (m *Model) finishRead(msg readMsg) tea.Cmd {
	m.reading = false
	if m.paused() {
		return nil
	}
	m.applied++
	failures := msg.snap.Failures
	if msg.err != nil {
		failures = []error{msg.err}
	} else {
		m.apply(msg.start, msg.snap)
	}
	if len(failures) > 0 {
		m.note = "Read failed: " + failures[0].Error()
		if more := len(failures) - 1; more > 0 {
			m.note += fmt.Sprintf(" (and %d more)", more)
		}
	}
	if m.readAgain {
		return m.startRead()
	}
	return m.schedule()
}

// noteLine is the bottom note as one line across the full width.
func noteLine(note string, width int) string {
	note = strings.ReplaceAll(note, "\n", " ")
	return noteStyle.Width(width).Render(ansi.Truncate(note, width, "…"))
}
