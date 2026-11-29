package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gomi/internal/config"
	"github.com/babarot/gomi/internal/trash"
)

var listNow = time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

func listFile(name string, ago time.Duration, runID string) File {
	return File{File: &trash.File{
		Name:         name,
		OriginalPath: "/home/user/" + name,
		TrashPath:    "/trash/" + name,
		DeletedAt:    listNow.Add(-ago),
		RunID:        runID,
	}}
}

func testList() *fileList {
	l := newFileList()
	l.setFiles([]File{
		listFile("old", 30*24*time.Hour, ""),
		listFile("a", time.Hour, "run"),
		listFile("b", time.Hour+time.Second, "run"),
		listFile("c", 26*time.Hour, ""),
	}, listNow)
	return &l
}

func TestDayLabel(t *testing.T) {
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{time.Hour, "Today"},
		{12 * time.Hour, "Today"}, // 00:00 the same day
		{13 * time.Hour, "Yesterday"},
		{3 * 24 * time.Hour, "Thursday"},
		{8 * 24 * time.Hour, "Sat, Jun 7"},
	}
	for _, tt := range tests {
		if got := dayLabel(listNow.Add(-tt.ago), listNow); got != tt.want {
			t.Errorf("dayLabel(%v ago) = %q, want %q", tt.ago, got, tt.want)
		}
	}
}

func TestFileList_Rows(t *testing.T) {
	rows := testList().rows(listNow)
	var got []string
	for _, r := range rows {
		switch {
		case r.kind == rowDay:
			got = append(got, r.day)
		case r.batch && r.first:
			got = append(got, "┌"+r.file.Name)
		case r.batch && r.last:
			got = append(got, "└"+r.file.Name)
		default:
			got = append(got, r.file.Name)
		}
	}
	want := []string{"Today", "┌a", "└b", "Yesterday", "c", "Fri, May 16", "old"}
	if len(got) != len(want) {
		t.Fatalf("rows = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rows = %q, want %q", got, want)
		}
	}
}

func TestFileList_MoveSkipsHeadings(t *testing.T) {
	l := testList()
	names := func() string {
		f, _ := l.current(listNow)
		return f.Name
	}
	if got := names(); got != "a" {
		t.Fatalf("cursor starts on %q, want a", got)
	}
	l.move(2, listNow) // past the Yesterday heading
	if got := names(); got != "c" {
		t.Errorf("after 2 down, cursor on %q, want c", got)
	}
	l.move(10, listNow) // stops at the last file
	if got := names(); got != "old" {
		t.Errorf("after 10 down, cursor on %q, want old", got)
	}
	l.toStart(listNow)
	if got := names(); got != "a" {
		t.Errorf("after toStart, cursor on %q, want a", got)
	}
}

func TestFileList_Filter(t *testing.T) {
	l := testList()
	l.filter.SetValue("OL") // case does not matter
	shown := l.shown()
	if len(shown) != 1 || shown[0].Name != "old" {
		t.Errorf("shown = %v, want [old]", shown)
	}
	// the place a file was deleted from matches too
	l.filter.SetValue(filepath.FromSlash("home/user"))
	if got := len(l.shown()); got != 4 {
		t.Errorf("shown %d files for the place, want 4", got)
	}
}

func TestFileList_SetFilesKeepsCursor(t *testing.T) {
	l := testList()
	l.move(2, listNow) // on c
	files := []File{listFile("c", 26*time.Hour, ""), listFile("old", 30*24*time.Hour, "")}
	l.setFiles(files, listNow) // a and b were deleted
	if f, _ := l.current(listNow); f.Name != "c" {
		t.Errorf("cursor on %q after reloading, want c", f.Name)
	}
}

func TestSameRun(t *testing.T) {
	a, b := listFile("a", 0, ""), listFile("b", 0, "")
	if sameRun(a, b) {
		t.Error("files without a run ID are not one run")
	}
}

func TestUIHeight(t *testing.T) {
	tests := []struct {
		spec    string
		term    int
		cursorY int
		want    int
	}{
		{"auto", 40, 10, 30}, // the rows below the prompt
		{"auto", 40, 38, 20}, // at least half the terminal
		{"auto", 40, -1, 20}, // the cursor is not known
		{"", 40, 0, 40},      // auto by default
		{"100%", 40, 30, 40},
		{"50%", 40, 0, 20},
		{"30", 40, 0, 30},
		{"30", 20, 0, 20}, // never taller than the terminal
		{"1", 40, 0, minHeight},
	}
	for _, tt := range tests {
		if got := uiHeight(tt.spec, tt.term, tt.cursorY); got != tt.want {
			t.Errorf("uiHeight(%q, %d, %d) = %d, want %d", tt.spec, tt.term, tt.cursorY, got, tt.want)
		}
	}
}

func TestShortPath(t *testing.T) {
	tests := []struct {
		path string
		w    int
		want string
	}{
		{"~/projects/gomi", 30, "~/projects/gomi"},
		{"/private/tmp/claude/abcdef/scratchpad/pr", 26, "/private/…/scratchpad/pr"},
		// only the last part fits whole, so the one before it is cut
		{"/private/tmp/claude/fee7ca5a-5176-4dc0/scratchpad", 32, "/private/…/fee7ca5a-…/scratchpad"},
	}
	for _, tt := range tests {
		// paths are written with the separator of the OS
		path, want := filepath.FromSlash(tt.path), filepath.FromSlash(tt.want)
		if got := shortPath(path, tt.w); got != want {
			t.Errorf("shortPath(%q, %d) = %q, want %q", path, tt.w, got, want)
		}
	}
}

func TestMatchRunes(t *testing.T) {
	// Ⱥ takes two bytes and its lower case three, so byte offsets of the
	// lowercased name do not fit the name
	if i, n := matchRunes("Ⱥ.txt", "txt"); i != 2 || n != 3 {
		t.Errorf("matchRunes = %d, %d, want 2, 3", i, n)
	}
	if _, n := matchRunes("main.go", "xyz"); n != 0 {
		t.Errorf("matchRunes found %d runes of a query not there", n)
	}
}

func TestView_UnicodeFilter(t *testing.T) {
	m := newTestModel()
	m.list.setFiles([]File{listFile("Ⱥ.txt", time.Hour, "")}, listNow)
	m.list.filter.SetValue("txt")
	_ = m.View() // must not panic
}

// The confirmation is a line of the view, so it shows however short the
// UI is, with the list still there
func TestView_ConfirmInShortUI(t *testing.T) {
	m := newTestModel()
	m.height = minHeight
	a, b := listFile("a", time.Hour, ""), listFile("b", 2*time.Hour, "")
	m.list.setFiles([]File{a, b}, listNow)
	m.state.OpenConfirm([]File{a, b})
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "permanently delete 2 files") {
		t.Errorf("the confirmation is not shown:\n%s", view)
	}
	if lines := strings.Count(view, "\n") + 1; lines > minHeight {
		t.Errorf("the view takes %d lines, more than the %d of the UI:\n%s", lines, minHeight, view)
	}
}

func TestQueueSizes(t *testing.T) {
	m := newTestModel()
	var files []File
	for _, name := range []string{"d1", "d2", "d3"} {
		f := listFile(name, time.Hour, "")
		f.IsDir = true
		files = append(files, f)
	}
	known := listFile("f", time.Hour, "")
	known.SizeKnown = true
	files = append(files, known)

	// two start at once; a file whose size is known is not queued
	if got := len(m.queueSizes(files)); got != listSizers {
		t.Errorf("started %d, want %d", got, listSizers)
	}
	if got := len(m.sizeQueue); got != 1 {
		t.Errorf("queued %d, want 1", got)
	}
	// queueing again, as after a delete, does not start more than there is
	// room for
	if got := len(m.queueSizes(files)); got != 0 {
		t.Errorf("queueing again started %d while %d are being sized", got, listSizers)
	}
	// each one done starts the next
	updated, cmd := m.Update(sizeLoadedMsg{path: "/trash/d1", size: 1, queued: true})
	m = asModel(t, updated)
	if cmd == nil || len(m.sizeQueue) != 0 || m.sizing != listSizers {
		t.Errorf("the next directory did not start: queue %d, sizing %d", len(m.sizeQueue), m.sizing)
	}
}

// group by where files came from has a heading for each directory, the
// files under it, as places had a fold for each
func TestFileList_GroupByFrom(t *testing.T) {
	l := testList()
	l.sort = sortByFrom
	rows := l.rows(listNow)
	// every file was deleted from /home/user, so one heading
	if len(rows) != 5 || rows[0].kind != rowDay || len(rows[0].files) != 4 {
		t.Fatalf("rows = %d, first %v; want one heading of 4 files", len(rows), rows[0].kind)
	}
	for _, r := range rows[1:] {
		if !r.dated || r.batch {
			t.Errorf("%s: dated %v, batch %v; want the day and no join", r.file.Name, r.dated, r.batch)
		}
	}
}

func TestFileList_BatchesKeepsCursorOnFile(t *testing.T) {
	l := testList()
	l.move(1, listNow) // on b, which the run "run" deleted with a
	l.setView(viewBatches, listNow)
	// the first fold (a and b) opens, so the cursor stays on b
	if f, ok := l.current(listNow); !ok || f.Name != "b" {
		t.Errorf("cursor on %v after switching, want b", f.Name)
	}
	// closing from a file moves to its fold
	l.toggle(false, listNow)
	if r, ok := l.currentRow(listNow); !ok || r.kind != rowFold || r.key != "run" {
		t.Errorf("cursor on %+v after closing, want the fold of run", r.key)
	}
}

func TestStartView(t *testing.T) {
	cfg := config.UI{View: "batches", Views: []string{"group", "batches"}}
	if got := startView(cfg); got != "batches" {
		t.Errorf("startView = %q, want batches", got)
	}
	// a view ui.views does not have starts with the first of them
	cfg.View = "picker"
	if got := startView(cfg); got != "group" {
		t.Errorf("startView = %q, want group", got)
	}
}

// recent and places, the names before group, are read as group, places by
// where files came from; ui.views keeps each view once
func TestReadViews(t *testing.T) {
	tests := []struct {
		view      string
		views     []string
		wantView  string
		wantViews []string
		wantSort  int
	}{
		{"places", []string{"recent", "places", "batches", "picker"}, "group", []string{"group", "batches", "picker"}, sortByFrom},
		{"recent", []string{"recent", "places", "batches", "picker"}, "group", []string{"group", "batches", "picker"}, 0},
		{"batches", []string{"places", "batches"}, "batches", []string{"group", "batches"}, 0},
		{"group", nil, "group", nil, 0},
	}
	for _, tt := range tests {
		cfg, sort := readViews(config.UI{View: tt.view, Views: tt.views})
		if cfg.View != tt.wantView || !slices.Equal(cfg.Views, tt.wantViews) || sort != tt.wantSort {
			t.Errorf("readViews(%q, %v) = %q, %v, %d; want %q, %v, %d", tt.view, tt.views, cfg.View, cfg.Views, sort, tt.wantView, tt.wantViews, tt.wantSort)
		}
	}
}

func TestFuzzyRunes(t *testing.T) {
	if got := fuzzyRunes("notes.txt", "nts"); len(got) != 3 || got[0] != 0 || got[1] != 2 || got[2] != 4 {
		t.Errorf("fuzzyRunes = %v, want [0 2 4]", got)
	}
	if got := fuzzyRunes("notes", "x"); got != nil {
		t.Errorf("fuzzyRunes found %v of a letter not there", got)
	}
}

func TestFileList_PickerRanksCloseMatchesFirst(t *testing.T) {
	l := newFileList()
	l.setFiles([]File{
		listFile("n-o-t-e-s", time.Hour, ""), // the letters far apart, newer
		listFile("notes", 2*time.Hour, ""),   // close together
	}, listNow)
	l.setView(viewPicker, listNow)
	l.filter.SetValue("note")
	rows := l.rows(listNow)
	if len(rows) != 2 || rows[0].file.Name != "notes" {
		t.Errorf("first match = %q, want notes", rows[0].file.Name)
	}
}

func TestShortAgo(t *testing.T) {
	defer func(f func() time.Time) { now = f }(now)
	now = func() time.Time { return listNow }
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{30 * time.Second, "now"},
		{33 * time.Minute, "33m ago"},
		{23 * time.Hour, "23h ago"},
		{6 * 24 * time.Hour, "6d ago"},
		{30 * 24 * time.Hour, "May 16"},
	}
	for _, tt := range tests {
		got := shortAgo(listNow.Add(-tt.ago))
		if got != tt.want || len(got) > agoWidth {
			t.Errorf("shortAgo(%v ago) = %q, want %q within %d columns", tt.ago, got, tt.want, agoWidth)
		}
	}
}

func TestFileList_Scope(t *testing.T) {
	sub := listFile("sub", time.Hour, "")
	sub.OriginalPath = filepath.FromSlash("/home/user/src/sub")
	other := listFile("other", 2*time.Hour, "")
	other.OriginalPath = filepath.FromSlash("/var/other")
	files := []File{sub, other}

	l := newFileList()
	l.cwd = filepath.FromSlash("/home/user")
	l.setFiles(files, listNow)
	if !l.scoped || len(l.shown()) != 1 {
		t.Fatalf("scoped %v with %d files; want true with 1", l.scoped, len(l.shown()))
	}
	l.setScope(false, listNow)
	if f, _ := l.current(listNow); f.Name != "sub" || len(l.shown()) != 2 {
		t.Errorf("all: cursor on %q with %d files; want sub with 2", f.Name, len(l.shown()))
	}
	// a later load keeps the scope it has
	l.setFiles(files, listNow)
	if l.scoped {
		t.Error("a reload scoped the list again")
	}

	// nothing was deleted here: start with everything
	l = newFileList()
	l.cwd = filepath.FromSlash("/srv")
	l.setFiles(files, listNow)
	if l.scoped {
		t.Error("scoped with nothing deleted in the directory")
	}

	// ui.scope decides it, whatever was deleted here
	for scope, want := range map[string]bool{"here": true, "all": false} {
		l = newFileList()
		l.cwd = filepath.FromSlash("/srv")
		if scope == "all" {
			l.cwd = filepath.FromSlash("/home/user")
		}
		l.startScope = scope
		l.setFiles(files, listNow)
		if l.scoped != want {
			t.Errorf("scope %s: scoped %v, want %v", scope, l.scoped, want)
		}
	}

	// the root holds everything
	l = newFileList()
	l.cwd = string(filepath.Separator)
	if !l.underCwd(filepath.FromSlash("/var")) {
		t.Error("/var is not under /")
	}
}

// On a narrow terminal the question gives way and the keys stay
func TestConfirmLine_KeysStayWhenNarrow(t *testing.T) {
	m := newTestModel()
	var files []File
	for _, name := range []string{"a", "b", "c"} {
		files = append(files, listFile(name, time.Hour, ""))
	}
	m.list.setFiles(files, listNow)
	m.state.OpenConfirm(files)
	for _, w := range []int{30, 40, 50} {
		m.width = w
		line := ansi.Strip(m.confirmLine())
		if !strings.HasSuffix(line, "y delete · esc keep") {
			t.Errorf("width %d: the keys are cut: %q", w, line)
		}
		if got := ansi.StringWidth(line); got > w {
			t.Errorf("width %d: the line is %d wide: %q", w, got, line)
		}
	}
}

// The bands of group follow the order: a name that does not start with A
// to Z goes under #, first; a size goes under its unit, and a size not
// known yet under "being sized", last
func TestFileList_Bands(t *testing.T) {
	sized := func(name string, size int64, known bool) File {
		f := listFile(name, time.Hour, "")
		f.Size, f.SizeKnown = size, known
		return f
	}
	l := newFileList()
	l.sizeOf = func(f File) (int64, bool) { return f.Size, f.SizeKnown }
	l.setFiles([]File{
		sized(".cache", 3<<30, true), sized("2026.pdf", 100<<10, true), sized("Makefile", 2<<20, true),
		sized("main.go", 800, true), sized("ünicode", 5<<40, true), sized("dir", 0, false),
	}, listNow)
	heads := func() []string {
		var out []string
		for _, r := range l.rows(listNow) {
			if r.kind == rowDay {
				out = append(out, fmt.Sprintf("%s:%d", r.day, len(r.files)))
			}
		}
		return out
	}
	l.sort = 2
	if got, want := heads(), []string{"#:3", "D:1", "M:2"}; !slices.Equal(got, want) {
		t.Errorf("name bands = %v, want %v", got, want)
	}
	l.sort = sortBySize
	if got, want := heads(), []string{"TB:1", "GB:1", "MB:1", "KB:1", "B:1", "being sized:1"}; !slices.Equal(got, want) {
		t.Errorf("size bands = %v, want %v", got, want)
	}
}

// a selects the band the cursor is in: by where files came from, only the
// files of that very directory, not those of a directory under it
func TestFileList_BandFilesExactDirectory(t *testing.T) {
	from := func(name, dir string) File {
		f := listFile(name, time.Hour, "")
		f.OriginalPath = filepath.Join(dir, name)
		return f
	}
	l := newFileList()
	l.home = "/home/user"
	l.setFiles([]File{
		from("a", "/home/user/src"), from("b", "/home/user/src/webapp"), from("c", "/home/user/src"), from("d", "/home/user/src-old"),
	}, listNow)
	l.sort = sortByFrom
	l.fixCursor(l.rows(listNow)) // on a, under ~/src
	var names []string
	for _, f := range l.bandFiles(listNow) {
		names = append(names, f.Name)
	}
	if want := []string{"a", "c"}; !slices.Equal(names, want) {
		t.Errorf("band files = %v, want %v", names, want)
	}
}

// ctrl+a selects every file shown, and drops them all when they are all
// selected; a selects the band under the cursor
func TestUpdate_SelectAllAndBand(t *testing.T) {
	withNow(t)
	m := newTestModel()
	a, b, c := listFile("a", time.Hour, ""), listFile("b", 2*time.Hour, ""), listFile("c", 30*time.Hour, "")
	m.list.setFiles([]File{a, b, c}, listNow)
	ctrlA := tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}

	updated, _ := m.Update(ctrlA)
	m = asModel(t, updated)
	if len(m.selection.items) != 3 {
		t.Fatalf("ctrl+a selected %d, want 3", len(m.selection.items))
	}
	updated, _ = m.Update(ctrlA)
	m = asModel(t, updated)
	if len(m.selection.items) != 0 {
		t.Fatalf("ctrl+a again left %d selected, want 0", len(m.selection.items))
	}

	// a and b were deleted today, c yesterday
	updated, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	m = asModel(t, updated)
	if len(m.selection.items) != 2 || m.selection.Contains(c) {
		t.Errorf("a selected %v, want a and b", m.selection.items)
	}
	if f, _ := m.list.current(listNow); f != a {
		t.Errorf("a moved the cursor to %v", f.Name)
	}
}
