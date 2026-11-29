package top

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	safari     = "/Applications/Safari.app/Contents/MacOS/Safari"
	webAppExe  = "/System/Volumes/Preboot/Cryptexes/App/System/Library/CoreServices/Web App.app/Contents/MacOS/Web App"
	webContent = "/System/Library/Frameworks/WebKit.framework/XPCServices/com.apple.WebKit.WebContent.xpc/Contents/MacOS/com.apple.WebKit.WebContent"
)

// mine is a process of yours; its parent is a shell unless a test says otherwise.
func mine(pid int, path string, args ...string) Proc {
	return Proc{Process: Process{
		ID: Identity{PID: pid, Start: int64(pid)}, PPID: 500, Yours: true, Path: path, Args: args,
	}}
}

func system(pid int, path string) Proc {
	return Proc{Process: Process{ID: Identity{PID: pid, Start: int64(pid)}, PPID: 1, Path: path}}
}

// service is a process of yours under launchd that works for responsible.
func service(pid int, path string, responsible int) Proc {
	p := mine(pid, path, path)
	p.PPID, p.ResponsiblePID = 1, responsible
	return p
}

// Group groups the processes of one read, as apply does.
func (g *grouper) Group(procs []Proc) []Row { return g.group(procs, newProcIndex(procs)) }

// summary is one line per row: kind, key, name and member pids.
func summary(rows []Row) []string {
	var lines []string
	for _, r := range rows {
		kind := "yours"
		if r.Key.System {
			kind = "system"
		}
		key := "program " + r.Key.Program
		if r.Key.Bundle != "" {
			key = "bundle " + r.Key.Bundle
		}
		var pids []string
		for _, p := range r.Procs {
			pids = append(pids, fmt.Sprint(p.ID.PID))
		}
		lines = append(lines, fmt.Sprintf("%s | %s | %s | %s", kind, key, r.Name, strings.Join(pids, " ")))
	}
	return lines
}

func assertRows(t *testing.T, got []Row, want ...string) {
	t.Helper()
	if lines := summary(got); !slices.Equal(lines, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

func TestGroupingBundles(t *testing.T) {
	var g grouper
	rows := g.Group([]Proc{
		mine(30, "/Applications/Safari.app/Contents/Frameworks/Helper.app/Contents/MacOS/Helper"),
		mine(10, safari),
		mine(40, "/Users/me/Applications/Safari.app/Contents/MacOS/Safari"),
		mine(50, "/System/Library/CoreServices/Dock.app/Contents/MacOS/Dock"),
	})

	assertRows(t, rows,
		"yours | bundle /System/Library/CoreServices/Dock.app | Dock | 50",
		"yours | bundle /Applications/Safari.app | Safari | 10 30",
		"yours | bundle /Users/me/Applications/Safari.app | Safari | 40",
	)
}

func TestGroupingSystemAndYoursStaySeparate(t *testing.T) {
	noPath := system(5, "")
	noPath.Name = "launchd"
	script := system(4, "/usr/bin/python3")
	script.Args = []string{"python3", "/opt/tool.py"}

	var g grouper
	rows := g.Group([]Proc{
		mine(1, "/bin/zsh", "-zsh"),
		system(2, "/bin/zsh"),
		system(3, safari),
		script,
		noPath,
	})

	assertRows(t, rows,
		"system | program Safari | Safari | 3",
		"system | program launchd | launchd | 5",
		"system | program python3 | python3 | 4",
		"yours | program zsh | zsh | 1",
		"system | program zsh | zsh | 2",
	)
}

func TestGroupingTotals(t *testing.T) {
	known := mine(1, safari)
	known.Memory, known.Cores, known.CPUKnown = 100, 0.5, true
	other := mine(2, safari)
	other.Memory, other.Cores, other.CPUKnown = 20, 0.25, true
	fresh := mine(3, safari)
	fresh.Memory, fresh.Cores = 3, 9
	unknown := mine(4, "/bin/zsh")
	unknown.Memory = 7

	var g grouper
	rows := g.Group([]Proc{known, other, fresh, unknown})

	type totals struct {
		Name     string
		Memory   uint64
		Cores    float64
		CPUKnown bool
	}
	var got []totals
	for _, r := range rows {
		got = append(got, totals{r.Name, r.Memory, r.Cores, r.CPUKnown})
	}
	want := []totals{{"Safari", 123, 0.75, true}, {"zsh", 7, 0, false}}
	if !slices.Equal(got, want) {
		t.Errorf("totals = %+v, want %+v", got, want)
	}
}

func TestGroupingHelpers(t *testing.T) {
	appex := "/System/Library/ExtensionKit/Extensions/Share.appex/Contents/MacOS/Share"

	t.Run("join the responsible app", func(t *testing.T) {
		var g grouper
		rows := g.Group([]Proc{mine(10, safari), service(20, webContent, 10), service(21, appex, 10)})

		assertRows(t, rows, "yours | bundle /Applications/Safari.app | Safari | 10 20 21")
	})

	tests := []struct {
		name   string
		helper Proc
	}{
		{"not an xpc or appex", service(20, "/usr/libexec/helperd", 10)},
		{"parent is not launchd", func() Proc {
			p := service(20, webContent, 10)
			p.PPID = 10
			return p
		}()},
		{"works for itself", service(20, webContent, 20)},
		{"no responsible process", service(20, webContent, 0)},
		{"responsible process is gone", service(20, webContent, 99)},
		{"responsible process is not an app", service(20, webContent, 11)},
		{"responsible process is a system app", service(20, webContent, 12)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var g grouper
			rows := g.Group([]Proc{mine(10, safari), mine(11, "/bin/zsh"), system(12, safari), tc.helper})

			name := tc.helper.Path[strings.LastIndex(tc.helper.Path, "/")+1:]
			want := fmt.Sprintf("yours | program %s | %s | 20", name, name)
			if got := summary(rows); !slices.Contains(got, want) {
				t.Errorf("rows %q lack %q", got, want)
			}
		})
	}
}

func TestGroupingKeepsFirstDecision(t *testing.T) {
	var g grouper
	g.Group([]Proc{mine(10, safari), service(20, webContent, 10), service(30, webContent, 11)})

	// The app quits, and the second service's responsible pid turns into an app.
	rows := g.Group([]Proc{service(20, webContent, 10), service(30, webContent, 11), mine(11, safari)})
	rows2 := g.Group([]Proc{service(20, webContent, 10)})

	assertRows(t, rows,
		"yours | bundle /Applications/Safari.app | Safari | 11 20",
		"yours | program com.apple.WebKit.WebContent | com.apple.WebKit.WebContent | 30",
	)
	assertRows(t, rows2, "yours | bundle /Applications/Safari.app | Safari | 20")

	reused := service(20, webContent, 0)
	reused.ID.Start++
	assertRows(t, g.Group([]Proc{reused}),
		"yours | program com.apple.WebKit.WebContent | com.apple.WebKit.WebContent | 20")
}

func TestGroupingForgetsGoneProcesses(t *testing.T) {
	helper := service(20, webContent, 10)
	short := mine(30, "/bin/sleep")

	var g grouper
	g.Group([]Proc{mine(10, safari), helper, short})
	g.Group(nil)
	// The app is gone, so only the kept first decision can still join the helper.
	assertRows(t, g.Group([]Proc{helper}),
		"yours | bundle /Applications/Safari.app | Safari | 20")

	for range 5 {
		g.Group([]Proc{helper})
	}
	if _, kept := g.joined[short.ID]; kept {
		t.Errorf("entry of the gone process %v remains", short.ID)
	}
	if len(g.joined) != 1 {
		t.Errorf("entries = %d, want 1 for the running helper", len(g.joined))
	}
}

func TestGroupingSafariWebApps(t *testing.T) {
	var g grouper
	rows := g.Group([]Proc{
		mine(10, webAppExe, webAppExe, "--bundlepath", "/Users/me/Applications/gx.app"),
		mine(11, webAppExe, webAppExe, "--bundlepath", "/Users/me/Applications/Mail.app"),
		service(20, webContent, 10),
		mine(30, webAppExe, webAppExe),
		mine(31, webAppExe, webAppExe, "--bundlepath"),
	})

	assertRows(t, rows,
		"yours | bundle /Users/me/Applications/Mail.app | Mail | 11",
		"yours | bundle /System/Volumes/Preboot/Cryptexes/App/System/Library/CoreServices/Web App.app | Web App | 30 31",
		"yours | bundle /Users/me/Applications/gx.app | gx | 10 20",
	)
}

func TestGroupingProgramNames(t *testing.T) {
	named := mine(1, "")
	named.Name = "short"

	tests := []struct {
		name string
		proc Proc
		want string
	}{
		{"first argument", mine(1, "/opt/bin/node-real", "/usr/local/bin/vim", "x"), "vim"},
		{"leading dash", mine(1, "/bin/zsh", "-zsh"), "zsh"},
		{"colon title", mine(1, "/opt/nginx", "nginx: worker process"), "nginx"},
		{"cut before file name", mine(1, "/opt/sshd", "/usr/sbin/sshd: me/tty"), "sshd"},
		{"no arguments", mine(1, "/usr/bin/top"), "top"},
		{"empty argument", mine(1, "/usr/bin/top", ""), "top"},
		{"no arguments or path", named, "short"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertProgramRow(t, tc.proc, tc.want)
		})
	}
}

func assertProgramRow(t *testing.T, p Proc, want string) {
	t.Helper()
	if got := processName(p); got != want {
		t.Errorf("processName = %q, want %q", got, want)
	}
	var g grouper
	assertRows(t, g.Group([]Proc{p}), fmt.Sprintf("yours | program %s | %s | 1", want, want))
}

func TestGroupingParentAndChildNotMerged(t *testing.T) {
	child := mine(2, "/usr/bin/vim", "vim")
	child.PPID = 1000

	var g grouper
	rows := g.Group([]Proc{mine(1000, "/bin/zsh", "zsh"), child})

	assertRows(t, rows, "yours | program vim | vim | 2", "yours | program zsh | zsh | 1000")
}

func TestGroupingScriptRunners(t *testing.T) {
	tests := []struct {
		args string // split on spaces
		want string
	}{
		{"node /src/tool.js", "tool"},
		{"python3.12 /src/sync.py --fast", "sync"},
		{"Python /src/sync.py", "sync"},
		{"node20 /src/tool.js", "tool"},
		{"ruby /src/job.rb", "job"},
		{"bun /src/job.ts", "job"},
		{"deno /src/job.ts", "job"},
		{"bun run /src/job.ts", "job"},
		{"deno run --allow-net /src/job.ts", "job"},
		{"node run", "run"},
		{"node --no-warnings /src/tool.js", "tool"},
		{"node --title=x /src/tool.js", "tool"},
		{"node --title x /src/tool.js", "tool"},
		{"node -- /src/tool.js", "tool"},
		{"python -- -odd.py", "-odd"},

		{"python -W ignore /s/a.py", "a"},
		{"python -X dev /s/a.py", "a"},
		{"python --check-hash-based-pycs never /s/a.py", "a"},
		{"node -r mod /s/a.js", "a"},
		{"node --require mod /s/a.js", "a"},
		{"node --import mod /s/a.js", "a"},
		{"node --loader mod /s/a.js", "a"},
		{"node --experimental-loader mod /s/a.js", "a"},
		{"node -C dev /s/a.js", "a"},
		{"node --conditions dev /s/a.js", "a"},
		{"ruby -I lib /s/a.rb", "a"},
		{"ruby -r mod /s/a.rb", "a"},
		{"ruby -C dir /s/a.rb", "a"},
		{"ruby -E utf-8 /s/a.rb", "a"},
		{"bun -r mod /s/a.ts", "a"},
		{"bun --preload mod /s/a.ts", "a"},
		{"bun --require mod /s/a.ts", "a"},
		{"bun --cwd dir run /s/a.ts", "a"},

		{"python -m http.server 8000", "http.server"},
		{"python -m main", "main"},
		{"python -m", "python"},

		{"node /src/web/index.js", "web"},
		{"python /src/web/main.py", "web"},
		{"python /src/web/__main__.py", "web"},
		{"node /src/web/cli.js", "web"},
		{"python /src/web/app.py", "web"},
		{"node /src/web/server.js", "web"},
		{"node server.js", "project"},
		{"node api/index.js", "api"},

		{"python -c pass x.py", "python"},
		{"node -e 0 x.js", "node"},
		{"node --eval 0 x.js", "node"},
		{"node --eval=0 x.js", "node"},
		{"node -p 0 x.js", "node"},
		{"python - x.py", "python"},
		{"python3", "python3"},
		{"node --version", "node"},
		{"node --", "node"},
		{"bun run", "bun"},

		{"nodemon /src/tool.js", "nodemon"},
	}
	for _, tc := range tests {
		t.Run(tc.args, func(t *testing.T) {
			args := strings.Split(tc.args, " ")
			p := mine(1, "/opt/bin/"+args[0], args...)
			p.Cwd = "/home/me/project"

			assertProgramRow(t, p, tc.want)
		})
	}
}

func TestGroupingRunnersInBundles(t *testing.T) {
	framework := "/opt/Python.framework/Resources/Python.app/Contents/MacOS/Python"
	embedded := "/Applications/Editor.app/Contents/Resources/node"

	var g grouper
	rows := g.Group([]Proc{
		mine(1, framework, framework, "/src/sync.py"),
		mine(2, framework, framework),
		mine(3, embedded, embedded, "/src/tool.js"),
		service(4, webContent, 1),
	})

	assertRows(t, rows,
		"yours | bundle /Applications/Editor.app | Editor | 3",
		"yours | program Python | Python | 2",
		"yours | program sync | sync | 1 4",
	)
	if got := processName(mine(3, embedded, embedded, "/src/tool.js")); got != "tool" {
		t.Errorf("processName of the embedded runner = %q, want tool", got)
	}
}

var (
	keyRight = tea.KeyPressMsg{Code: tea.KeyRight}
	keyLeft  = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyL     = tea.KeyPressMsg{Code: 'l', Text: "l"}
	keyH     = tea.KeyPressMsg{Code: 'h', Text: "h"}
)

// listProc is a process with its memory and cumulative CPU time.
func listProc(p Proc, memory uint64, cpu time.Duration) Process {
	p.Memory, p.CPUTime = memory, cpu
	return p.Process
}

// listLine is a list line at 96 columns as assertList reads it. filled is the
// filled cells of the bar; 0 means the half cell of a tiny number.
func listLine(marker, name, memory string, filled int, cores string) string {
	head := cells(filled)
	if filled == 0 {
		head, filled = "╸", 1
	}
	track := strings.Repeat("─", 16-filled)
	return fmt.Sprintf("  %s%-54s%10s  %s%8s  ", marker, name, memory, head+track, cores)
}

// trackCells matches a bar track by its color, #313244 or #45475a when selected.
var trackCells = regexp.MustCompile(`\x1b\[38;2;(?:49;50;68|69;71;90)(?:;48;2;49;50;68)?m━+`)

// moreLine is a stripped "N more" line at 96 columns.
func moreLine(marker, text string) string {
	return fmt.Sprintf("  %s%-90s  ", marker, "    └ "+text)
}

const testHome = "/Users/me"

// openedList is the model after one read at testHome, with the top row open.
func openedList(t *testing.T, procs ...Process) Model {
	t.Helper()
	m, _ := newTestModel(96, 40, fakeRead{snap: Snapshot{Processes: procs}})
	m.cfg.Home = testHome
	m, _ = pressKey(deliverRead(t, m), keyRight)
	return m
}

// nameColumns are the list lines up to the memory column, without the margin and
// trailing spaces. Blank lines are dropped.
func nameColumns(m Model) []string {
	var out []string
	for _, line := range body(screenLines(m))[listStart:] {
		if line != "" {
			out = append(out, strings.TrimRight(string([]rune(line)[4:58]), " "))
		}
	}
	return out
}

func assertNames(t *testing.T, m Model, want ...string) {
	t.Helper()
	if got := nameColumns(m); !slices.Equal(got, want) {
		t.Errorf("names:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// child is p started by parent, with its memory.
func child(p Proc, parent int, memory uint64) Process {
	p.PPID = parent
	return listProc(p, memory, 0)
}

const kitty = "/Applications/kitty.app/Contents/MacOS/kitty"

func TestGroupingOwnerNotes(t *testing.T) {
	tests := []struct {
		name  string
		procs []Process
		want  []string
	}{
		{"under the highest ancestor", []Process{
			child(mine(10, kitty), 1, 900*mb),
			child(mine(11, "/bin/zsh"), 10, 20*mb),
			child(mine(12, "/opt/bin/tool"), 11, 10*mb),
		}, []string{"  kitty", "  zsh  under kitty", "  tool  under kitty"}},
		{"directly under launchd, with launchd listed", []Process{
			child(system(1, "/sbin/launchd"), 0, 30*mb),
			child(mine(10, "/opt/bin/tool"), 1, 10*mb),
		}, []string{"  launchd  system", "  tool"}},
		{"owner in the same row", []Process{
			child(mine(10, "/opt/bin/pair"), 1, 20*mb),
			child(mine(11, "/opt/bin/pair"), 10, 10*mb),
		}, []string{"▾ pair  2", "    ├ pair", "    └ pair"}},
		{"system owner", []Process{
			child(system(10, "/usr/sbin/sshd"), 1, 30*mb),
			child(mine(11, "/opt/bin/tool"), 10, 10*mb),
		}, []string{"  sshd  system", "  tool  under sshd"}},
		{"all processes share an owner name", []Process{
			child(mine(10, kitty), 1, 900*mb),
			child(mine(20, kitty), 1, 1*mb),
			child(mine(11, "/opt/bin/tool"), 10, 20*mb),
			child(mine(21, "/opt/bin/tool"), 20, 10*mb),
		}, []string{"▾ kitty  2", "    ├ kitty", "    └ kitty", "▸ tool  2  under kitty"}},
		{"closed row with different owners", []Process{
			child(mine(10, kitty), 1, 900*mb),
			child(mine(11, "/opt/bin/tool"), 10, 20*mb),
			child(mine(12, "/opt/bin/tool"), 1, 10*mb),
		}, []string{"  kitty", "▸ tool  2"}},
		{"open row with different owners", []Process{
			child(mine(10, kitty), 1, 1*mb),
			child(mine(11, "/opt/bin/tool"), 10, 900*mb),
			child(mine(12, "/opt/bin/tool"), 1, 10*mb),
		}, []string{"▾ tool  2", "    ├ tool  under kitty", "    └ tool", "  kitty"}},
		{"open row hides the shared owner note", []Process{
			child(mine(10, kitty), 1, 1*mb),
			child(mine(11, "/opt/bin/tool"), 10, 900*mb),
			child(mine(12, "/opt/bin/tool"), 10, 10*mb),
		}, []string{"▾ tool  2", "    ├ tool  under kitty", "    └ tool  under kitty", "  kitty"}},
		{"unlisted parent is a top process, and a loop ends", []Process{
			child(mine(11, "/opt/bin/orphan"), 999, 40*mb),
			child(mine(12, "/opt/bin/self"), 12, 30*mb),
			child(mine(13, "/opt/bin/ping"), 14, 20*mb),
			child(mine(14, "/opt/bin/pong"), 13, 10*mb),
		}, []string{"  orphan", "  self", "  ping  under pong", "  pong  under ping"}},
		{"note is cut before the name", []Process{
			child(mine(10, "/opt/bin/"+strings.Repeat("o", 40)), 1, 20*mb),
			child(mine(11, "/opt/bin/"+strings.Repeat("n", 40)), 10, 10*mb),
		}, []string{"  " + strings.Repeat("o", 40), "  " + strings.Repeat("n", 40) + "  under ooo…"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertNames(t, openedList(t, tt.procs...), tt.want...)
		})
	}
}

func TestGroupingFolderNotes(t *testing.T) {
	const mail = "/Contents/MacOS/Mail"
	webApp := mine(30, webAppExe, webAppExe, "--bundlepath", testHome+"/Applications/Mail.app")
	m := openedList(t,
		child(mine(10, "/Applications/Mail.app"+mail), 1, 900*mb),
		child(mine(11, "/Applications/Mail.app"+mail), 40, 800*mb),
		child(webApp, 1, 20*mb),
		child(mine(40, "/opt/bin/Mail"), 1, 10*mb),
	)

	assertNames(t, m,
		"▾ Mail  2  /Applications",
		"    ├ Mail",
		"    └ Mail  under Mail",
		"  Mail  ~/Applications",
		"  Mail",
	)
}

func TestGroupingProcessLines(t *testing.T) {
	process := func(pid int, path, cwd string, memory uint64, args ...string) Process {
		p := mine(pid, path, args...)
		p.Cwd = cwd
		return listProc(p, memory, 0)
	}
	t.Run("program row", func(t *testing.T) {
		m := openedList(t,
			process(1, "/opt/bin/node", testHome+"/dev", 30*mb, "node", testHome+"/dev/watch.js", "--out="+testHome),
			process(2, "/opt/bin/node", "/mnt"+testHome, 20*mb, "node", "watch.js", "a\nb\tc\x1b[1m"),
			process(3, "/opt/bin/watch", testHome, 10*mb, "watch", testHome+"x", "/mnt"+testHome),
		)
		assertNames(t, m,
			"▾ watch  3",
			"    ├ ~/dev  ~/dev/watch.js --out=~",
			"    ├ /mnt/Users/me  watch.js a b c [1m",
			"    └ ~  /Users/mex /mnt/Users/me",
		)
	})
	t.Run("app bundle row names every process", func(t *testing.T) {
		m := openedList(t,
			process(1, kitty, "/", 30*mb, kitty, "--single"),
			process(2, kitty, "", 20*mb, kitty),
		)
		assertNames(t, m, "▾ kitty  2", "    ├ kitty  /  --single", "    └ kitty")
	})
	t.Run("cuts arguments, then the folder", func(t *testing.T) {
		long := strings.Repeat("a", 60)
		wide := strings.Repeat("界", 30)
		m := openedList(t,
			process(1, "/opt/bin/cut", "/src", 30*mb, "cut", long),
			process(2, "/opt/bin/cut", "/"+long, 20*mb, "cut", "arg"),
			process(3, "/opt/bin/cut", "/src", 10*mb, "cut", wide),
		)
		lines := screenLines(m)[listStart+1:]
		for i, want := range []string{
			"    ├ /src  " + strings.Repeat("a", 41) + "…",
			"    ├ /" + strings.Repeat("a", 46) + "…",
			"    └ /src  " + strings.Repeat("界", 20) + "…",
		} {
			if got := strings.TrimSpace(lines[i]); !strings.HasPrefix(got, strings.TrimSpace(want)) {
				t.Errorf("line %d = %q, want %q", i, got, want)
			}
			if got := ansi.StringWidth(lines[i]); got != 96 {
				t.Errorf("line %d width = %d, want 96", i, got)
			}
		}
	})
	t.Run("note keeps its place after cut arguments", func(t *testing.T) {
		p := mine(11, "/opt/bin/cut", "cut", strings.Repeat("a", 60))
		p.Cwd = "/src"
		m := openedList(t,
			child(mine(10, kitty), 1, 1*mb),
			child(p, 10, 900*mb),
			child(mine(12, "/opt/bin/cut"), 10, 10*mb),
		)
		want := "    ├ /src  " + strings.Repeat("a", 28) + "…  under kitty"
		if got := nameColumns(m)[1]; got != want {
			t.Errorf("line = %q, want %q", got, want)
		}
	})
	t.Run("two spaces do not end the first part", func(t *testing.T) {
		folder := "/my  " + strings.Repeat("f", 38)
		p := mine(11, "/opt/bin/cut")
		p.Cwd = folder
		m := openedList(t,
			child(mine(10, kitty), 1, 1*mb),
			child(p, 10, 900*mb),
			child(mine(12, "/opt/bin/cut"), 10, 10*mb),
		)
		// The note gives way to the whole folder.
		want := "    ├ " + folder + "  un…"
		if got := nameColumns(m)[1]; got != want {
			t.Errorf("line = %q, want %q", got, want)
		}
		if styled := subStyle.Render(folder); !strings.Contains(m.View().Content, styled) {
			t.Errorf("missing %q in %q", styled, m.View().Content)
		}
	})
}

func TestGroupingNoteStyles(t *testing.T) {
	m := openedList(t,
		child(mine(10, kitty), 1, 1*mb),
		child(mine(11, "/opt/bin/tool"), 10, 900*mb),
		child(mine(12, "/opt/bin/tool"), 10, 10*mb),
	)
	content := m.View().Content
	for name, styled := range map[string]string{
		"note":  dimStyle.Render("  under kitty"),
		"guide": fg("#45475a").Render("├ "),
		"last":  fg("#45475a").Render("└ "),
	} {
		if !strings.Contains(content, styled) {
			t.Errorf("%s: missing %q in %q", name, styled, content)
		}
	}
}

// listStart is the first screen line of the list.
const listStart = 7

// assertList compares the list lines, with bar tracks shown as "─".
func assertList(t *testing.T, m Model, want ...string) {
	t.Helper()
	marked := trackCells.ReplaceAllStringFunc(m.View().Content, func(s string) string {
		return strings.ReplaceAll(s, "━", "─")
	})
	got := body(strings.Split(ansi.Strip(marked), "\n"))[listStart:]
	if !slices.Equal(got, want) {
		t.Errorf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// listModel is a model at 96 by 40 after one read of the processes.
func listModel(t *testing.T, procs ...Process) Model {
	t.Helper()
	m, _ := newTestModel(96, 40, fakeRead{snap: Snapshot{Processes: procs}})
	return deliverRead(t, m)
}

// workers are n processes of one program, of 100 MB steps, smallest pid biggest.
func workers(n int) []Process {
	var procs []Process
	for i := range n {
		procs = append(procs, listProc(mine(i+1, "/opt/bin/worker"), uint64(n-i)*100*mb, 0))
	}
	return procs
}

func TestGroupingScreenLayout(t *testing.T) {
	for _, width := range []int{96, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m, _ := newTestModel(width, 30, fakeRead{snap: headerData(0, 0)})
			m = deliverRead(t, m)
			lines := body(screenLines(m))
			if len(lines) != listStart {
				t.Fatalf("lines = %q", lines)
			}
			nameWidth := width - 42
			left, sortName := "  Grouped   Tree", "sorted by impact"
			heading := fmt.Sprintf("    %-*s    MEMORY%18s   CORES  ", nameWidth, "APP", "")
			want := []string{
				"",
				left + strings.Repeat(" ", width-len(left)-len(sortName)-2) + sortName + "  ",
				"",
				heading,
			}
			if !slices.Equal(lines[3:], want) {
				t.Errorf("lines:\n%q\nwant:\n%q", lines[3:], want)
			}
			content := m.View().Content
			for _, styled := range []string{
				fg(colorLavender).Bold(true).Underline(true).Render("Grouped"),
				dimStyle.Render("Tree"),
				dimStyle.Render(sortName),
				// Each column heading is styled on its own; none is sorted by.
				dimStyle.Render(fmt.Sprintf("    %-*s", nameWidth, "APP")),
				dimStyle.Render("    MEMORY"),
				dimStyle.Render("   CORES"),
			} {
				if !strings.Contains(content, styled) {
					t.Errorf("missing %q in %q", styled, content)
				}
			}
		})
	}
}

func TestGroupingScreenRows(t *testing.T) {
	long := "/opt/bin/" + strings.Repeat("x", 60)
	m := listModel(t,
		listProc(mine(1, "/opt/bin/small"), 100*mb, 0),
		listProc(mine(2, "/opt/bin/pair"), 600*mb, 0),
		listProc(mine(3, "/opt/bin/pair"), 200*mb, 0),
		listProc(mine(4, long), 400*mb, 0),
		listProc(mine(5, long), 1, 0),
	)

	assertList(t, m,
		listLine("▌ ", "▸ pair  2", "800 MB", 16, "…"),
		"",
		listLine("  ", "▸ "+strings.Repeat("x", 48)+"…  2", "400 MB", 8, "…"),
		"",
		listLine("  ", "  small", "100 MB", 2, "…"),
	)
	content := m.View().Content
	for name, styled := range map[string]string{
		"arrow":  subStyle.Render("▸ "),
		"name":   boldStyle.Render("small"),
		"count":  dimStyle.Render("  2"),
		"memory": fg(colorText).Bold(true).Render("    100 MB"),
		"bar":    bar(100.0/800, 16, lavenderStyle),
	} {
		if !strings.Contains(content, styled) {
			t.Errorf("%s: missing %q in %q", name, styled, content)
		}
	}
}

func TestGroupingScreenSelectedLine(t *testing.T) {
	m := listModel(t,
		listProc(mine(1, "/opt/bin/big"), 800*mb, 0),
		listProc(mine(2, "/opt/bin/small"), 400*mb, 0),
	)
	line := strings.Split(selectLine(m, 1).View().Content, "\n")[listStart+2]

	if got := ansi.StringWidth(line); got != 96 {
		t.Errorf("width = %d, want 96", got)
	}
	// 48;2;49;50;68 is the background #313244.
	for segment := range strings.SplitSeq(line, "\x1b[m") {
		if ansi.Strip(segment) != "" && !strings.Contains(segment, "48;2;49;50;68") {
			t.Errorf("segment without the selected background: %q", segment)
		}
	}
	onSelected := func(color string) lipgloss.Style { return fg(color).Background(lipgloss.Color(colorSurface0)) }
	for name, styled := range map[string]string{
		"marker": onSelected(colorLavender).Render("▌ "),
		"fill":   onSelected(colorLavender).Render(cells(8)),
		"track":  onSelected("#45475a").Render(cells(8)),
	} {
		if !strings.Contains(line, styled) {
			t.Errorf("%s: missing %q in %q", name, styled, line)
		}
	}
	if strings.Contains(strings.Split(selectLine(m, 1).View().Content, "\n")[listStart], "48;2;49;50;68") {
		t.Error("a line that is not selected has the background")
	}
}

func TestGroupingScreenOrder(t *testing.T) {
	m := listModel(t,
		listProc(mine(1, "/opt/bin/beta"), 100*mb, 0),
		listProc(mine(2, "/opt/bin/alpha"), 100*mb, 0),
		listProc(mine(5, "/Applications/Ed.app/Contents/MacOS/zed"), 100*mb, 0),
		listProc(mine(4, "/Applications/Ed.app/Contents/MacOS/zed"), 100*mb, 0),
		listProc(mine(3, "/Applications/Ed.app/Contents/MacOS/ant"), 100*mb, 0),
		listProc(mine(6, "/Applications/Ed.app/Contents/MacOS/zed"), 200*mb, 0),
	)
	m, _ = pressKey(m, keyRight)

	var names []string
	for _, line := range m.lines() {
		if line.kind == processLine {
			names = append(names, fmt.Sprint(line.proc.ID.PID))
		} else {
			names = append(names, line.row.Name)
		}
	}
	want := []string{"Ed", "6", "3", "4", "5", "alpha", "beta"}
	if !slices.Equal(names, want) {
		t.Errorf("order = %q, want %q", names, want)
	}
}

func TestGroupingScreenCutToHeight(t *testing.T) {
	var procs []Process
	for i := range 10 {
		procs = append(procs, listProc(mine(i+1, fmt.Sprintf("/opt/bin/p%d", i)), 100*mb, 0))
	}
	m, _ := newTestModel(96, 16, fakeRead{snap: Snapshot{Processes: procs}})
	m = deliverRead(t, m)

	// The sixteenth line is left for the help line.
	want := []string{listLine("▌ ", "  p0", "100 MB", 16, "…")}
	for i := 1; i < 7; i++ {
		want = append(want, listLine("  ", fmt.Sprintf("  p%d", i), "100 MB", 16, "…"))
	}
	assertList(t, m, append(want, "    ↓ 3 more")...)
}

func TestGroupingScreenProcessLines(t *testing.T) {
	m := listModel(t, workers(2)...)
	m, _ = pressKey(m, keyRight)

	assertList(t, m,
		listLine("▌ ", "▾ worker  2", "300 MB", 16, "…"),
		listLine("  ", "    ├ worker", "200 MB", 11, "…"),
		listLine("  ", "    └ worker", "100 MB", 5, "…"),
	)
	// The last line is selected, so the others have no background.
	content := selectLine(m, 2).View().Content
	for name, styled := range map[string]string{
		"arrow":  subStyle.Render("▾ "),
		"label":  subStyle.Render("worker"),
		"memory": subStyle.Render("    200 MB"),
		"bar":    bar(200.0/300, 16, fg("#585b70")),
	} {
		if !strings.Contains(content, styled) {
			t.Errorf("%s: missing %q in %q", name, styled, content)
		}
	}
}

func TestGroupingScreenMore(t *testing.T) {
	procs := workers(6)
	m := listModel(t, procs...)
	m, _ = pressKey(m, keyRight)

	top := []string{
		listLine("  ", "    ├ worker", "600 MB", 5, "…"),
		listLine("  ", "    ├ worker", "500 MB", 4, "…"),
		listLine("  ", "    ├ worker", "400 MB", 3, "…"),
		listLine("  ", "    ├ worker", "300 MB", 2, "…"),
		listLine("  ", "    ├ worker", "200 MB", 2, "…"),
	}
	closed := listLine("▌ ", "▸ worker  6", "2.1 GB", 16, "…")
	open := listLine("▌ ", "▾ worker  6", "2.1 GB", 16, "…")
	assertList(t, m, slices.Concat([]string{open}, top, []string{moreLine("  ", "1 more · 100 MB")})...)
	if want := dimStyle.Render("1 more · 100 MB"); !strings.Contains(m.View().Content, want) {
		t.Errorf("more line is not dim: %q", m.View().Content)
	}

	for name, key := range map[string]tea.KeyPressMsg{"right": keyRight, "l": keyL, "enter": keyEnter} {
		t.Run(name, func(t *testing.T) {
			m := listModel(t, procs...)
			m, _ = pressKey(m, keyRight)
			m, _ = pressKey(selectLine(m, 6), key)
			rest := listLine("▌ ", "    └ worker", "100 MB", 1, "…")
			unselected := listLine("  ", "▾ worker  6", "2.1 GB", 16, "…")
			assertList(t, m, slices.Concat([]string{unselected}, top, []string{rest})...)

			m, _ = pressKey(selectLine(m, 0), keyLeft)
			assertList(t, m, closed)
			m, _ = pressKey(m, keyRight)
			assertList(t, m, slices.Concat([]string{open}, top, []string{moreLine("  ", "1 more · 100 MB")})...)
		})
	}
}

func TestGroupingScreenMoreSumsHiddenMemory(t *testing.T) {
	m := listModel(t, workers(8)...)
	m, _ = pressKey(m, keyRight)

	lines := body(screenLines(m))
	if got, want := lines[len(lines)-1], moreLine("  ", "3 more · 600 MB"); got != want {
		t.Errorf("last line = %q, want %q", got, want)
	}
}

func TestGroupingScreenOpenAndCloseKeys(t *testing.T) {
	// Lines of an open row of 6: the row, 5 processes, "1 more".
	tests := []struct {
		name     string
		open     bool
		line     int
		key      tea.KeyPressMsg
		wantOpen bool
		wantLine int
	}{
		{"right opens", false, 0, keyRight, true, 0},
		{"l opens", false, 0, keyL, true, 0},
		{"enter opens", false, 0, keyEnter, true, 0},
		{"right never closes", true, 0, keyRight, true, 0},
		{"l never closes", true, 0, keyL, true, 0},
		{"left closes", true, 0, keyLeft, false, 0},
		{"h closes", true, 0, keyH, false, 0},
		{"enter closes", true, 0, keyEnter, false, 0},
		{"left on a closed row", false, 0, keyLeft, false, 0},
		{"left on a process", true, 3, keyLeft, false, 0},
		{"h on a process", true, 3, keyH, false, 0},
		{"enter on a process", true, 3, keyEnter, true, 3},
		{"right on a process", true, 3, keyRight, true, 3},
		{"left on more", true, 6, keyLeft, false, 0},
		{"h on more", true, 6, keyH, false, 0},
	}
	// A bigger row above, so the closed row is not at the top.
	procs := append(workers(6), listProc(mine(100, "/opt/bin/first"), 4*gb, 0))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := selectLine(listModel(t, procs...), 1)
			if tt.open {
				m, _ = pressKey(m, keyRight)
			}
			m, _ = pressKey(selectLine(m, 1+tt.line), tt.key)

			want := 2
			if tt.wantOpen {
				want = 8
			}
			if got := len(m.lines()); got != want {
				t.Errorf("lines = %d, want %d", got, want)
			}
			if m.selected != 1+tt.wantLine {
				t.Errorf("selected = %d, want %d", m.selected, 1+tt.wantLine)
			}
		})
	}
}

func TestGroupingScreenOneProcessDoesNotOpen(t *testing.T) {
	m := listModel(t, workers(1)...)
	for _, key := range []tea.KeyPressMsg{keyRight, keyEnter} {
		m, _ = pressKey(m, key)
		assertList(t, m, listLine("▌ ", "  worker", "100 MB", 16, "…"))
	}
}

func TestGroupingScreenKeysWithoutRows(t *testing.T) {
	m := listModel(t)
	for _, key := range []tea.KeyPressMsg{keyRight, keyLeft, keyEnter} {
		m, _ = pressKey(m, key)
	}
	if got := len(body(screenLines(m))); got != listStart {
		t.Errorf("screen lines = %d, want %d", got, listStart)
	}
}

func TestGroupingScreenOpenKeptAcrossReads(t *testing.T) {
	// The other row becomes the biggest, so the open row moves down.
	other := listProc(mine(100, "/opt/bin/other"), mb, 0)
	grown := other
	grown.Memory = 4 * gb
	m, clock := newTestModel(96, 40,
		fakeRead{snap: Snapshot{Processes: append(workers(2), other)}},
		fakeRead{snap: Snapshot{Processes: append(workers(2), grown)}},
	)
	m, _ = pressKey(deliverRead(t, m), keyRight)
	clock.Advance(2 * time.Second)
	m = deliverRead(t, m)

	assertList(t, m,
		listLine("  ", "  other", "4.0 GB", 16, "·"),
		"",
		// Opening started following, so the selection moved with the row.
		listLine("▌ ", "▾ worker  2", "300 MB", 1, "·"),
		listLine("  ", "    ├ worker", "200 MB", 1, "·"),
		listLine("  ", "    └ worker", "100 MB", 0, "·"),
	)
}

func TestGroupingScreenCores(t *testing.T) {
	tests := []struct {
		cores float64
		text  string
		style lipgloss.Style
	}{
		{0.04, "·", dimStyle},
		{0.05, "0.1", fg(colorText)},
		{0.25, "0.2", fg(colorYellow)},
		{0.7, "0.7", fg(colorRed)},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.cores), func(t *testing.T) {
			p := listProc(mine(1, "/opt/bin/busy"), 100*mb, 0)
			later := p
			later.CPUTime = time.Duration(tt.cores * float64(2*time.Second))
			m := twoReads(t, Snapshot{Processes: []Process{p}}, Snapshot{Processes: []Process{later}})

			assertList(t, m, listLine("▌ ", "  busy", "100 MB", 16, tt.text))
			selected := tt.style.Background(lipgloss.Color(colorSurface0))
			want := selected.Render(fmt.Sprintf("%8s", tt.text))
			if !strings.Contains(m.View().Content, want) {
				t.Errorf("cores missing %q in %q", want, m.View().Content)
			}
		})
	}
}

func TestGroupingModelRebuildsRows(t *testing.T) {
	app := mine(10, safari).Process
	helper := service(20, webContent, 10).Process
	m, clock := newTestModel(80, 24,
		fakeRead{snap: Snapshot{Processes: []Process{app, helper}}},
		fakeRead{snap: Snapshot{Processes: []Process{helper}}},
	)

	m = deliverRead(t, m)
	assertRows(t, m.rows, "yours | bundle /Applications/Safari.app | Safari | 10 20")

	clock.Advance(time.Second)
	m = deliverRead(t, m)
	assertRows(t, m.rows, "yours | bundle /Applications/Safari.app | Safari | 20")
}
