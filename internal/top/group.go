package top

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// RowKey tells app rows apart.
type RowKey struct {
	System  bool
	Bundle  string // bundle path, "" for a program row
	Program string // program name, "" for a bundle row
}

// Row is one app or program with its processes.
type Row struct {
	Key      RowKey
	Name     string
	Procs    []Proc
	Memory   uint64  // sum of members
	Cores    float64 // sum of members with a known CPU
	CPUKnown bool    // false when no member has a known CPU
	Note     string  // of the closed row, set by annotate
	OpenNote string  // of the open row
	Folder   string  // of the bundle, only where two app rows share a name
}

func (k RowKey) name() string {
	if k.Bundle != "" {
		return bundleName(k.Bundle)
	}
	return k.Program
}

func bundleName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".app")
}

// grouper turns processes into rows. It lives as long as the model, because a
// helper keeps its row after its app is gone.
type grouper struct {
	// joined holds the first answer for each of your processes outside every
	// .app.
	joined map[Identity]decision
	reads  int
}

type decision struct {
	row  *RowKey // of the app the process helps, nil for none
	seen int     // the last read that had the process
}

// forgetAfter is how many reads in a row must miss a process before its
// decision is dropped: one read can miss a process that is still running.
const forgetAfter = 3

// Group returns the rows ordered by name, system flag and bundle path, each with
// its members ordered by pid.
func (g *grouper) Group(procs []Proc) []Row {
	g.reads++
	byPID := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPID[p.ID.PID] = p
	}
	rows := map[RowKey]*Row{}
	for _, p := range procs {
		key := g.rowKey(p, byPID)
		row := rows[key]
		if row == nil {
			row = &Row{Key: key, Name: key.name()}
			rows[key] = row
		}
		row.Procs = append(row.Procs, p)
		row.Memory += p.Memory
		if p.CPUKnown {
			row.Cores += p.Cores
			row.CPUKnown = true
		}
	}
	maps.DeleteFunc(g.joined, func(_ Identity, d decision) bool { return g.reads-d.seen >= forgetAfter })

	sorted := make([]Row, 0, len(rows))
	for _, row := range rows {
		slices.SortFunc(row.Procs, func(a, b Proc) int { return cmp.Compare(a.ID.PID, b.ID.PID) })
		sorted = append(sorted, *row)
	}
	slices.SortFunc(sorted, func(a, b Row) int {
		return cmp.Or(
			strings.Compare(a.Name, b.Name),
			compareBool(a.Key.System, b.Key.System),
			strings.Compare(a.Key.Bundle, b.Key.Bundle),
		)
	})
	return sorted
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

func (g *grouper) rowKey(p Proc, byPID map[int]Proc) RowKey {
	if !p.Yours {
		return RowKey{System: true, Program: processName(p)}
	}
	if outermostApp(p.Path) != "" {
		return appKey(p)
	}
	d, decided := g.joined[p.ID]
	if !decided {
		d.row = helpedApp(p, byPID)
		if g.joined == nil {
			g.joined = map[Identity]decision{}
		}
	}
	d.seen = g.reads
	g.joined[p.ID] = d
	if d.row != nil {
		return *d.row
	}
	return RowKey{Program: processName(p)}
}

// helpedApp returns the row of the app that p, a service outside every .app,
// works for, or nil.
func helpedApp(p Proc, byPID map[int]Proc) *RowKey {
	if p.PPID != 1 || p.ResponsiblePID == p.ID.PID || !inBundle(p.Path, ".xpc", ".appex") {
		return nil
	}
	app, found := byPID[p.ResponsiblePID]
	// A system app's row is a system row, which your process cannot be in.
	if p.ResponsiblePID == 0 || !found || !app.Yours || outermostApp(app.Path) == "" {
		return nil
	}
	key := appKey(app)
	return &key
}

// appKey is the row of your process whose executable is inside a .app.
func appKey(p Proc) RowKey {
	bundle := outermostApp(p.Path)
	if isWebApp(p.Path) {
		if i := slices.Index(p.Args, "--bundlepath"); i >= 0 && i+1 < len(p.Args) {
			bundle = filepath.Clean(p.Args[i+1])
		}
	}
	// Python.app and its like are only the runner's wrapper, not an app.
	if runnerName(bundleName(bundle)) != "" && runnerName(programName(p)) != "" {
		return RowKey{Program: processName(p)}
	}
	return RowKey{Bundle: bundle}
}

func isWebApp(path string) bool {
	return strings.HasPrefix(path, "/System/") && strings.Contains(path, "/CoreServices/Web App.app/")
}

// outermostApp returns the path of the first .app that holds the file, or "".
func outermostApp(path string) string {
	if i := strings.Index(path, ".app/"); i >= 0 {
		return path[:i+len(".app")]
	}
	return ""
}

func inBundle(path string, extensions ...string) bool {
	return slices.ContainsFunc(extensions, func(ext string) bool { return strings.Contains(path, ext+"/") })
}

// processName is the script name of a script runner of yours, and the program
// name of every other process.
func processName(p Proc) string {
	// A system process is named by its executable alone.
	if !p.Yours {
		return executableName(p)
	}
	program := programName(p)
	if runner := runnerName(program); runner != "" {
		if script := scriptName(runner, p); script != "" {
			return script
		}
	}
	return program
}

func executableName(p Proc) string {
	if p.Path == "" {
		return p.Name
	}
	return filepath.Base(p.Path)
}

func programName(p Proc) string {
	if len(p.Args) > 0 {
		title, _, _ := strings.Cut(p.Args[0], ": ")
		if name := strings.TrimPrefix(filepath.Base(title), "-"); title != "" && name != "" {
			return name
		}
	}
	return executableName(p)
}

// valueOptions lists, per script runner, the options that take the next argument.
var valueOptions = map[string][]string{
	"python": {"-W", "-X", "--check-hash-based-pycs"},
	"node":   {"-r", "--require", "--import", "--loader", "--experimental-loader", "-C", "--conditions", "--title"},
	"ruby":   {"-I", "-r", "-C", "-E"},
	"bun":    {"-r", "--preload", "--require", "--cwd"},
	"deno":   nil,
}

// runnerName returns the script runner that a program name stands for, or "".
func runnerName(program string) string {
	name := strings.TrimRight(strings.ToLower(program), "0123456789.")
	if _, ok := valueOptions[name]; ok {
		return name
	}
	return ""
}

// scriptName names what a runner runs, or returns "" for inline code and for no
// script.
func scriptName(runner string, p Proc) string {
	skipRun := runner == "bun" || runner == "deno"
	options := true
	for i := 1; i < len(p.Args); i++ {
		arg := p.Args[i]
		if options && strings.HasPrefix(arg, "-") {
			option, _, _ := strings.Cut(arg, "=")
			switch {
			case arg == "--":
				options = false
			case arg == "-" || slices.Contains([]string{"-c", "-e", "--eval", "-p"}, option):
				return ""
			case arg == "-m" && runner == "python":
				if i+1 < len(p.Args) {
					return p.Args[i+1]
				}
				return ""
			case slices.Contains(valueOptions[runner], arg):
				i++
			}
			continue
		}
		if skipRun && arg == "run" {
			skipRun = false
			continue
		}
		return fileScriptName(arg, p.Cwd)
	}
	return ""
}

// fileScriptName is the file name without extension, or the folder's name when
// the file name says nothing about the script.
func fileScriptName(script, cwd string) string {
	if script == "" {
		return ""
	}
	base := filepath.Base(script)
	name := cmp.Or(strings.TrimSuffix(base, filepath.Ext(base)), base)
	switch name {
	case "index", "main", "__main__", "cli", "app", "server":
		if !filepath.IsAbs(script) {
			script = filepath.Join(cwd, script)
		}
		// An unknown working folder can leave a relative script with no folder.
		if folder := filepath.Base(filepath.Dir(script)); folder != "." && folder != "/" {
			return folder
		}
	}
	return name
}
