package ui

import (
	"fmt"
	"slices"

	"github.com/charmbracelet/x/ansi"
)

// doomed reports whether the confirmation open now deletes f
func (m Model) doomed(f File) bool {
	return m.state.Confirming() && slices.Contains(m.state.confirmation.files, f)
}

// anyDoomed reports whether the confirmation open now deletes one of files
func (m Model) anyDoomed(files []File) bool {
	return slices.ContainsFunc(files, m.doomed)
}

// rowDoomed reports whether a row stays bright while the confirmation is
// open: a file it deletes, or a fold or a day heading with one in it
func (m Model) rowDoomed(r row) bool {
	if r.kind == rowFile {
		return m.doomed(r.file)
	}
	return m.anyDoomed(r.files)
}

// dimmed draws s again in the dimmed color, dropping its own styles, for
// what the confirmation does not ask about
func (m Model) dimmed(s string) string {
	if s == "" {
		return ""
	}
	return m.fg(m.palette.DimmedDescription).Render(ansi.Strip(s))
}

// dimWhileConfirming dims s while the confirmation is open
func (m Model) dimWhileConfirming(s string) string {
	if !m.state.Confirming() {
		return s
	}
	return m.dimmed(s)
}

// confirmLine is the status line while the confirmation is open: what it
// deletes and how big that is, how many of them are still being sized,
// and the keys. On a narrow terminal the count of files being sized goes
// first, then the name is cut; the keys stay.
func (m Model) confirmLine() string {
	files := m.state.confirmation.files
	question := m.fg(m.palette.Dialog).Bold(true)
	keyStyle := m.fg(m.palette.Cursor).Bold(true)
	desc := m.fg(m.palette.Description)
	keys := keyStyle.Render(m.keyMap.Confirm.Yes.Help().Key) + desc.Render(" delete") +
		m.fg(m.palette.HelpSeparator).Render(" · ") +
		keyStyle.Render(m.keyMap.Confirm.No.Help().Key) + desc.Render(" keep")

	what := fmt.Sprintf("%d files", len(files))
	if len(files) == 1 {
		what = files[0].Name
		if files[0].IsDir {
			what += "/"
		}
	}
	unsized := 0
	for _, f := range files {
		if _, ok := m.knownSize(f); !ok {
			unsized++
		}
	}
	note := ""
	if unsized > 0 {
		note = fmt.Sprintf(" %d still being sized", unsized)
	}
	size := m.sizeOfFiles(files)
	ask := func(what string) string { return "permanently delete " + what + ", " + size + "?" }
	line := func(ask, note string) string {
		return "  " + question.Render(ask) + desc.Render(note) + "  " + keys
	}

	s := line(ask(what), note)
	if ansi.StringWidth(s) > m.width {
		s = line(ask(what), "")
	}
	if ansi.StringWidth(s) > m.width && len(files) == 1 {
		room := max(1, m.width-ansi.StringWidth(line(ask(""), "")))
		s = line(ask(ansi.Truncate(what, room, ellipsis)), "")
	}
	if ansi.StringWidth(s) > m.width {
		// the keys stay; the question gives way
		room := max(1, m.width-ansi.StringWidth(line("", "")))
		s = line(ansi.Truncate(ask(what), room, ellipsis), "")
	}
	return ansi.Truncate(s, m.width, "")
}
