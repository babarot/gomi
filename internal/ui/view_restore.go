package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gomi/internal/trash"
)

const (
	// maxPaneRows is the most files the restore pane shows at once
	maxPaneRows = 8
	// the columns of the pane's rows are at most this wide
	maxPaneNameW = 24
	maxPaneDirW  = 18
)

// restoring reports whether a restore is open
func (m Model) restoring() bool { return m.restore != nil }

// paneShown reports whether the restore pane is shown
func (m Model) paneShown() bool { return m.restore != nil && m.restore.pane }

// asking reports whether something is asked, so that the rest of the view
// is dimmed: the delete confirmation or a restore
func (m Model) asking() bool { return m.state.Confirming() || m.restoring() }

// inRestore reports whether f is one of the files the restore open now is
// for
func (m Model) inRestore(f File) bool {
	if m.restore == nil {
		return false
	}
	return slices.ContainsFunc(m.restore.items, func(it restoreItem) bool { return it.file == f })
}

// rowInRestore reports whether the row is a file of the restore open now,
// or a fold with one in it
func (m Model) rowInRestore(r row) bool {
	if r.kind == rowFile {
		return m.inRestore(r.file)
	}
	return slices.ContainsFunc(r.files, m.inRestore)
}

// paneRows is how many of the restore's files the pane shows at once, in
// the rows the UI has: the header, the count line, the pane's two edges and
// the keys under it take five
func (m Model) paneRows() int {
	chrome := 5
	if m.list.filtering || m.list.filter.Value() != "" {
		chrome++
	}
	return max(1, min(len(m.restore.items), maxPaneRows, m.height-chrome))
}

// restoreHeight is how many rows the restore pane takes with its keys
func (m Model) restoreHeight() int { return m.paneRows() + 3 }

// restoreLine is the status line while a restore asks there or runs
// without the pane
func (m Model) restoreLine() string {
	r := m.restore
	desc := m.fg(m.palette.Description)
	if r.phase == phaseRunning {
		total := len(r.items)
		done := total - len(r.queue) + 1
		frame := spinnerFrames[int(now().Sub(r.started)/restoreTick)%len(spinnerFrames)]
		s := "  " + m.fg(m.palette.Cursor).Render(frame) + desc.Render(fmt.Sprintf(" restoring %d of %d…", min(done, total), total))
		return ansi.Truncate(s, m.width, ellipsis)
	}
	question := m.fg(m.palette.Dialog).Bold(true)
	keyStyle := m.fg(m.palette.Cursor).Bold(true)
	k := m.keyMap.Restore
	keys := keyStyle.Render(k.Yes.Help().Key) + desc.Render(" "+k.Yes.Help().Desc) +
		m.fg(m.palette.HelpSeparator).Render(" · ") +
		keyStyle.Render(k.No.Help().Key) + desc.Render(" "+k.No.Help().Desc)
	what := fmt.Sprintf("%d files", len(r.items))
	if len(r.items) == 1 {
		what = itemName(r.items[0].file)
	}
	line := func(what string) string {
		return "  " + question.Render("restore "+what+"?") + "  " + keys
	}
	s := line(what)
	if ansi.StringWidth(s) > m.width {
		// the keys stay; the name gives way
		room := max(1, m.width-ansi.StringWidth(line("")))
		s = line(ansi.Truncate(what, room, ellipsis))
	}
	return ansi.Truncate(s, m.width, "")
}

// itemName is f's name, a directory's with a slash
func itemName(f File) string {
	if f.IsDir {
		return f.Name + "/"
	}
	return f.Name
}

// paneView is the restore pane, framed as the preview is, and the keys
// under it
func (m Model) paneView() []string {
	r := m.restore
	n := m.paneRows()
	if r.cursor < r.top {
		r.top = r.cursor
	}
	if r.cursor >= r.top+n {
		r.top = r.cursor - n + 1
	}
	r.top = max(0, min(r.top, len(r.items)-n))

	border := m.fg(m.palette.Border)
	title := "restore"
	if r.phase == phaseRunning {
		title = "restoring"
	}
	title += fmt.Sprintf(" %d %s", len(r.items), plural(len(r.items), "file"))
	head := border.Render("╭─ ") + m.fg(m.palette.Heading).Bold(true).Render(title) + " "
	tail := border.Render("╮")
	if len(r.items) > n {
		tail = m.fg(m.palette.Description).Render(fmt.Sprintf(" %d-%d of %d ", r.top+1, r.top+n, len(r.items))) + border.Render("─╮")
	}
	fill := max(1, m.width-ansi.StringWidth(head)-ansi.StringWidth(tail))
	lines := []string{ansi.Truncate(head+border.Render(strings.Repeat("─", fill))+tail, m.width, "")}

	inner := max(1, m.width-4)
	for i := r.top; i < r.top+n && i < len(r.items); i++ {
		lines = append(lines, border.Render("│ ")+m.paneRow(i, inner)+border.Render(" │"))
	}
	lines = append(lines, border.Render("╰"+strings.Repeat("─", max(0, m.width-2))+"╯"))
	return append(lines, m.paneKeys())
}

// paneRow is a row of the restore pane, inner columns wide: the cursor,
// what restoring did, the name, where it goes back, the mark, and how
func (m Model) paneRow(i, inner int) string {
	r := m.restore
	it := r.items[i]
	onCursor := i == r.cursor
	on := func(st lipgloss.Style) lipgloss.Style {
		if onCursor {
			return st.Background(m.palette.CursorRow.Of(m.isDark))
		}
		return st
	}
	skip := it.kind == restoreSkip
	dim := m.fg(m.palette.DimmedDescription)

	var b strings.Builder
	bar := " "
	if onCursor {
		bar = "▎"
	}
	b.WriteString(on(m.fg(m.palette.Cursor)).Render(bar) + on(lipgloss.NewStyle()).Render(" "))
	switch {
	case it.done():
		b.WriteString(on(m.fg(m.palette.Selected).Bold(true)).Render("✓ "))
	case it.failed():
		b.WriteString(on(m.fg(m.palette.Dialog).Bold(true)).Render("✗ "))
	case r.phase == phaseRunning && len(r.queue) > 0 && r.queue[0] == i:
		frame := spinnerFrames[int(now().Sub(r.started)/restoreTick)%len(spinnerFrames)]
		b.WriteString(on(m.fg(m.palette.Cursor)).Render(frame + " "))
	default:
		b.WriteString(on(lipgloss.NewStyle()).Render("  "))
	}

	// the directory gives way first on a narrow terminal
	nameW := min(maxPaneNameW, max(12, inner*24/100))
	dirW := min(maxPaneDirW, max(10, inner*20/100))
	const fixed = 4 + 2 + 2 + 1 + 2 // cursor and result, gaps, mark, gap
	if room := inner - fixed - nameW - dirW; room < 16 {
		dirW -= 16 - room
	}
	if dirW < 10 {
		// a directory cut that short tells nothing
		dirW = 0
	}
	nameStyle := m.fg(m.palette.Name).Bold(true)
	if it.file.IsDir {
		nameStyle = m.fg(m.palette.DirName).Bold(true)
	}
	if skip {
		nameStyle = dim
	}
	name := ansi.Truncate(itemName(it.file), nameW, ellipsis)
	b.WriteString(on(nameStyle).Render(name) + on(lipgloss.NewStyle()).Render(strings.Repeat(" ", nameW-ansi.StringWidth(name)+2)))
	if dirW > 0 {
		dirStyle := m.fg(m.palette.Description)
		if skip {
			dirStyle = dim
		}
		dir := shortPath(m.displayPath(it.placeOf()), dirW)
		b.WriteString(on(dirStyle).Render(dir) + on(lipgloss.NewStyle()).Render(strings.Repeat(" ", dirW-ansi.StringWidth(dir)+2)))
	}
	switch {
	case it.conflict != conflictNone:
		b.WriteString(on(m.fg(m.palette.Dialog).Bold(true)).Render("!"))
	case m.origins[it.file.TrashPath] == originGone:
		b.WriteString(on(m.fg(m.palette.Description)).Render("+"))
	default:
		b.WriteString(on(lipgloss.NewStyle()).Render(" "))
	}
	b.WriteString(on(lipgloss.NewStyle()).Render("  "))
	b.WriteString(m.paneAction(i, on))

	s := ansi.Truncate(b.String(), inner, on(lipgloss.NewStyle()).Render(ellipsis))
	if pad := inner - ansi.StringWidth(s); pad > 0 {
		s += on(lipgloss.NewStyle()).Render(strings.Repeat(" ", pad))
	}
	return s
}

// paneAction is how a row's file goes back, or what restoring it did
func (m Model) paneAction(i int, on func(lipgloss.Style) lipgloss.Style) string {
	r := m.restore
	it := r.items[i]
	desc := on(m.fg(m.palette.Description))
	dim := on(m.fg(m.palette.DimmedDescription))
	if r.phase == phaseEdit && i == r.cursor {
		return desc.Render("rename to ") + r.input.View()
	}
	if it.failed() {
		return on(m.fg(m.palette.Dialog)).Render(m.failedText(it))
	}
	var s string
	switch it.kind {
	case restoreBack:
		s = desc.Render("back")
	case restoreMkdir:
		s = desc.Render("back, making the directory")
	case restoreRename:
		s = desc.Render("rename to ") + on(m.fg(m.palette.Name).Bold(true)).Render(it.name)
	case restoreReplace:
		s = on(m.fg(m.palette.Dialog).Bold(true)).Render("replace") + desc.Render(", trashing the one there")
	case restoreSkip:
		s = dim.Render("skip (stays in the trash)")
	}
	if it.done() {
		s = dim.Render(ansi.Strip(s))
		if w := it.result.Warning; w != nil {
			s += dim.Render(" (" + failureReason(w) + ")")
		}
	}
	if it.conflict == conflictRound && it.kind != restoreSkip && !it.done() {
		s += dim.Render("  (a newer one goes there)")
	}
	return s
}

// failedText is why a row's file could not be restored
func (m Model) failedText(it restoreItem) string {
	err := it.result.Err
	var s string
	switch {
	case errors.Is(err, trash.ErrFileExists):
		s = m.displayPath(it.result.Dst) + " is taken now"
	default:
		s = failureReason(err)
	}
	if it.result.Trashed != "" {
		s += "; the one there is in the trash"
	}
	return s
}

// paneKeys is the key help under the restore pane
func (m Model) paneKeys() string {
	r := m.restore
	k := m.keyMap.Restore
	var bindings []key.Binding
	failed := r.countFailed()
	switch {
	case r.phase == phaseEdit:
		bindings = []key.Binding{k.OK, k.Cancel}
	case r.phase == phaseRunning:
		bindings = []key.Binding{k.Stop}
	case failed > 0:
		again := k.Restore
		again.SetHelp("enter", "try again")
		back := k.Back
		back.SetHelp("esc", "back to the list")
		bindings = []key.Binding{again, k.Rename, k.Skip, back}
	default:
		restore := k.Restore
		restore.SetHelp("enter", fmt.Sprintf("restore %d", len(r.toRun())))
		bindings = []key.Binding{restore, k.Rename, k.Replace, k.Skip, k.Move, k.Back}
	}
	s := lipgloss.NewStyle().PaddingLeft(2).Render(m.help.ShortHelpView(bindings))
	switch {
	case r.phase == phaseEdit && r.editErr != "":
		s += "   " + m.fg(m.palette.Dialog).Render(r.editErr)
	case failed > 0 && r.phase == phasePane:
		s += "   " + m.fg(m.palette.Dialog).Render(fmt.Sprintf("%d failed", failed))
	}
	return ansi.Truncate(s, m.width, ellipsis)
}
