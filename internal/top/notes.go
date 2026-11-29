package top

import (
	"cmp"
	"path/filepath"
	"strings"
	"unicode"
)

const systemNote = "system"

// annotate fills in the notes of the rows and of their processes.
func annotate(rows []Row, home string) []Row {
	byPID := map[int]Proc{}
	rowOf := map[int]*Row{}
	sameName := map[string]int{} // your app bundle rows
	for i := range rows {
		for _, p := range rows[i].Procs {
			byPID[p.ID.PID] = p
			rowOf[p.ID.PID] = &rows[i]
		}
		if rows[i].Key.Bundle != "" {
			sameName[rows[i].Name]++
		}
	}
	for i := range rows {
		row := &rows[i]
		for j := range row.Procs {
			p := &row.Procs[j]
			if row.Key.System {
				p.Note = systemNote
			} else if owner := rowOf[ownerPID(*p, byPID)]; owner.Key != row.Key {
				p.Note = "under " + owner.Name
			}
		}
		row.Note = sharedNote(row.Procs)
		if row.Key.System {
			row.OpenNote = systemNote
		} else if row.Key.Bundle != "" && sameName[row.Name] > 1 {
			row.Folder = tildePath(filepath.Dir(row.Key.Bundle), home)
			row.Note, row.OpenNote = row.Folder, row.Folder
		}
	}
	return rows
}

// ownerPID is the highest ancestor of p below launchd, or p itself. A parent
// that is not listed ends the walk, and so does a loop.
func ownerPID(p Proc, byPID map[int]Proc) int {
	seen := map[int]bool{p.ID.PID: true}
	for {
		parent, listed := byPID[p.PPID]
		if !listed || p.PPID == 1 || seen[p.PPID] {
			return p.ID.PID
		}
		seen[p.PPID] = true
		p = parent
	}
}

// sharedNote is the note that every process has, or "".
func sharedNote(procs []Proc) string {
	for _, p := range procs {
		if p.Note != procs[0].Note {
			return ""
		}
	}
	return procs[0].Note
}

// processText is what a process line says, in parts: for yours the name where the
// row name does not tell it, the folder and the arguments.
func processText(row Row, p Proc, home string) []string {
	name := printable(processName(p))
	if !p.Yours {
		return []string{cmp.Or(printable(p.Command), name)}
	}
	parts := processParts(p, home)
	if row.Key.Bundle == "" && processName(p) == row.Name {
		parts = parts[1:]
	}
	// A process with nothing to tell still needs a line that says what it is.
	if joinParts(parts) == "" {
		return []string{name}
	}
	return parts
}

// processParts are the name, the folder and the arguments of a process, the last
// two only if it has them.
func processParts(p Proc, home string) []string {
	parts := append([]string{processName(p)}, folderAndArgs(p, home)...)
	for i := range parts {
		parts[i] = printable(parts[i])
	}
	return parts
}

// joinParts renders the parts of a line. A part may hold the gap itself, so the
// joined text is never split again.
func joinParts(parts []string) string { return strings.Join(parts, "  ") }

// folderAndArgs are the working folder and the arguments of a process, each only
// if it has them.
func folderAndArgs(p Proc, home string) []string {
	var parts []string
	if p.Cwd != "" {
		parts = append(parts, tildePath(p.Cwd, home))
	}
	if len(p.Args) > 1 {
		args := make([]string, len(p.Args)-1)
		for i, arg := range p.Args[1:] {
			args[i] = tildeArg(arg, home)
		}
		parts = append(parts, strings.Join(args, " "))
	}
	return parts
}

// printable keeps a text on one screen line.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}

func tildePath(path, home string) string {
	if home == "" || home == "/" {
		return path
	}
	if rest, found := strings.CutPrefix(path, home); found && (rest == "" || rest[0] == '/') {
		return "~" + rest
	}
	return path
}

// tildeArg also shortens a home path that follows "=", as in "--dir=/Users/me".
func tildeArg(arg, home string) string {
	if option, value, found := strings.Cut(arg, "="); found && strings.HasPrefix(option, "-") {
		return option + "=" + tildePath(value, home)
	}
	return tildePath(arg, home)
}
