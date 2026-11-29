package top

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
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
