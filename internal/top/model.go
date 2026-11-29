// Package top is the `blf top` process viewer. The model sees the machine only
// through Reader, Sender and Clock, so everything but the darwin files builds
// and tests on any system.
package top

import (
	"errors"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Identity names one process: pids are reused, so the start time is part of it.
type Identity struct {
	PID   int
	Start int64 // start time in Unix microseconds
}

type Process struct {
	ID             Identity
	PPID           int
	UID            uint32 // effective user id
	Yours          bool
	Name           string        // short name from the process list
	Path           string        // executable path, "" if unknown
	Args           []string      // yours only, argv including argv[0]
	Command        string        // system only, the full ps command line
	Cwd            string        // yours only
	ResponsiblePID int           // 0 if unknown
	CPUTime        time.Duration // cumulative
	Memory         uint64        // bytes: footprint (yours), resident (system)
}

type CPUTicks struct{ Busy, Idle uint32 } // cumulative, may wrap

type Pressure int // 1 normal, 2 warning, 4 critical

const (
	pressureNormal   Pressure = 1
	pressureWarning  Pressure = 2
	pressureCritical Pressure = 4
)

type Totals struct {
	Cores       int
	CPU         *CPUTicks // each pointer is nil when its read failed
	MemoryTotal *uint64
	MemoryUsed  *uint64
	Swap        *uint64
	Pressure    *Pressure
}

type Snapshot struct {
	Processes []Process
	Totals    Totals
	Failures  []error // parts of the read that failed
}

type Reader interface {
	Read() (Snapshot, error) // an error means the process list failed
	Alive(id Identity) bool  // the same process still runs
}

// Replies to the macOS quit request.
const (
	QuitAccepted = 0
	QuitRefused  = -128
	QuitNoAnswer = -1712
	QuitNotAnApp = -600
)

var ErrProcessGone = errors.New("process is gone")

type Sender interface {
	Signal(pid int, sig syscall.Signal) error // ErrProcessGone if no such process
	Quit(pid int) (reply int, err error)      // the macOS quit request
}

type Clock interface {
	Now() time.Time // carries a monotonic reading
	After(d time.Duration, msg tea.Msg) tea.Cmd
}

type realClock struct{}

// NewClock returns the clock backed by the system time and bubbletea timers.
func NewClock() Clock { return realClock{} }

func (realClock) Now() time.Time { return time.Now() }

func (realClock) After(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// Proc is a process as the model sees it.
type Proc struct {
	Process
	Cores    float64
	CPUKnown bool
	Note     string // the grey note of its line, set by annotate
	display  string // cached by apply, read through displayName
}

// displayName is processName, which is too slow to repeat in every comparison of
// a sort.
func (p Proc) displayName() string {
	if p.display == "" {
		return processName(p)
	}
	return p.display
}

type Config struct {
	Reader  Reader
	Sender  Sender
	Clock   Clock
	SelfPID int
	Home    string
}

// minSampleGap is the shortest time between two CPU samples. A closer read
// would show noise, for example the read that follows a quit.
const minSampleGap = 500 * time.Millisecond

// cpuSample is the baseline the next CPU numbers are measured from.
type cpuSample struct {
	at    time.Time // start of the read
	procs map[Identity]time.Duration
	ticks *CPUTicks
}

type readMsg struct {
	start time.Time
	snap  Snapshot
	err   error
}

type Model struct {
	cfg    Config
	width  int
	height int

	loaded    bool // a read has succeeded
	totals    Totals
	procs     []Proc
	grouper   grouper
	rows      []Row // procs grouped, in screen order
	index     procIndex
	rowFolds  folds[RowKey, openLevel]
	roots     []*treeNode // procs as a tree, in screen order
	treeFolds folds[Identity, bool]
	tree      bool // the tree view shows
	cursor         // of the view that shows
	hidden    cursor
	order     sortOrder
	capacity  capacity
	baseline  *cpuSample
	cores     map[Identity]float64 // from the last CPU sample
	busy      *float64             // busy fraction of the whole Mac, nil if unknown

	reading   bool // a read runs
	readAgain bool // another read starts when this one ends
	applied   int  // reads that ended outside a freeze, failed ones too
	refreshID int
	blurred   bool // false for a terminal that never reports focus
	frozen    bool
	freezeID  int
	note      string // the bottom note, "" if none

	search  searchState
	help    bool        // the help box is open
	confirm *confirmBox // the open confirm box, nil if none
	marks   map[Identity]quitMark
}

// cursor is where one view is: each view keeps its own.
type cursor struct {
	selected int      // index into lines()
	followed *itemKey // nil until the user moves, opens or closes
	top      int      // the first list screen line shown
}

// New returns a model whose first read counts as running, because Init starts
// it.
func New(cfg Config) Model {
	return Model{
		cfg:       cfg,
		rowFolds:  newFolds[RowKey](openAll),
		treeFolds: newFolds[Identity](true),
		marks:     map[Identity]quitMark{},
		reading:   true,
	}
}

// Run shows the model full screen until the user quits.
func Run(cfg Config) error {
	if cfg.Clock == nil {
		cfg.Clock = NewClock()
	}
	_, err := tea.NewProgram(New(cfg), tea.WithFPS(15)).Run()
	return err
}

func (m Model) Init() tea.Cmd { return m.readCmd() }

func (m Model) readCmd() tea.Cmd {
	return func() tea.Msg {
		start := m.cfg.Clock.Now()
		snap, err := m.cfg.Reader.Read()
		return readMsg{start: start, snap: snap, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.settle()
	case tea.KeyPressMsg:
		cmd = m.key(msg)
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.FocusMsg:
		cmd = m.focus(false)
	case tea.BlurMsg:
		cmd = m.focus(true)
	case refreshMsg:
		if msg.id == m.refreshID {
			cmd = m.startRead()
		}
	case thawMsg:
		if msg.id == m.freezeID {
			m.frozen = false
			cmd = m.startRead()
		}
	case readMsg:
		cmd = m.finishRead(msg)
	case sentMsg:
		m.sent(msg)
	}
	return m, cmd
}

// key handles a key press. A typed search and the boxes take their own keys.
func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	if key == "ctrl+c" {
		return tea.Quit
	}
	// Nothing hidden may be confirmed, or changed in any other way.
	if m.tooSmall() {
		if key == "q" {
			return tea.Quit
		}
		return nil
	}
	// A note that waits behind a typed search is not cleared by its keys.
	if m.search.typing {
		return m.typeKey(msg)
	}
	m.note = ""
	if m.confirm != nil {
		return m.confirmKey(key)
	}
	switch {
	case key == "q":
		return tea.Quit
	case m.help:
		m.help = key != "?" && key != "esc"
		return nil
	}
	switch key {
	case "right", "l", "left", "h", "enter":
		m.openKey(key)
	case "up", "k", "down", "j", "g", "G":
		m.moveKey(key)
		return m.freeze()
	case "x", "X":
		m.openConfirm(key == "X")
	case "s":
		m.order = (m.order + 1) % sortOrders
		m.sortRows()
		m.settle()
	case "tab":
		m.switchView()
	case "/":
		m.search.typing = true
	case "esc":
		m.setSearch("")
	case "?":
		m.help = true
	}
	return nil
}

// apply shows a successful read.
func (m *Model) apply(start time.Time, snap Snapshot) {
	if m.baseline == nil || start.Sub(m.baseline.at) >= minSampleGap {
		m.sample(start, snap)
	}
	m.loaded = true
	m.updateMarks(start, snap.Processes)
	m.totals = snap.Totals
	m.procs = make([]Proc, len(snap.Processes))
	for i, p := range snap.Processes {
		cores, known := m.cores[p.ID]
		m.procs[i] = Proc{Process: p, Cores: cores, CPUKnown: known}
		m.procs[i].display = processName(m.procs[i])
	}
	m.capacity.keep(snap.Totals)
	m.index = newProcIndex(m.procs)
	m.rows = annotate(m.grouper.group(m.procs, m.index), m.index, m.cfg.Home)
	m.roots = buildTree(m.rows, m.index, m.cfg.Home)
	m.sortRows()
	m.settle()
}

// sample computes the CPU numbers against the baseline and replaces it.
func (m *Model) sample(start time.Time, snap Snapshot) {
	next := &cpuSample{at: start, procs: map[Identity]time.Duration{}, ticks: snap.Totals.CPU}
	for _, p := range snap.Processes {
		next.procs[p.ID] = p.CPUTime
	}

	m.cores = map[Identity]float64{}
	m.busy = nil
	if prev := m.baseline; prev != nil {
		elapsed := start.Sub(prev.at)
		for id, cpu := range next.procs {
			if before, ok := prev.procs[id]; ok {
				m.cores[id] = max(0, float64(cpu-before)/float64(elapsed))
			}
		}
		m.busy = busyFraction(prev.ticks, next.ticks)
	}
	m.baseline = next
}

// busyFraction returns nil when the two tick reads cannot be compared. The
// uint32 subtraction keeps a wrapped counter correct.
func busyFraction(before, after *CPUTicks) *float64 {
	if before == nil || after == nil {
		return nil
	}
	busy := float64(after.Busy - before.Busy)
	total := busy + float64(after.Idle-before.Idle)
	if total == 0 {
		return nil
	}
	fraction := busy / total
	return &fraction
}
