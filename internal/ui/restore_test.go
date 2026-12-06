package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gomi/internal/trash"
	gomifs "github.com/babarot/gomi/internal/utils/fs"
)

// restoreTrash restores files by writing them where they go back, and
// puts files by removing them, recording both
type restoreTrash struct {
	trash.Trash
	restored map[string]string // trash path: where it went back
	put      []string
	fail     map[string]error // by name: what Restore returns
	failPut  error
	// during is called while a file is restored
	during func(name string)
}

func newRestoreTrash() *restoreTrash {
	return &restoreTrash{restored: map[string]string{}, fail: map[string]error{}}
}

func (r *restoreTrash) Restore(f *trash.File, dst string) error {
	if r.during != nil {
		r.during(f.Name)
	}
	err := r.fail[f.Name]
	if err != nil && !errors.Is(err, gomifs.ErrSourceRemains) && !errors.Is(err, trash.ErrAfterMove) {
		return err
	}
	if _, lerr := os.Lstat(dst); lerr == nil {
		return trash.ErrFileExists
	}
	if mkErr := os.MkdirAll(filepath.Dir(dst), 0o755); mkErr != nil {
		return mkErr
	}
	if wErr := os.WriteFile(dst, []byte("from trash"), 0o644); wErr != nil {
		return wErr
	}
	r.restored[f.TrashPath] = dst
	return err
}

func (r *restoreTrash) Put(src string) error {
	if r.failPut != nil {
		return r.failPut
	}
	r.put = append(r.put, src)
	return os.Remove(src)
}

// restoreModel is a list of files deleted from dir, at the given times
// ago; a name with a slash goes back under dir's subdirectory
func restoreModel(t *testing.T, tr trash.Trash, dir string, names ...string) Model {
	t.Helper()
	m := newTestModel()
	m.trash = tr
	m.state.SetView(ListView)
	var files []File
	for i, name := range names {
		files = append(files, File{File: &trash.File{
			Name:         filepath.Base(name),
			OriginalPath: filepath.Join(dir, name),
			TrashPath:    fmt.Sprintf("/trash/%d-%s", i, filepath.Base(name)),
			DeletedAt:    time.Now().Add(-time.Duration(i+1) * time.Hour),
		}})
	}
	m.files = files
	m.list.setFiles(files, now())
	return m
}

// press sends keys to m, running what they start until it is done
func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		updated, cmd := m.Update(keyMsg(k))
		m = run(t, asModel(t, updated), cmd)
	}
	return m
}

// run runs cmd and what restoring a file returns, feeding m the results
func run(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	// a timer (a blink, a status cleared, the spinner) is not waited for
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-got:
	case <-time.After(50 * time.Millisecond):
		return m
	}
	switch msg := msg.(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			m = run(t, m, c)
		}
	case restoredMsg:
		updated, next := m.Update(msg)
		m = run(t, asModel(t, updated), next)
	}
	return m
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func quitting(m Model) bool { return m.state.current == Quitting }

// With nothing in the way and restore.confirm off, enter restores at once
// and the UI ends
func TestRestore_NothingInTheWay(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "a.txt")

	m = press(t, m, "enter")
	if !quitting(m) {
		t.Fatal("the UI did not end after the file was restored")
	}
	if got := readFile(t, filepath.Join(dir, "a.txt")); got != "from trash" {
		t.Errorf("a.txt = %q", got)
	}
	if len(m.report) != 1 || !m.report[0].Restored() {
		t.Errorf("report = %+v, want a.txt restored", m.report)
	}
}

// restore.confirm asks on the status line; esc goes back with the
// selection kept, y restores
func TestRestore_Confirm(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "a.txt", "b.txt")
	m.restoreConfirm = true

	m = press(t, m, "space", "space", "enter")
	if m.restore == nil || m.restore.phase != phaseConfirm {
		t.Fatal("enter did not ask on the status line")
	}
	if got := ansi.Strip(m.restoreLine()); !strings.Contains(got, "restore 2 files?") {
		t.Errorf("status line = %q", got)
	}
	m = press(t, m, "esc")
	if m.restore != nil || len(tr.restored) != 0 {
		t.Fatal("esc did not go back without restoring")
	}
	if len(m.selection.items) != 2 {
		t.Errorf("esc dropped the selection: %d files", len(m.selection.items))
	}
	m = press(t, m, "enter", "y")
	if !quitting(m) || len(tr.restored) != 2 {
		t.Fatalf("y restored %d files, quitting %v", len(tr.restored), quitting(m))
	}
}

// A file whose name is taken opens the pane with a new name suggested;
// enter restores it under that name and keeps what is there
func TestRestore_TakenRenames(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "notes.txt"), "keep me")
	writeFile(t, filepath.Join(dir, "notes_1.txt"), "keep me too")
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "notes.txt")

	m = press(t, m, "enter")
	if !m.paneShown() {
		t.Fatal("a taken name did not open the pane")
	}
	if it := m.restore.items[0]; it.kind != restoreRename || it.name != "notes_2.txt" {
		t.Fatalf("item = %v %q, want rename to notes_2.txt", it.kind, it.name)
	}
	m = press(t, m, "enter")
	if !quitting(m) {
		t.Fatal("the UI did not end")
	}
	if got := readFile(t, filepath.Join(dir, "notes.txt")); got != "keep me" {
		t.Errorf("notes.txt = %q, want it kept", got)
	}
	if got := readFile(t, filepath.Join(dir, "notes_2.txt")); got != "from trash" {
		t.Errorf("notes_2.txt = %q", got)
	}
}

// r edits the name in the row; a name that is taken or has a slash is
// refused, and esc keeps the name before
func TestRestore_EditName(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "keep me")
	writeFile(t, filepath.Join(dir, "b.txt"), "keep me too")
	m := restoreModel(t, newRestoreTrash(), dir, "a.txt")
	m = press(t, m, "enter")

	m = press(t, m, "r", "ctrl+u")
	m = press(t, m, strings.Split("b.txt", "")...)
	m = press(t, m, "enter")
	if m.restore.phase != phaseEdit || !strings.Contains(m.restore.editErr, "taken") {
		t.Fatalf("a taken name was taken: phase %v, err %q", m.restore.phase, m.restore.editErr)
	}
	m = press(t, m, "esc")
	if it := m.restore.items[0]; it.name != "a_1.txt" {
		t.Errorf("esc changed the name to %q", it.name)
	}

	m = press(t, m, "r", "ctrl+u")
	m = press(t, m, strings.Split("メモ 1.txt", "")...)
	m = press(t, m, "enter")
	if it := m.restore.items[0]; m.restore.phase != phasePane || it.name != "メモ 1.txt" {
		t.Errorf("phase %v name %q, want the name taken", m.restore.phase, it.name)
	}
}

func TestRestoreRound_Validate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "taken"), "")
	r := &restoreRound{items: []restoreItem{
		{file: File{File: &trash.File{OriginalPath: filepath.Join(dir, "a")}}, kind: restoreRename, name: "a_1"},
		{file: File{File: &trash.File{OriginalPath: filepath.Join(dir, "b")}}, kind: restoreRename, name: "b_1"},
	}}
	for name, want := range map[string]string{
		"":      "empty",
		"x/y":   "/",
		".":     "cannot be",
		"..":    "cannot be",
		"taken": "taken",
		"b_1":   "taken", // another file of the restore goes back as it
		"a 2":   "",
		"日本語":   "",
	} {
		got := r.validate(0, name)
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("validate(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestCandidate(t *testing.T) {
	for _, tt := range []struct {
		name string
		dir  bool
		want string
	}{
		{"notes.txt", false, "notes_1.txt"},
		{"archive.tar.gz", false, "archive.tar_1.gz"},
		{".bashrc", false, ".bashrc_1"},
		{"Makefile", false, "Makefile_1"},
		{"src.d", true, "src.d_1"},
	} {
		f := File{File: &trash.File{OriginalPath: "/w/" + tt.name, IsDir: tt.dir}}
		if got := candidate(f, 1); got != tt.want {
			t.Errorf("candidate(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// Two files of the same place: the newer goes back under its name, the
// older is asked about
func TestRestore_SameOriginalPath(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "a.txt", "a.txt")
	m = press(t, m, "space", "space", "enter")
	if !m.paneShown() {
		t.Fatal("two files of one place did not open the pane")
	}
	newer, older := m.restore.items[0], m.restore.items[1]
	if newer.kind != restoreBack || older.conflict != conflictRound || older.name != "a_1.txt" {
		t.Fatalf("newer %v, older %v %v %q", newer.kind, older.kind, older.conflict, older.name)
	}
	if m.restore.cursor != 1 {
		t.Errorf("cursor = %d, want it on the older", m.restore.cursor)
	}
	// replace is only for what is there now, never for a file restored
	m = press(t, m, "o")
	if m.restore.items[1].kind == restoreReplace {
		t.Error("o replaced a file the same restore puts back")
	}
	m = press(t, m, "enter")
	if !quitting(m) || len(tr.restored) != 2 {
		t.Fatalf("restored %d, quitting %v", len(tr.restored), quitting(m))
	}
	if tr.restored[newer.file.TrashPath] != filepath.Join(dir, "a.txt") {
		t.Errorf("the newer went to %q", tr.restored[newer.file.TrashPath])
	}
}

// o puts what is there in the trash, then restores
func TestRestore_Replace(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "a.txt")
	writeFile(t, there, "old")
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "a.txt")
	m = press(t, m, "enter", "o", "enter")
	if !quitting(m) {
		t.Fatal("the UI did not end")
	}
	if len(tr.put) != 1 || tr.put[0] != there {
		t.Errorf("put = %v, want %s", tr.put, there)
	}
	if got := readFile(t, there); got != "from trash" {
		t.Errorf("a.txt = %q", got)
	}
	if !m.report[0].Replaced() {
		t.Error("the report does not say the file was replaced")
	}
}

// s skips; with every file skipped, enter goes back to the list
func TestRestore_SkipAll(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "keep")
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "a.txt")
	m = press(t, m, "enter", "s", "enter")
	if m.restore != nil || quitting(m) {
		t.Fatal("enter with every file skipped did not go back to the list")
	}
	if m.status != "nothing to restore" {
		t.Errorf("status = %q", m.status)
	}
	if len(tr.restored) != 0 {
		t.Errorf("restored %v", tr.restored)
	}
}

// A file that cannot be restored keeps the UI open with the pane telling
// why; the files restored are done, and the list drops them
func TestRestore_Fails(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	tr.fail["b.txt"] = errors.New("permission denied")
	m := restoreModel(t, tr, dir, "a.txt", "b.txt")
	m = press(t, m, "space", "space", "enter")
	if quitting(m) || !m.paneShown() {
		t.Fatal("a failure did not keep the pane open")
	}
	if !m.restore.items[0].done() || !m.restore.items[1].failed() {
		t.Fatalf("items = %+v", m.restore.items)
	}
	if len(m.files) != 1 || m.files[0].Name != "b.txt" {
		t.Errorf("files = %v, want b.txt left", m.files)
	}
	if m.restore.cursor != 1 {
		t.Errorf("cursor = %d, want it on the failure", m.restore.cursor)
	}
	// done rows do not change
	m = press(t, m, "up", "s")
	if m.restore.items[0].kind == restoreSkip {
		t.Error("s skipped a file restored")
	}
	// try again, now that it works
	delete(tr.fail, "b.txt")
	m = press(t, m, "enter")
	if !quitting(m) {
		t.Fatal("the UI did not end once every file was restored")
	}
	if len(m.report) != 2 || !m.report[0].Restored() || !m.report[1].Restored() {
		t.Errorf("report = %+v", m.report)
	}
}

// Skipping the files that failed and pressing enter ends the UI, telling
// the files restored and those skipped
func TestRestore_FailsThenSkip(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	tr.fail["b.txt"] = errors.New("permission denied")
	m := restoreModel(t, tr, dir, "a.txt", "b.txt")
	m = press(t, m, "space", "space", "enter", "s", "enter")
	if !quitting(m) {
		t.Fatal("the UI did not end")
	}
	var skipped bool
	for _, r := range m.report {
		if r.File.Name == "b.txt" {
			skipped = r.Skipped
		}
	}
	if !skipped {
		t.Errorf("report = %+v, want b.txt skipped", m.report)
	}
}

// Something that came to the place since it was looked at turns the row
// to a new name
func TestRestore_TakenSinceLooked(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	tr.during = func(name string) { writeFile(t, filepath.Join(dir, "a.txt"), "came") }
	m := restoreModel(t, tr, dir, "a.txt")
	m = press(t, m, "enter")
	if quitting(m) {
		t.Fatal("the UI ended though the file was not restored")
	}
	it := m.restore.items[0]
	if !errors.Is(it.result.Err, trash.ErrFileExists) || it.kind != restoreRename || it.conflict != conflictThere {
		t.Fatalf("item = %+v", it)
	}
	tr.during = nil
	m = press(t, m, "enter")
	if !quitting(m) || readFile(t, filepath.Join(dir, "a_1.txt")) != "from trash" {
		t.Fatal("trying again did not restore under the new name")
	}
}

// An error after the move is a warning: the file is back
func TestRestore_WarningAfterMove(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	tr.fail["a.txt"] = fmt.Errorf("%w: cannot remove", gomifs.ErrSourceRemains)
	tr.fail["b.txt"] = fmt.Errorf("%w: history", trash.ErrAfterMove)
	m := restoreModel(t, tr, dir, "a.txt", "b.txt")
	m = press(t, m, "space", "space", "enter")
	if !quitting(m) {
		t.Fatal("a warning kept the UI open")
	}
	for _, r := range m.report {
		if !r.Restored() || r.Warning == nil {
			t.Errorf("%s: %+v, want restored with a warning", r.File.Name, r)
		}
	}
}

// ctrl+c while restoring waits for the file being restored, then ends,
// telling the rest were not restored
func TestRestore_Stop(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "a.txt", "b.txt", "c.txt")
	updated, _ := m.Update(keyMsg("space"))
	m = asModel(t, updated)
	for range 2 {
		updated, _ = m.Update(keyMsg("space"))
		m = asModel(t, updated)
	}
	updated, cmd := m.Update(keyMsg("enter"))
	m = asModel(t, updated)
	if m.restore == nil || m.restore.phase != phaseRunning {
		t.Fatal("enter did not start restoring")
	}
	updated, _ = m.Update(keyMsg("ctrl+c"))
	m = asModel(t, updated)
	m = run(t, m, cmd)
	if !quitting(m) {
		t.Fatal("ctrl+c did not end the UI")
	}
	if len(tr.restored) != 1 {
		t.Errorf("restored %d files, want only the one being restored", len(tr.restored))
	}
	stopped := 0
	for _, r := range m.report {
		if errors.Is(r.Err, ErrRestoreStopped) {
			stopped++
		}
	}
	if stopped != 2 {
		t.Errorf("report = %+v, want 2 stopped", m.report)
	}
}

// A symlink whose target is gone is in the way too
func TestRestore_DanglingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	m := restoreModel(t, newRestoreTrash(), dir, "a.txt")
	m = press(t, m, "enter")
	if !m.paneShown() || m.restore.items[0].conflict != conflictThere {
		t.Fatal("a dangling symlink was not in the way")
	}
}

// esc closes the pane and keeps the selection; the decisions are dropped
func TestRestore_PaneEsc(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "keep")
	m := restoreModel(t, newRestoreTrash(), dir, "a.txt", "b.txt")
	m = press(t, m, "space", "space", "enter", "esc")
	if m.restore != nil || quitting(m) {
		t.Fatal("esc did not close the pane")
	}
	if len(m.selection.items) != 2 {
		t.Errorf("selection = %d files", len(m.selection.items))
	}
	if slices.ContainsFunc(m.report, func(RestoreResult) bool { return true }) {
		t.Errorf("report = %+v after esc", m.report)
	}
}

// With a file in the place of two files of the same path, only the newest
// may replace it: the older would replace the file just restored
func TestRestore_SameOriginalPathTaken(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "old")
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "a.txt", "a.txt")
	m = press(t, m, "space", "space", "enter")
	if c := m.restore.items[1].conflict; c != conflictRound {
		t.Fatalf("the older is %v, want a conflict with the newer", c)
	}
	m = press(t, m, "up", "o", "down", "o", "enter")
	if len(tr.put) != 1 {
		t.Errorf("put %v in the trash, want only what was there", tr.put)
	}
	if !quitting(m) {
		t.Fatal("the UI did not end")
	}
}

// What was put in the trash to replace is told even when the file then
// fails and goes back under another name
func TestRestore_ReplaceFailsKeepsWhatWasTrashed(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "a.txt")
	writeFile(t, there, "old")
	tr := newRestoreTrash()
	tr.fail["a.txt"] = errors.New("permission denied")
	m := restoreModel(t, tr, dir, "a.txt")
	m = press(t, m, "enter", "o", "enter")
	if quitting(m) {
		t.Fatal("the UI ended though the file was not restored")
	}
	if it := m.restore.items[0]; it.kind != restoreBack {
		t.Errorf("after the replace failed the row is %v, want back", it.kind)
	}
	delete(tr.fail, "a.txt")
	m = press(t, m, "r", "ctrl+u")
	m = press(t, m, strings.Split("b.txt", "")...)
	m = press(t, m, "enter", "enter")
	if !quitting(m) {
		t.Fatal("the UI did not end")
	}
	r := m.report[0]
	if r.Trashed != there || r.Replaced() {
		t.Errorf("report = %+v, want %s trashed and the file elsewhere", r, there)
	}
}

// A file that failed under its new name may not replace the file of the
// same path the restore put back
func TestRestore_NoReplaceOverRestored(t *testing.T) {
	dir := t.TempDir()
	tr := newRestoreTrash()
	tr.during = func(name string) {
		if _, err := os.Lstat(filepath.Join(dir, "a.txt")); err == nil {
			writeFile(t, filepath.Join(dir, "a_1.txt"), "came")
		}
	}
	m := restoreModel(t, tr, dir, "a.txt", "a.txt")
	m = press(t, m, "space", "space", "enter", "enter")
	tr.during = nil
	if quitting(m) {
		t.Fatal("the UI ended though the older was not restored")
	}
	m = press(t, m, "o")
	if m.restore.items[1].kind == restoreReplace {
		t.Fatal("o would replace the file the restore put back")
	}
	if got := readFile(t, filepath.Join(dir, "a.txt")); got != "from trash" {
		t.Errorf("a.txt = %q", got)
	}
}

// Replacing a directory may not take a file the restore put back in it
func TestRestore_NoReplaceOverRestoredInside(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "d", "old.txt"), "there")
	tr := newRestoreTrash()
	m := restoreModel(t, tr, dir, "d/a.txt", "d")
	m.files[1].IsDir = true
	m.list.setFiles(m.files, now())
	m = press(t, m, "space", "space", "enter")
	if !m.paneShown() {
		t.Fatal("the directory in the way did not open the pane")
	}
	m = press(t, m, "down", "o")
	if m.restore.items[1].kind == restoreReplace {
		t.Error("o would put the directory, and the file restored in it, in the trash")
	}
}
