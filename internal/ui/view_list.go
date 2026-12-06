package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gomi/internal/ui/styles"
)

// The columns of a file row, from the left: the cursor bar, the selection
// mark, the time, the line joining the files of one run, then the name,
// where it was deleted from and its size.
const (
	colMark    = 2
	colTime    = 4
	colJoin    = 10
	colName    = 12
	sizeWidth  = 6
	nameShare  = 45 // percent of the room left for the name; the rest is the place
	minNameCol = 10
)

// fg returns a style drawing in c
func (m Model) fg(c styles.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c.Of(m.isDark))
}

// nameStyle is a name drawn bold in c, or, when the confirmation open now
// deletes it, in the confirmation's color and struck through
func (m Model) nameStyle(c styles.Color, doomed bool) lipgloss.Style {
	if doomed {
		return m.fg(m.palette.Dialog).Bold(true).Strikethrough(true)
	}
	return m.fg(c).Bold(true)
}

// listView draws the list: a header, the rows, and the count, the status
// and the key help at the bottom, in the rows the UI has.
func (m Model) listView() string {
	lines := []string{m.dimWhileConfirming(m.headerLine())}
	if m.list.filtering || m.list.filter.Value() != "" {
		lines = append(lines, m.dimWhileConfirming(m.filterView()))
	}
	l := m.listLayout()
	n := l.rows

	rows := m.list.rows(now())
	m.list.scroll(rows, n)
	m.list.shownN = n
	var shown []string
	for i := range n {
		j := m.list.top + i
		if j >= len(rows) {
			shown = append(shown, "")
			continue
		}
		line := m.rowLine(rows[j], j == m.list.cursor, l.listW)
		switch {
		case m.state.Confirming() && !m.rowDoomed(rows[j]):
			line = m.dimmed(line)
		case m.restoring() && (m.paneShown() || !m.rowInRestore(rows[j])):
			line = m.dimmed(line)
		}
		shown = append(shown, line)
	}
	if len(rows) == 0 && n > 0 {
		shown[0] = "  " + m.fg(m.palette.Description).Render(m.emptyText())
	}

	switch l.side {
	case sideRight:
		pane := strings.Split(m.dimWhileConfirming(m.sidePane(l)), "\n")
		for i, s := range shown {
			s += strings.Repeat(" ", max(0, l.listW-ansi.StringWidth(s)))
			if i < len(pane) {
				s += " " + pane[i]
			}
			shown[i] = s
		}
		lines = append(lines, shown...)
		lines = append(lines, m.dimWhileConfirming(m.countLine(rows, n)))
	case sideBelow:
		lines = append(lines, shown...)
		lines = append(lines, m.dimWhileConfirming(m.countLine(rows, n)), m.dimWhileConfirming(m.sidePane(l)))
	default:
		lines = append(lines, shown...)
		lines = append(lines, m.dimWhileConfirming(m.countLine(rows, n)))
	}
	if m.paneShown() {
		lines = append(lines, m.paneView()...)
		return strings.Join(lines, "\n")
	}
	lines = append(lines, m.statusLine(), m.dimWhileConfirming(m.helpView()))
	return strings.Join(lines, "\n")
}

// sidePane is the preview beside the list, of the file or the fold on
// the cursor
func (m Model) sidePane(l layout) string {
	r, ok := m.list.currentRow(now())
	switch {
	case !ok:
		return ""
	case r.kind == rowFold:
		return m.foldPane(r, l.paneW, l.paneH)
	}
	return m.pane(m.detailFile, l.paneW, l.paneH)
}

func (m Model) emptyText() string {
	switch {
	case m.readingRest && m.list.filter.Value() != "":
		return fmt.Sprintf("No files match %q so far; still reading the trash", m.list.filter.Value())
	case m.readingRest:
		return "Nothing so far; still reading the trash"
	case m.list.filter.Value() != "":
		return fmt.Sprintf("No files match %q", m.list.filter.Value())
	case m.list.scoped:
		return "Nothing was deleted here; . shows every file"
	}
	return "The trash is empty"
}

// headerLine is what is in the trash on the left, and what is selected on
// the right.
func (m Model) headerLine() string {
	left := m.fg(m.palette.Cursor).Bold(true).Render("gomi") +
		m.fg(m.palette.Description).Render(fmt.Sprintf("  %d in the trash · %s", len(m.list.files), m.totalSize()))
	right := m.fg(m.palette.Description).Render(m.viewLabel())
	if m.list.scoped {
		where := shortPath(m.displayPath(m.list.cwd), max(8, m.width/3))
		right = m.fg(m.palette.FilterPrompt).Render("in "+where) + m.fg(m.palette.Description).Render(" · ") + right
	}
	if m.list.sort != 0 {
		right = m.fg(m.palette.Description).Render("sort: "+sortOrders[m.list.sort].short+" · ") + right
	}
	if n := len(m.selection.items); n > 0 {
		right = m.fg(m.palette.Selected).Render(fmt.Sprintf("%d selected", n)) + m.fg(m.palette.Description).Render(" · ") + right
	}
	gap := m.width - 2 - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 1 {
		return ansi.Truncate(" "+left, m.width, "")
	}
	return " " + left + strings.Repeat(" ", gap) + right
}

// viewLabel is the view the list is in, at the right end of the header,
// where a click goes to the next view
func (m Model) viewLabel() string { return "view: " + m.list.view }

// totalSize is the size of everything in the trash, with … while a
// directory is still being sized.
func (m Model) totalSize() string {
	return m.sizeOfFiles(m.list.files)
}

// knownSize is the size of f's contents, if known by now
func (m Model) knownSize(f File) (int64, bool) {
	if f.SizeKnown {
		return f.Size, true
	}
	size, ok := m.sizes[f.TrashPath]
	return size, ok && size >= 0
}

// rowLine draws a day heading, a fold or a file, w columns wide
func (m Model) rowLine(r row, onCursor bool, w int) string {
	switch {
	case r.kind == rowDay:
		return m.dayLine(r, w)
	case r.kind == rowFold:
		return m.foldLine(r, onCursor, w)
	case r.depth > 0:
		return m.foldFileLine(r, onCursor, w)
	case m.list.view == viewPicker:
		return m.pickLine(r, onCursor, w)
	}
	return m.fileLine(r, onCursor, w)
}

// pickLine is a file in the picker: its name, where it was deleted from,
// how long ago, its size and its mark
func (m Model) pickLine(r row, onCursor bool, w int) string {
	on := m.rowStyle(onCursor)
	plain := on(lipgloss.NewStyle())
	f := r.file
	mark := ""
	if m.selection.Contains(f) {
		mark = "✓"
	}
	size := ellipsis
	if n, ok := m.knownSize(f); ok {
		size = compactBytes(n)
	}
	right := fmt.Sprintf("%*s  %6s", agoWidth, shortAgo(f.DeletedAt), size)
	line := m.rowStart(onCursor, mark, m.doomed(f))
	room := max(0, w-3-ansi.StringWidth(line)-ansi.StringWidth(right)-2)
	nameW := max(minNameCol, room*nameShare/100)
	name := m.nameCell(f, nameW, on)
	line += name + plain.Render(strings.Repeat(" ", max(2, nameW+2-ansi.StringWidth(name))))
	line += on(m.fg(m.palette.Description)).Render(shortPath(m.displayPath(filepath.Dir(f.OriginalPath)), max(0, room-nameW-2)))
	line += plain.Render(strings.Repeat(" ", max(1, w-3-ansi.StringWidth(line)-ansi.StringWidth(right))))
	line += on(m.fg(m.palette.Description)).Render(right) + plain.Render(" ") + m.originMark(f, on)
	return m.fillRow(line, onCursor, w)
}

// rowStyle gives a row's styles the cursor row's background when it is
// under the cursor
func (m Model) rowStyle(onCursor bool) func(lipgloss.Style) lipgloss.Style {
	return func(s lipgloss.Style) lipgloss.Style {
		if onCursor {
			return s.Background(m.palette.CursorRow.Of(m.isDark))
		}
		return s
	}
}

// rowStart is the cursor bar and the selection mark that every selectable
// row starts with; mark is the mark, if any, and a row the confirmation
// deletes is marked ✗ instead
func (m Model) rowStart(onCursor bool, mark string, doomed bool) string {
	on := m.rowStyle(onCursor)
	plain := on(lipgloss.NewStyle())
	bar := " "
	if onCursor {
		bar = "▎"
	}
	if mark == "" {
		mark = " "
	}
	markColor := m.palette.Selected
	if doomed {
		mark, markColor = "✗", m.palette.Dialog
	}
	return on(m.fg(m.palette.Cursor)).Render(bar) + plain.Render(" ") +
		on(m.fg(markColor)).Bold(true).Render(mark) + plain.Render(" ")
}

// fillRow pads a row to w columns on the row's background and cuts it to w
func (m Model) fillRow(s string, onCursor bool, w int) string {
	plain := m.rowStyle(onCursor)(lipgloss.NewStyle())
	s += plain.Render(strings.Repeat(" ", max(0, w-ansi.StringWidth(s))))
	return ansi.Truncate(s, w, "")
}

// foldLine is a run in batches: ▸ or ▾, when it ran and what it removed,
// and how many files it holds and their size on the right.
func (m Model) foldLine(r row, onCursor bool, w int) string {
	on := m.rowStyle(onCursor)
	plain := on(lipgloss.NewStyle())
	dim := on(m.fg(m.palette.Description))

	mark := ""
	selected := 0
	for _, f := range r.files {
		if m.selection.Contains(f) {
			selected++
		}
	}
	switch {
	case selected > 0 && selected == len(r.files):
		mark = "✓"
	case selected > 0:
		mark = "•"
	}
	arrow := "▸"
	if r.open {
		arrow = "▾"
	}

	count := fmt.Sprintf("%d %s", len(r.files), plural(len(r.files), "file"))
	if len(r.files) < r.total {
		// the filter leaves out some of the fold
		count = fmt.Sprintf("%d of %d files", len(r.files), r.total)
	}
	right := count + " · " + m.sizeOfFiles(r.files)
	room := max(0, w-6-ansi.StringWidth(right)-2)

	doomed := m.anyDoomed(r.files)
	label := m.runLabel(r, room, on)
	line := m.rowStart(onCursor, mark, doomed) + on(m.fg(m.palette.Cursor)).Render(arrow) + plain.Render(" ") + label
	line += plain.Render(strings.Repeat(" ", max(1, w-1-ansi.StringWidth(line)-ansi.StringWidth(right))))
	line += dim.Render(right)
	return m.fillRow(line, onCursor, w)
}

// runLabel is a run in batches: when it ran, and "rm" with what it
// removed, and the directory it removed them from when there is one
func (m Model) runLabel(r row, room int, on func(lipgloss.Style) lipgloss.Style) string {
	t := newest(r.files).In(now().Location())
	when := t.Format("15:04")
	if dayLabel(t, now()) != "Today" {
		when = t.Format("Jan 2 15:04")
	}
	names := make([]string, len(r.files))
	places := map[string]bool{}
	for i, f := range r.files {
		names[i] = f.Name
		if f.IsDir {
			names[i] += "/"
		}
		places[filepath.Dir(f.OriginalPath)] = true
	}
	where := fmt.Sprintf("%d places", len(places))
	if len(places) == 1 {
		where = m.displayPath(filepath.Dir(r.files[0].OriginalPath))
	}
	head := fmt.Sprintf("%-12s ", when)
	rest := max(0, room-ansi.StringWidth(head)-3)
	whereW := min(ansi.StringWidth(where), rest/3)
	nameW := max(0, rest-whereW-2)
	label := on(m.fg(m.palette.Description)).Render(head) +
		on(m.fg(m.palette.HelpSeparator)).Render("rm ") +
		on(m.nameStyle(m.palette.Name, m.anyDoomed(r.files))).Render(ansi.Truncate(strings.Join(names, " "), nameW, ellipsis))
	if whereW > 0 {
		label += on(lipgloss.NewStyle()).Render("  ") + on(m.fg(m.palette.Description)).Render(shortPath(where, whereW))
	}
	return label
}

// foldFileLine is a file in an open fold: a tree line, its name, and on
// the right when it was deleted, or in batches where from, and its size
func (m Model) foldFileLine(r row, onCursor bool, w int) string {
	on := m.rowStyle(onCursor)
	plain := on(lipgloss.NewStyle())
	f := r.file
	mark := ""
	if m.selection.Contains(f) {
		mark = "✓"
	}
	tree := "├"
	if r.last {
		tree = "└"
	}
	size := ellipsis
	if n, ok := m.knownSize(f); ok {
		size = compactBytes(n)
	}
	right := fmt.Sprintf("%*s  %6s", agoWidth, shortAgo(f.DeletedAt), size)
	if m.list.view == viewBatches {
		right = fmt.Sprintf("%6s", size)
	}
	line := m.rowStart(onCursor, mark, m.doomed(f)) + plain.Render("  ") + on(m.fg(m.palette.HelpSeparator)).Render(tree) + plain.Render(" ")
	room := max(0, w-3-ansi.StringWidth(line)-ansi.StringWidth(right)-2)
	if m.list.view == viewBatches {
		nameW := room / 2
		line += m.nameCell(f, nameW, on)
		line += plain.Render(strings.Repeat(" ", max(2, nameW+2-ansi.StringWidth(ansi.Strip(m.nameCell(f, nameW, on))))))
		line += on(m.fg(m.palette.Description)).Render(shortPath(m.displayPath(filepath.Dir(f.OriginalPath)), max(0, room-nameW-2)))
	} else {
		line += m.nameCell(f, room, on)
	}
	line += plain.Render(strings.Repeat(" ", max(1, w-3-ansi.StringWidth(line)-ansi.StringWidth(right))))
	line += on(m.fg(m.palette.Description)).Render(right) + plain.Render(" ") + m.originMark(f, on)
	return m.fillRow(line, onCursor, w)
}

// dayLine is a rule with the day and what was deleted on it
func (m Model) dayLine(r row, w int) string {
	rule := m.fg(m.palette.HelpSeparator)
	label := m.fg(m.palette.Heading).Bold(true).Render(r.day)
	right := m.fg(m.palette.Description).Render(fmt.Sprintf("%d %s · %s", len(r.files), plural(len(r.files), "file"), m.sizeOfFiles(r.files)))
	fill := w - 3 - ansi.StringWidth(r.day) - 2 - ansi.StringWidth(right) - 3
	if fill < 1 {
		return rule.Render("── ") + label
	}
	return rule.Render("── ") + label + " " + rule.Render(strings.Repeat("─", fill)) + " " + right + " " + rule.Render("──")
}

func (m Model) sizeOfFiles(files []File) string {
	var total int64
	unknown := false
	for _, f := range files {
		size, ok := m.knownSize(f)
		if !ok {
			unknown = true
			continue
		}
		total += size
	}
	switch {
	case unknown && total == 0:
		return ellipsis
	case unknown:
		return compactBytes(total) + ellipsis
	}
	return compactBytes(total)
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// fileLine is one file: the time it was deleted, its name, where it was
// deleted from and its size. The row under the cursor is drawn on a
// background of its own, across the whole width.
func (m Model) fileLine(r row, onCursor bool, w int) string {
	f := r.file
	on := func(s lipgloss.Style) lipgloss.Style {
		if onCursor {
			return s.Background(m.palette.CursorRow.Of(m.isDark))
		}
		return s
	}
	plain := on(lipgloss.NewStyle())
	pad := func(s string, w int) string {
		return s + plain.Render(strings.Repeat(" ", max(0, w-ansi.StringWidth(s))))
	}

	var b strings.Builder
	bar := " "
	if onCursor {
		bar = "▎"
	}
	b.WriteString(on(m.fg(m.palette.Cursor)).Render(bar) + plain.Render(" "))
	mark, markColor := " ", m.palette.Selected
	if m.selection.Contains(f) {
		mark = "✓"
	}
	if m.doomed(f) {
		mark, markColor = "✗", m.palette.Dialog
	}
	b.WriteString(on(m.fg(markColor)).Bold(true).Render(mark) + plain.Render(" "))
	clock := ""
	switch {
	case r.dated:
		clock = f.DeletedAt.In(now().Location()).Format("Jan 2")
	case r.first:
		clock = f.DeletedAt.In(now().Location()).Format("15:04")
	}
	b.WriteString(pad(on(m.fg(m.palette.Description)).Render(clock), colJoin-colTime))
	join := " "
	if r.batch {
		switch {
		case r.first:
			join = "┌"
		case r.last:
			join = "└"
		default:
			join = "│"
		}
	}
	b.WriteString(on(m.fg(m.palette.HelpSeparator)).Render(join) + plain.Render(" "))

	avail := max(0, w-colName-2-sizeWidth-3)
	nameW := max(minNameCol, avail*nameShare/100)
	placeW := max(0, avail-nameW)
	b.WriteString(pad(m.nameCell(f, nameW, on), nameW))
	b.WriteString(plain.Render("  "))
	place := shortPath(m.displayPath(filepath.Dir(f.OriginalPath)), placeW)
	b.WriteString(pad(on(m.fg(m.palette.Description)).Render(place), placeW))
	size := ellipsis
	if s, ok := m.knownSize(f); ok {
		size = compactBytes(s)
	}
	b.WriteString(plain.Render(strings.Repeat(" ", max(0, sizeWidth-ansi.StringWidth(size)))))
	b.WriteString(on(m.fg(m.palette.Description)).Render(size) + plain.Render(" ") + m.originMark(f, on) + plain.Render(" "))
	return ansi.Truncate(b.String(), w, "")
}

// nameCell is the file name cut to w, a directory marked with a slash, and
// what matches the filter highlighted.
func (m Model) nameCell(f File, w int, on func(lipgloss.Style) lipgloss.Style) string {
	name := f.Name
	color := m.palette.Name
	if f.IsDir {
		name += "/"
		color = m.palette.DirName
	}
	name = ansi.Truncate(name, w, ellipsis)
	doomed := m.doomed(f)
	base := on(m.nameStyle(color, doomed))
	match := on(m.fg(m.palette.FilterMatch)).Bold(true).Underline(true)
	if doomed {
		// a name the confirmation deletes is all in its color; the
		// underline still shows what the filter matched
		match = base.Underline(true)
	}
	q := m.list.parsed()
	hit := map[int]bool{}
	if m.list.view == viewPicker {
		// the letters of the words, wherever they are in the name
		for _, i := range fuzzyRunes(name, q.Text()) {
			hit[i] = true
		}
	} else {
		// the words, and the values of name:, where they are in the name
		for _, w := range append([]string{q.Text()}, q.Name...) {
			i, n := matchRunes(name, w)
			for j := i; j < i+n; j++ {
				hit[j] = true
			}
		}
	}
	if len(hit) == 0 {
		return base.Render(name)
	}
	var b strings.Builder
	for i, c := range []rune(name) {
		if hit[i] {
			b.WriteString(match.Render(string(c)))
		} else {
			b.WriteString(base.Render(string(c)))
		}
	}
	return b.String()
}

// matchRunes finds q, lowercased, in s ignoring case, and returns where it
// starts and how long it is in runes of s; n is zero when it is not
// there. Runes, not bytes: lowercasing can change how many bytes a rune
// takes, so a byte offset in the lowercased string may not fit s.
func matchRunes(s, q string) (i, n int) {
	if q == "" {
		return 0, 0
	}
	rs, rq := []rune(s), []rune(q)
	for i := 0; i+len(rq) <= len(rs); i++ {
		found := true
		for j, c := range rq {
			if unicode.ToLower(rs[i+j]) != c {
				found = false
				break
			}
		}
		if found {
			return i, len(rq)
		}
	}
	return 0, 0
}

// displayPath writes the home directory as ~
func (m Model) displayPath(p string) string {
	if m.home != "" && (p == m.home || strings.HasPrefix(p, m.home+string(filepath.Separator))) {
		return "~" + p[len(m.home):]
	}
	return p
}

// shortPath cuts p to w, keeping its head and as much of its tail as fits:
// ~/…/drop/test. When only the last part fits whole, the one before it is
// cut instead, so that directories which differ only there still differ:
// /private/…/fee7ca5a…/scratchpad.
func shortPath(p string, w int) string {
	if ansi.StringWidth(p) <= w {
		return p
	}
	sep := string(filepath.Separator)
	parts := strings.Split(p, sep)
	if len(parts) < 3 {
		return ansi.Truncate(p, w, ellipsis)
	}
	head := parts[0]
	if head == "" {
		head = sep + parts[1]
	}
	tail, kept := "", 0
	for i := len(parts) - 1; i >= 2; i-- {
		next := sep + parts[i] + tail
		if ansi.StringWidth(head+sep+ellipsis+next) > w {
			break
		}
		tail, kept = next, kept+1
	}
	if kept < 2 && len(parts) > 3 {
		last, prev := sep+parts[len(parts)-1], parts[len(parts)-2]
		if room := w - ansi.StringWidth(head+sep+ellipsis+sep+last); room >= 6 {
			return head + sep + ellipsis + sep + ansi.Truncate(prev, room, ellipsis) + last
		}
	}
	if tail == "" {
		return ansi.Truncate(p, w, ellipsis)
	}
	return head + sep + ellipsis + tail
}

// compactBytes writes a size in at most six columns: 794B, 3.1K, 31M.
func compactBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	v := float64(n) / 1024
	units := "KMGTP"
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if v < 10 {
		return fmt.Sprintf("%.1f%c", v, units[i])
	}
	return fmt.Sprintf("%.0f%c", v, units[i])
}

// countLine is how many files are shown, and how many more are below.
func (m Model) countLine(rows []row, n int) string {
	files := m.list.shown()
	s := fmt.Sprintf("%d %s", len(files), plural(len(files), "file"))
	if m.list.filter.Value() != "" {
		s = fmt.Sprintf("%d of %d files", len(files), len(m.list.files))
	}
	below := 0
	for _, r := range rows[min(len(rows), m.list.top+n):] {
		if r.kind == rowFile {
			below++
		}
	}
	if below > 0 {
		s += fmt.Sprintf(" · ↓ %d more", below)
	}
	if m.readingRest {
		// the trashes read late are still to come
		frame := spinnerFrames[int(now().Sub(m.loadStart)/loadingTick)%len(spinnerFrames)]
		read, total := m.progress.Counts()
		s += "   " + frame + " reading the trash"
		if total > 0 {
			s += fmt.Sprintf(" %d / %d", read, total)
		}
	}
	if m.hasMarks(files) {
		s += "   ! a file has its name now   + its folder is gone"
	}
	return ansi.Truncate("  "+m.fg(m.palette.Description).Render(s), m.width, ellipsis)
}

// statusLine tells what was just done, such as deleting files
func (m Model) statusLine() string {
	if m.state.Confirming() {
		return m.confirmLine()
	}
	if m.restoring() {
		return m.restoreLine()
	}
	if m.sortMenu {
		return m.sortLine()
	}
	if m.statusErr != "" {
		return ansi.Truncate("  "+m.fg(m.palette.Dialog).Bold(true).Render(m.statusErr), m.width, ellipsis)
	}
	if m.status == "" {
		return ""
	}
	return "  " + m.fg(m.palette.Selected).Render(m.status)
}

// helpView is the key help at the bottom
func (m Model) helpView() string {
	keyMap := m.keyMap.AsListKeyMap()
	switch {
	case m.state.current == DetailView:
		keyMap = m.keyMap.AsDetailKeyMap()
	case m.sortMenu:
		keyMap = m.keyMap.AsSortKeyMap()
	case m.list.filtering:
		keyMap = m.keyMap.AsFilterKeyMap(m.list.view == viewPicker)
	}
	// bubbles' help stops cutting the keys once no ellipsis fits after
	// them, so the line is cut to the width here too
	return ansi.Truncate(lipgloss.NewStyle().PaddingLeft(2).Render(m.help.View(keyMap)), m.width, ellipsis)
}

// sortLine is the status line while the sort menu is open: the orders,
// numbered, the one in use checked and the one under the cursor on the
// cursor's background
func (m Model) sortLine() string {
	var b strings.Builder
	b.WriteString("  " + m.fg(m.palette.Heading).Bold(true).Render("sort") + " ")
	for i, o := range sortOrders {
		on := m.rowStyle(i == m.sortSel)
		name := on(m.fg(m.palette.Name)).Render(" " + o.short)
		if i == m.list.sort {
			name = on(m.fg(m.palette.Selected)).Render(" " + o.short + " ✓")
		}
		b.WriteString(on(lipgloss.NewStyle()).Render(" ") + on(m.fg(m.palette.Cursor)).Bold(true).Render(fmt.Sprintf("%d", i+1)) +
			name + on(lipgloss.NewStyle()).Render(" "))
	}
	return ansi.Truncate(b.String(), m.width, "")
}

// agoWidth is the widest shortAgo: "23h ago"
const agoWidth = 7

// shortAgo writes how long ago t was in at most agoWidth columns, so that
// the columns of the rows line up: now, 33m ago, 5h ago, 6d ago, then the
// date
func shortAgo(t time.Time) string {
	n := now()
	switch d := n.Sub(t); {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.In(n.Location()).Format("Jan 2")
}
