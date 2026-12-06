package ui

import (
	"cmp"
	"slices"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/gomi/internal/trash"
)

// batchQueue keeps the files of each trash the Loader has listed, until
// the UI takes them on its next tick. The storages push from their own
// goroutines, and never wait for the UI.
type batchQueue struct {
	mu      sync.Mutex
	batches [][]*trash.File
	closed  bool
}

func (q *batchQueue) push(files []*trash.File) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.batches = append(q.batches, files)
	}
}

// take returns the batches pushed since the last take
func (q *batchQueue) take() [][]*trash.File {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	b := q.batches
	q.batches = nil
	return b
}

// close drops what is left and what comes after: the whole list is in
func (q *batchQueue) close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.batches, q.closed = nil, true
}

// stillReading reports whether files are still read, while the list or
// the loading is shown
func (m Model) stillReading() bool {
	return m.state.current == Loading || m.readingRest
}

// newerFirst orders files newest first, and by trash path when deleted at
// once, so that the list read in parts and read whole is in one order
func newerFirst(a, b File) int {
	if c := b.DeletedAt.Compare(a.DeletedAt); c != 0 {
		return c
	}
	return cmp.Compare(a.TrashPath, b.TrashPath)
}

// shownFiles is files as the UI shows them: what the storages found, and
// not restored or deleted while the trash was read
func (m Model) shownFiles(files []*trash.File) []File {
	out := make([]File, 0, len(files))
	for _, f := range files {
		if f.Missing || m.gone[f.TrashPath] {
			continue
		}
		out = append(out, newFile(f, m.config))
	}
	return out
}

// takeBatches adds the trashes listed since the last tick to the list.
// The first one with files shows the list; the cursor stays on the file it
// is on. Until a key is pressed, the scope is decided again on each, as
// ui.scope says, since the files deleted where gomi started may be in a
// trash read later.
func (m Model) takeBatches() (Model, tea.Cmd) {
	if m.state.current == Loading && now().Sub(m.loadStart) < loadingDelay {
		// the trashes read at once are shown together, so that a small one
		// read first does not flash before the others
		return m, nil
	}
	var added []File
	have := make(map[string]bool, len(m.files))
	for _, f := range m.files {
		have[f.TrashPath] = true
	}
	for _, b := range m.batches.take() {
		for _, f := range m.shownFiles(b) {
			if !have[f.TrashPath] {
				have[f.TrashPath] = true
				added = append(added, f)
			}
		}
	}
	if len(added) == 0 {
		return m, nil
	}
	if m.state.current == Loading {
		m.state.SetView(ListView)
		m.readingRest = true
	}
	return m.addFiles(added)
}

// addFiles puts files read late in the list
func (m Model) addFiles(added []File) (Model, tea.Cmd) {
	files := append(slices.Clone(m.files), added...)
	slices.SortStableFunc(files, newerFirst)
	m.files = files
	if !m.scopeFixed {
		m.list.scopeSet = false
	}
	m.list.setFiles(files, now())
	cmds := m.queueSizes(m.list.files)
	cmds = append(cmds, checkOriginsCmd(m.uncheckedOrigins(added)))
	return m.followCursor(tea.Batch(cmds...))
}

// listRead takes the whole list once every trash is read. It is what was
// read, not what is in the trash now: a file restored or deleted since is
// left out. A file already shown keeps the File it is shown as, so that
// the selection still finds it.
func (m Model) listRead(files []File) []File {
	shown := make(map[string]File, len(m.files))
	for _, f := range m.files {
		shown[f.TrashPath] = f
	}
	list := make([]File, 0, len(files))
	for _, f := range files {
		if f.Missing || m.gone[f.TrashPath] {
			continue
		}
		if s, ok := shown[f.TrashPath]; ok {
			f = s
		}
		list = append(list, f)
	}
	slices.SortStableFunc(list, newerFirst)
	return list
}

// markGone keeps that the file at path is no longer in the trash, so that
// a list read before does not bring it back
func (m *Model) markGone(path string) {
	if m.gone == nil {
		m.gone = map[string]bool{}
	}
	m.gone[path] = true
}

// readingTick is how often the batches are taken while the list is shown
const readingTick = loadingTick

// keepReading takes the batches again after a while, as long as files are
// still read
func keepReading() tea.Cmd {
	return tea.Tick(readingTick, func(time.Time) tea.Msg { return loadTickMsg{} })
}
