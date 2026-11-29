package ui

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
)

// The views, the ways the list lays out the files
const (
	viewRecent  = "recent"  // under a heading for each day they were deleted on
	viewPlaces  = "places"  // folded by the directory they were deleted from
	viewBatches = "batches" // folded by the run of gomi that deleted them
	viewPicker  = "picker"  // one row a file, best match of the filter first
)

// sortOrder is an order s lays the files out in: in recent under each day,
// in places and batches the folds and the files in each, and in the picker
// while the filter has no words. short is its name in the header and the
// menu.
type sortOrder struct {
	name, short string
	less        func(a, b File) bool
}

// sortBySize is the order by size in sortOrders
const sortBySize = 3

// sortOrders are the orders s chooses from, newest first by default
var sortOrders = []sortOrder{
	{"Deleted, newest first", "newest", func(a, b File) bool { return a.DeletedAt.After(b.DeletedAt) }},
	{"Deleted, oldest first", "oldest", func(a, b File) bool { return a.DeletedAt.Before(b.DeletedAt) }},
	{"Name", "name", func(a, b File) bool { return strings.ToLower(a.Name) < strings.ToLower(b.Name) }},
	{"Size, largest first", "size", func(a, b File) bool { return a.Size > b.Size }},
	{"Deleted from", "from", func(a, b File) bool { return filepath.Dir(a.OriginalPath) < filepath.Dir(b.OriginalPath) }},
}

// sizeKey is f's size for the order by size: -1 while it is not known, so
// that it goes last
func (l fileList) sizeKey(f File) int64 {
	if l.sizeOf != nil {
		if n, ok := l.sizeOf(f); ok {
			return n
		}
		return -1
	}
	return f.Size
}

// sortFiles puts files in the chosen order, keeping the order they came in
// (newest first) where it does not tell them apart
func (l fileList) sortFiles(files []File) {
	if l.sort == 0 {
		return
	}
	less := sortOrders[l.sort].less
	if l.sort == sortBySize {
		less = func(a, b File) bool { return l.sizeKey(a) > l.sizeKey(b) }
	}
	slices.SortStableFunc(files, func(a, b File) int {
		switch {
		case less(a, b):
			return -1
		case less(b, a):
			return 1
		}
		return 0
	})
}

// newest and oldest are when the newest and the oldest of files were
// deleted, whatever order they are in
func newest(files []File) time.Time {
	t := files[0].DeletedAt
	for _, f := range files[1:] {
		if f.DeletedAt.After(t) {
			t = f.DeletedAt
		}
	}
	return t
}

func oldest(files []File) time.Time {
	t := files[0].DeletedAt
	for _, f := range files[1:] {
		if f.DeletedAt.Before(t) {
			t = f.DeletedAt
		}
	}
	return t
}

// fileList is the list of files the TUI shows, newest first, laid out by
// the view and narrowed by the filter.
type fileList struct {
	files []File // newest first
	view  string
	sort  int // the picker's order, an index into sortOrders
	// sizeOf is the size of a file's contents as far as it is known, for
	// the order by size
	sizeOf func(File) (int64, bool)

	// cwd is the directory gomi was started in; while scoped, the list
	// shows only what was deleted in it and under it. scopeSet is set once
	// the list has decided whether to start scoped, as startScope (the
	// ui.scope setting) says.
	cwd        string
	scoped     bool
	scopeSet   bool
	startScope string
	// open has the folds opened in places and batches, by their key
	open map[string]bool

	filter    textinput.Model
	filtering bool // the filter has the focus
	// cyc is where tab is going round the values of a term, if it is
	cyc *cycle
	// home is the home directory, written as ~ in from: and its values
	home string
	// pinned are the files the delete confirmation asks about; they stay
	// in the list whatever the filter says while it is open
	pinned []File

	cursor int // the row the cursor is on; never a day heading
	top    int // the first row shown
	shownN int // how many rows the view showed last, a page
}

// rowKind tells what a row of the list is
type rowKind int

const (
	rowDay  rowKind = iota // a day heading in recent
	rowFile                // a file
	rowFold                // a directory in places or a run in batches, with its files
)

// row is one line of the list
type row struct {
	kind rowKind

	// a day heading: the day and the files deleted on it
	day   string
	files []File

	// a file, and where it stands among the files of its run: first is the
	// first of them, last the last, and batch is set when the run removed
	// more than this file
	file               File
	first, last, batch bool

	// a fold: its key, the files of it the filter keeps and how many it has
	// in all, and whether it is open. A file in an open fold has depth 1,
	// and last set when it is the fold's last.
	key   string
	total int
	open  bool
	depth int
}

// selectable reports whether the cursor can be on r
func (r row) selectable() bool { return r.kind != rowDay }

// cursorKey names what the row is about, to find it again after the rows
// change
func (r row) cursorKey() string {
	switch r.kind {
	case rowFile:
		return r.file.TrashPath
	case rowFold:
		return "fold:" + r.key
	}
	return ""
}

// the prompts of the filter, in the picker and in the other views
const (
	pickerPrompt = "❯ "
	filterPrompt = "/ "
)

func newFileList() fileList {
	ti := textinput.New()
	ti.Prompt = filterPrompt
	return fileList{filter: ti, view: viewRecent, open: map[string]bool{}}
}

// setFiles replaces the files, keeping the cursor on the file it was on
// when that file is still there.
func (l *fileList) setFiles(files []File, now time.Time) {
	on := l.cursorKey(now)
	l.files = files
	sort.SliceStable(l.files, func(i, j int) bool {
		return l.files[i].DeletedAt.After(l.files[j].DeletedAt)
	})
	if !l.scopeSet {
		l.scopeSet = true
		switch l.startScope {
		case "here":
			l.scoped = l.cwd != ""
		case "all":
			l.scoped = false
		default:
			// what was deleted where gomi was started, when there is any;
			// else everything
			l.scoped = slices.ContainsFunc(l.files, l.here)
		}
	}
	if l.view != viewRecent && !l.opened(l.view) {
		l.setView(l.view, now)
		return
	}
	l.find(on, now)
}

// setView lays the files out by view, keeping the cursor on the file it
// was on, or on the fold the file is in when the fold is closed. A view
// shown for the first time opens its first fold.
func (l *fileList) setView(view string, now time.Time) {
	f, onFile := l.current(now)
	l.view = view
	l.filter.Prompt = filterPrompt
	if view == viewPicker {
		l.filter.Prompt = pickerPrompt
	}
	rows := l.rows(now)
	if view != viewRecent && len(rows) > 0 && !l.opened(view) {
		l.open[foldKey(view, rows[0].key)] = true
		// places opens the directories under where gomi was started too
		for _, r := range rows {
			if view == viewPlaces && r.kind == rowFold && l.underCwd(r.key) {
				l.open[foldKey(view, r.key)] = true
			}
		}
		l.open[view] = true // the view was shown
	}
	if !onFile {
		l.cursor = 0
		l.fixCursor(l.rows(now))
		return
	}
	l.find(f.TrashPath, now)
	if c, ok := l.current(now); !ok || c.TrashPath != f.TrashPath {
		l.find("fold:"+l.foldOf(f), now)
	}
}

// opened reports whether view has been shown already
func (l fileList) opened(view string) bool { return l.open[view] }

// find puts the cursor on the row of key, or on the first row
func (l *fileList) find(key string, now time.Time) {
	rows := l.rows(now)
	l.cursor = 0
	for i, r := range rows {
		if key != "" && r.cursorKey() == key {
			l.cursor = i
			break
		}
	}
	l.fixCursor(rows)
}

// cursorKey is the key of the row the cursor is on
func (l fileList) cursorKey(now time.Time) string {
	if r, ok := l.currentRow(now); ok {
		return r.cursorKey()
	}
	return ""
}

// query is the filter, lowercased
func (l fileList) query() string {
	return strings.ToLower(strings.TrimSpace(l.filter.Value()))
}

// matches reports whether f is shown under the filter (matchesQuery)
func (l fileList) matches(f File) bool {
	return l.matchesQuery(f, l.parsed())
}

// shown returns the files the filter keeps, newest first.
func (l fileList) shown() []File {
	var out []File
	for _, f := range l.files {
		if l.matches(f) {
			out = append(out, f)
		}
	}
	return out
}

// rows lays out the files the filter keeps, by the view
func (l fileList) rows(now time.Time) []row {
	switch l.view {
	case viewPlaces, viewBatches:
		return l.foldRows()
	case viewPicker:
		return l.pickRows()
	}
	return l.dayRows(now)
}

// foldOf is the key of the fold f is in, in the current view
func (l fileList) foldOf(f File) string {
	if l.view == viewPlaces {
		return filepath.Dir(f.OriginalPath)
	}
	// a file trashed without a run ID is a run of its own
	if f.RunID == "" {
		return f.TrashPath
	}
	return f.RunID
}

// foldKey keeps the folds of the two views apart in fileList.open
func foldKey(view, key string) string { return view + ":" + key }

// foldRows lays out places and batches: a fold for each directory or
// run, newest first, with its files under it when it is open. While the
// filter has words, the folds with files it keeps are open.
func (l fileList) foldRows() []row {
	type fold struct {
		key   string
		total int
		files []File
	}
	var folds []*fold
	byKey := map[string]*fold{}
	for _, f := range l.files {
		k := l.foldOf(f)
		g := byKey[k]
		if g == nil {
			g = &fold{key: k}
			byKey[k] = g
			folds = append(folds, g)
		}
		g.total++
		if l.matches(f) {
			g.files = append(g.files, f)
		}
	}
	folds = slices.DeleteFunc(folds, func(g *fold) bool { return len(g.files) == 0 })
	if l.sort != 0 {
		for _, g := range folds {
			l.sortFiles(g.files)
		}
		slices.SortStableFunc(folds, func(a, b *fold) int { return l.cmpFolds(a.key, a.files, b.key, b.files) })
	}
	var rows []row
	for _, g := range folds {
		open := l.open[foldKey(l.view, g.key)] || l.query() != ""
		rows = append(rows, row{kind: rowFold, key: g.key, files: g.files, total: g.total, open: open})
		if !open {
			continue
		}
		for i, f := range g.files {
			rows = append(rows, row{kind: rowFile, file: f, depth: 1, last: i == len(g.files)-1})
		}
	}
	return rows
}

// cmpFolds orders two folds, their keys and the files of each the filter
// keeps, by the chosen order: by their newest or oldest file, by the
// directory (places) or the first name (batches), by the size of their
// files together, a fold with none sized yet last, or by the directory
// they were deleted from. The files are in the chosen order already.
func (l fileList) cmpFolds(ka string, a []File, kb string, b []File) int {
	switch l.sort {
	case 1:
		return oldest(a).Compare(oldest(b))
	case 2:
		if l.view == viewPlaces {
			return strings.Compare(strings.ToLower(ka), strings.ToLower(kb))
		}
		return strings.Compare(strings.ToLower(a[0].Name), strings.ToLower(b[0].Name))
	case sortBySize:
		size := func(files []File) int64 {
			total, known := int64(0), false
			for _, f := range files {
				if n := l.sizeKey(f); n >= 0 {
					total, known = total+n, true
				}
			}
			if !known {
				return -1
			}
			return total
		}
		sa, sb := size(a), size(b)
		switch {
		case sa > sb:
			return -1
		case sa < sb:
			return 1
		}
		return 0
	case 4:
		return strings.Compare(filepath.Dir(a[0].OriginalPath), filepath.Dir(b[0].OriginalPath))
	}
	return newest(b).Compare(newest(a))
}

// toggle opens or closes the fold the cursor is on, or closes the one the
// file it is on is in and moves to the fold; open says which.
func (l *fileList) toggle(open bool, now time.Time) {
	r, ok := l.currentRow(now)
	if !ok || !l.folds() {
		return
	}
	switch {
	case r.kind == rowFold:
		l.open[foldKey(l.view, r.key)] = open
	case r.kind == rowFile && !open:
		k := l.foldOf(r.file)
		l.open[foldKey(l.view, k)] = false
		l.find("fold:"+k, now)
	}
}

// dayRows lays out recent: the files under their days, newest day first,
// in the chosen order under each. The files one run deleted are joined
// where they are next to each other.
func (l fileList) dayRows(now time.Time) []row {
	var days [][]File
	day := ""
	for _, f := range l.shown() {
		if d := dayLabel(f.DeletedAt, now); d != day || len(days) == 0 {
			days = append(days, nil)
			day = d
		}
		days[len(days)-1] = append(days[len(days)-1], f)
	}
	var rows []row
	for _, files := range days {
		l.sortFiles(files)
		rows = append(rows, row{kind: rowDay, day: dayLabel(files[0].DeletedAt, now), files: files})
		for i, f := range files {
			first := i == 0 || !sameRun(files[i-1], f)
			last := i == len(files)-1 || !sameRun(files[i+1], f)
			rows = append(rows, row{kind: rowFile, file: f, first: first, last: last, batch: !first || !last})
		}
	}
	return rows
}

// sameRun reports whether a and b were removed by one run of gomi. Files
// trashed without a run ID are each a run of their own.
func sameRun(a, b File) bool {
	return a.RunID != "" && a.RunID == b.RunID
}

// dayLabel names the day t falls on, seen from now: Today, Yesterday, the
// weekday within a week, else the date.
func dayLabel(t, now time.Time) string {
	t = t.In(now.Location())
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch days := int(today.Sub(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())).Hours() / 24); {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days < 7:
		return t.Format("Monday")
	}
	return t.Format("Mon, Jan 2")
}

// current returns the file the cursor is on
func (l fileList) current(now time.Time) (File, bool) {
	r, ok := l.currentRow(now)
	if !ok || r.kind != rowFile {
		return File{}, false
	}
	return r.file, true
}

// currentRow returns the row the cursor is on
func (l fileList) currentRow(now time.Time) (row, bool) {
	rows := l.rows(now)
	if l.cursor < 0 || l.cursor >= len(rows) || !rows[l.cursor].selectable() {
		return row{}, false
	}
	return rows[l.cursor], true
}

// fixCursor puts the cursor on a row it can be on, the next one down if
// it is on a heading, and keeps it within the rows.
func (l *fileList) fixCursor(rows []row) {
	if len(rows) == 0 {
		l.cursor, l.top = 0, 0
		return
	}
	l.cursor = min(max(l.cursor, 0), len(rows)-1)
	for i := l.cursor; i < len(rows); i++ {
		if rows[i].selectable() {
			l.cursor = i
			return
		}
	}
	for i := l.cursor; i >= 0; i-- {
		if rows[i].selectable() {
			l.cursor = i
			return
		}
	}
}

// move moves the cursor by n rows, down when n is positive, past headings.
func (l *fileList) move(n int, now time.Time) {
	rows := l.rows(now)
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	i := l.cursor
	for ; n > 0; n-- {
		j := i + step
		for j >= 0 && j < len(rows) && !rows[j].selectable() {
			j += step
		}
		if j < 0 || j >= len(rows) {
			break
		}
		i = j
	}
	l.cursor = i
}

// moveFile moves the cursor by n files, past headings and folds, and
// stays where it is when there is no file that way
func (l *fileList) moveFile(n int, now time.Time) {
	rows := l.rows(now)
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	i := l.cursor
	for ; n > 0; n-- {
		j := i + step
		for j >= 0 && j < len(rows) && rows[j].kind != rowFile {
			j += step
		}
		if j < 0 || j >= len(rows) {
			break
		}
		i = j
	}
	l.cursor = i
}

// toStart and toEnd move the cursor to the first and the last file.
func (l *fileList) toStart(now time.Time) {
	l.cursor = 0
	l.fixCursor(l.rows(now))
}

func (l *fileList) toEnd(now time.Time) {
	rows := l.rows(now)
	l.cursor = len(rows) - 1
	l.fixCursor(rows)
}

// scroll keeps the cursor within the n rows shown, and the heading of its
// day above it when there is room.
func (l *fileList) scroll(rows []row, n int) {
	if n < 1 {
		return
	}
	if l.cursor < l.top {
		l.top = l.cursor
		if l.top > 0 && rows[l.top-1].kind == rowDay {
			l.top--
		}
	}
	if l.cursor >= l.top+n {
		l.top = l.cursor - n + 1
	}
	l.top = min(l.top, max(0, len(rows)-n))
	l.top = max(l.top, 0)
}

// pickRows lays out the picker: a row a file, the best matches of the
// filter first, or in the chosen order when the filter is empty
func (l fileList) pickRows() []row {
	files := l.shown()
	q := l.parsed().Text()
	if q == "" {
		l.sortFiles(files)
	} else {
		slices.SortStableFunc(files, func(a, b File) int {
			sa, _ := pickScore(a, q)
			sb, _ := pickScore(b, q)
			return sa - sb
		})
	}
	rows := make([]row, len(files))
	for i, f := range files {
		rows[i] = row{kind: rowFile, file: f}
	}
	return rows
}

// pickScore tells how well q, lowercased, matches f, lower being better:
// its letters in f's name in order, the closer together the better; else
// in where f was deleted from and its name, after every name match.
func pickScore(f File, q string) (int, bool) {
	if pos := fuzzyRunes(f.Name, q); pos != nil {
		return pos[len(pos)-1] - pos[0] - len(pos) + 1, true
	}
	if pos := fuzzyRunes(f.OriginalPath, q); pos != nil {
		return 1000 + pos[len(pos)-1] - pos[0], true
	}
	return 0, false
}

// fuzzyRunes finds the runes of q, lowercased, in s in order, ignoring
// case, and returns where they are in s, in runes; nil when they are not
// all there. Each is taken as early as it can be.
func fuzzyRunes(s, q string) []int {
	rq := []rune(q)
	if len(rq) == 0 {
		return nil
	}
	var pos []int
	j := 0
	for i, c := range []rune(s) {
		if j < len(rq) && unicode.ToLower(c) == rq[j] {
			pos = append(pos, i)
			j++
		}
	}
	if j < len(rq) {
		return nil
	}
	return pos
}

// folds reports whether the view folds the files, so that l and h open
// and close; elsewhere they move by a page
func (l fileList) folds() bool {
	return l.view == viewPlaces || l.view == viewBatches
}

// here reports whether f was deleted where gomi was started or under it
func (l fileList) here(f File) bool {
	return l.underCwd(filepath.Dir(f.OriginalPath))
}

// underCwd reports whether dir is where gomi was started or under it
func (l fileList) underCwd(dir string) bool {
	if l.cwd == "" {
		return false
	}
	prefix := l.cwd
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return dir == l.cwd || strings.HasPrefix(dir, prefix)
}

// setScope shows only what was deleted where gomi was started, or
// everything, keeping the cursor on its file when it is still shown
func (l *fileList) setScope(scoped bool, now time.Time) {
	on := l.cursorKey(now)
	l.scoped = scoped
	l.find(on, now)
}
