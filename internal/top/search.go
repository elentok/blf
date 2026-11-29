package top

import (
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// searchState is the filter of the list. It filters whenever it has text, typed
// or kept.
type searchState struct {
	text   string
	typing bool
	// closed holds the matching rows the person closed. It is apart from
	// Model.open, which clearing the search brings back.
	closed map[RowKey]bool
	// treeClosed is the same for the parents of the tree and Model.treeOpen.
	treeClosed map[Identity]bool
}

// setSearch changes the text, which opens every matching row again.
func (m *Model) setSearch(text string) {
	if text == m.search.text {
		return
	}
	m.search = searchState{text: text, typing: m.search.typing}
	m.settle()
}

// typeKey handles a key while the search is typed.
func (m *Model) typeKey(msg tea.KeyPressMsg) tea.Cmd {
	switch key := msg.String(); key {
	case "enter":
		m.search.typing = false
	case "esc":
		m.search.typing = false
		m.setSearch("")
	case "backspace":
		_, size := utf8.DecodeLastRuneInString(m.search.text)
		m.setSearch(m.search.text[:len(m.search.text)-size])
	case "up", "down":
		m.moveKey(key)
		return m.freeze()
	default:
		// Only printable keys have a text.
		m.setSearch(m.search.text + msg.Text)
	}
	return nil
}

func (m *Model) paste(text string) {
	if m.search.typing && !m.tooSmall() {
		m.setSearch(m.search.text + printable(strings.TrimRight(text, "\r\n")))
	}
}

// matches returns the processes of a row that the search shows: all of them for a
// match by the row name.
func (m Model) matches(row Row) []Proc {
	query := strings.ToLower(m.search.text)
	if contains(row.Name, query) {
		return row.Procs
	}
	var out []Proc
	for _, p := range row.Procs {
		if slices.ContainsFunc(searched(p, m.cfg.Home), func(s string) bool { return contains(s, query) }) {
			out = append(out, p)
		}
	}
	return out
}

func contains(text, lowerQuery string) bool {
	return strings.Contains(strings.ToLower(text), lowerQuery)
}

// searched are the texts of a process that a search looks in, each on its own,
// with home paths both in full and as shown.
func searched(p Proc, home string) []string {
	if !p.Yours {
		return []string{printable(p.Command)}
	}
	var args, short []string
	if len(p.Args) > 1 {
		args = p.Args[1:]
	}
	for _, arg := range args {
		short = append(short, tildeArg(arg, home))
	}
	return []string{
		processName(p),
		p.Cwd, tildePath(p.Cwd, home),
		printable(strings.Join(args, " ")), printable(strings.Join(short, " ")),
	}
}
