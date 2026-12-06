package ui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gomi/internal/trash"
)

// newReadingModel is a model whose files come in batches, as Render makes
// it
func newReadingModel(t *testing.T) Model {
	t.Helper()
	m := newLoadingModel(nil, time.Now().Add(-loadingDelay))
	m.batches = &batchQueue{}
	m.progress = trash.NewProgress(m.batches.push)
	return m
}

// deleted is a trashed file deleted from dir, ago before now
func deleted(dir, name string, ago time.Duration) *trash.File {
	return &trash.File{
		Name:         name,
		OriginalPath: filepath.Join(dir, name),
		TrashPath:    "/trash/" + name,
		DeletedAt:    time.Now().Add(-ago),
	}
}

// tick takes the batches pushed, as the loading tick does
func tick(t *testing.T, m Model) Model {
	t.Helper()
	updated, _ := m.Update(loadTickMsg{})
	return asModel(t, updated)
}

func names(files []File) string {
	var s []string
	for _, f := range files {
		s = append(s, f.Name)
	}
	return strings.Join(s, " ")
}

// The first trash read shows the list; the rest comes after, and the count
// line tells that it is still read
func TestReading_FirstBatchShowsTheList(t *testing.T) {
	m := newReadingModel(t)
	m = tick(t, m)
	if m.state.current != Loading {
		t.Fatal("the list was shown before any trash was read")
	}
	m.progress.Batch([]*trash.File{deleted("/home", "a.txt", time.Hour)})
	m = tick(t, m)
	if m.state.current != ListView || !m.readingRest {
		t.Fatalf("state %v, reading %v; want the list while the rest is read", m.state.current, m.readingRest)
	}
	if got := ansi.Strip(m.countLine(m.list.rows(now()), 10)); !strings.Contains(got, "reading the trash") {
		t.Errorf("count line = %q", got)
	}
	m.progress.Batch([]*trash.File{deleted("/mnt", "b.txt", 2*time.Hour)})
	m = tick(t, m)
	if names(m.files) != "a.txt b.txt" {
		t.Errorf("files = %s", names(m.files))
	}

	all := []File{newFile(deleted("/home", "a.txt", time.Hour), m.config), newFile(deleted("/mnt", "b.txt", 2*time.Hour), m.config)}
	updated, _ := m.Update(FileListLoadedMsg{files: all})
	m = asModel(t, updated)
	if m.readingRest || names(m.files) != "a.txt b.txt" {
		t.Errorf("reading %v, files %s after every trash is read", m.readingRest, names(m.files))
	}
	if _, cmd := m.Update(loadTickMsg{}); cmd != nil {
		t.Error("the tick goes on after every trash is read")
	}
}

// A file read late does not move the cursor off the file it is on
func TestReading_CursorStays(t *testing.T) {
	m := newReadingModel(t)
	m.progress.Batch([]*trash.File{deleted("/home", "a.txt", time.Hour), deleted("/home", "b.txt", 2*time.Hour)})
	m = tick(t, m)
	m.list.move(1, now())
	m.progress.Batch([]*trash.File{deleted("/mnt", "newer.txt", time.Minute)})
	m = tick(t, m)
	if f, _ := m.list.current(now()); f.Name != "b.txt" {
		t.Errorf("cursor on %q, want b.txt", f.Name)
	}
}

// A file restored or deleted while the trash is read does not come back
// with a list read before
func TestReading_GoneStaysGone(t *testing.T) {
	m := newReadingModel(t)
	a, b := deleted("/home", "a.txt", time.Hour), deleted("/home", "b.txt", 2*time.Hour)
	m.progress.Batch([]*trash.File{a, b})
	m = tick(t, m)

	m.markGone(a.TrashPath) // restored
	updated, _ := m.Update(deleteFinishedMsg{deleted: []File{newFile(b, m.config)}, tried: 1})
	m = asModel(t, updated)
	if len(m.files) != 0 {
		t.Fatalf("files = %s after the delete", names(m.files))
	}

	m.progress.Batch([]*trash.File{a, b})
	m = tick(t, m)
	updated, _ = m.Update(FileListLoadedMsg{files: []File{newFile(a, m.config), newFile(b, m.config)}})
	m = asModel(t, updated)
	if len(m.files) != 0 {
		t.Errorf("files = %s came back", names(m.files))
	}
}

// A delete leaves the files read while it ran in the list
func TestReading_DeleteKeepsWhatCameMeanwhile(t *testing.T) {
	m := newReadingModel(t)
	a := deleted("/home", "a.txt", time.Hour)
	m.progress.Batch([]*trash.File{a})
	m = tick(t, m)
	m.progress.Batch([]*trash.File{deleted("/mnt", "b.txt", 2*time.Hour)})
	m = tick(t, m)
	updated, _ := m.Update(deleteFinishedMsg{deleted: []File{newFile(a, m.config)}, tried: 1})
	m = asModel(t, updated)
	if names(m.files) != "b.txt" {
		t.Errorf("files = %s, want b.txt", names(m.files))
	}
}

// ui.scope auto follows the trashes read late until a key is pressed
func TestReading_ScopeFollowsUntilAKey(t *testing.T) {
	for _, pressed := range []bool{false, true} {
		m := newReadingModel(t)
		// written with the separator of the OS, as where gomi started is
		work := filepath.Join(string(filepath.Separator)+"mnt", "work")
		m.list.cwd = work
		m.list.startScope = "auto"
		m.progress.Batch([]*trash.File{deleted("/home", "a.txt", time.Hour)})
		m = tick(t, m)
		if pressed {
			m = press(t, m, "down")
		}
		m.progress.Batch([]*trash.File{deleted(work, "b.txt", 2*time.Hour)})
		m = tick(t, m)
		if m.list.scoped == pressed {
			t.Errorf("key pressed %v: scoped %v", pressed, m.list.scoped)
		}
	}
}

// A load that fails after the list is shown keeps the list
func TestReading_FailedKeepsTheList(t *testing.T) {
	m := newReadingModel(t)
	m.progress.Batch([]*trash.File{deleted("/home", "a.txt", time.Hour)})
	m = tick(t, m)
	updated, _ := m.Update(loadFailedMsg{err: errors.New("share gone")})
	m = asModel(t, updated)
	if m.state.current != ListView || len(m.files) != 1 || !strings.Contains(m.statusErr, "share gone") {
		t.Errorf("state %v, files %d, error %q", m.state.current, len(m.files), m.statusErr)
	}
}

// What is read before the loading would be drawn is shown together
func TestReading_WaitsForTheLoadingDelay(t *testing.T) {
	m := newReadingModel(t)
	m.loadStart = time.Now()
	m.progress.Batch([]*trash.File{deleted("/home", "a.txt", time.Hour)})
	if m = tick(t, m); m.state.current != Loading {
		t.Fatal("the list was shown before the loading delay")
	}
	m.loadStart = time.Now().Add(-loadingDelay)
	if m = tick(t, m); m.state.current != ListView {
		t.Fatal("the list was not shown after the loading delay")
	}
}
