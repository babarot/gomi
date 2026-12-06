package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/babarot/gomi/internal/trash"
	gomifs "github.com/babarot/gomi/internal/utils/fs"
)

// RestoreResult is what restoring a file did, for the CLI to tell once the
// UI is gone
type RestoreResult struct {
	File *trash.File
	// Dst is where the file went back, or was to go back
	Dst string
	// Trashed is what was put in the trash to restore the file over it.
	// It is kept when the file is tried again, renamed or skipped after,
	// since what was put in the trash stays there.
	Trashed string
	// Skipped is set when the file was left in the trash on purpose
	Skipped bool
	// Err is why the file was not restored
	Err error
	// Warning is what went wrong after the file was restored
	Warning error
}

// Restored reports whether the file is back
func (r RestoreResult) Restored() bool { return !r.Skipped && r.Err == nil }

// Replaced reports whether the file is back where what was there went to
// the trash
func (r RestoreResult) Replaced() bool { return r.Trashed != "" && r.Restored() && r.Dst == r.Trashed }

// ErrRestoreStopped is the Err of a file not restored since ctrl+c stopped
// the restore before it
var ErrRestoreStopped = errors.New("stopped before it was restored")

// restoreKind is how a file of a restore goes back
type restoreKind int

const (
	restoreBack restoreKind = iota
	// restoreMkdir makes the directory it was in again
	restoreMkdir
	// restoreRename gives it a new name
	restoreRename
	// restoreReplace puts what is at its place in the trash first
	restoreReplace
	// restoreSkip leaves it in the trash
	restoreSkip
)

// conflict is what keeps a file from going back under its name
type conflict int

const (
	conflictNone conflict = iota
	// conflictThere: something has its name there now
	conflictThere
	// conflictRound: a newer file of the same restore goes back there
	conflictRound
)

// restoreItem is a file of a restore, and how it goes back
type restoreItem struct {
	file     File
	kind     restoreKind
	name     string      // the name it goes back as, for restoreRename
	was      restoreKind // the kind before restoreSkip
	conflict conflict
	result   *RestoreResult
}

// done reports whether the file is back
func (it restoreItem) done() bool { return it.result != nil && it.result.Restored() }

// failed reports whether the file could not be restored the last time
func (it restoreItem) failed() bool { return it.result != nil && !it.result.Restored() }

// restorePhase is what a restore waits for
type restorePhase int

const (
	// phaseConfirm asks yes or no on the status line
	phaseConfirm restorePhase = iota
	// phasePane waits in the restore pane
	phasePane
	// phaseEdit edits the name of the pane's row on the cursor
	phaseEdit
	// phaseRunning restores the files one by one
	phaseRunning
)

// restoreRound is what enter restores, from the moment it is pressed until
// the files are back or the restore is closed
type restoreRound struct {
	items []restoreItem
	phase restorePhase
	// pane is set once the restore pane is shown; it stays while the files
	// it shows are restored
	pane bool
	// cursor is the pane's row on the cursor, top the first row shown
	cursor, top int
	input       textinput.Model
	editErr     string
	// queue are the items left to restore, the first being restored
	queue []int
	// stop is set by ctrl+c while restoring: the UI ends once the file
	// being restored is done
	stop    bool
	started time.Time
}

// restoredMsg carries what restoring the item at index did
type restoredMsg struct {
	index  int
	result RestoreResult
}

// restoreTickMsg draws the spinner again while files are restored
type restoreTickMsg struct{}

const restoreTick = 80 * time.Millisecond

func restoreTickCmd() tea.Cmd {
	return tea.Tick(restoreTick, func(time.Time) tea.Msg { return restoreTickMsg{} })
}

// startRestore starts restoring files, as enter does. Where each goes back
// is looked at again, since what was looked at before may be stale. A file
// whose place is taken, by something there now or by a newer file of
// files, opens the restore pane; else the status line asks, as
// restore.confirm says, or the files are restored at once.
func (m *Model) startRestore(files []File) tea.Cmd {
	files = slices.Clone(files)
	slices.SortStableFunc(files, func(a, b File) int { return b.DeletedAt.Compare(a.DeletedAt) })

	r := &restoreRound{}
	claimed := map[string]bool{}
	for _, f := range files {
		o := checkOrigin(f.OriginalPath)
		m.origins[f.TrashPath] = o
		it := restoreItem{file: f, kind: restoreBack}
		switch {
		case claimed[f.OriginalPath]:
			// only the newest may replace what is there: the others would
			// replace the file the same restore puts back
			it.conflict = conflictRound
		case o == originTaken:
			it.conflict = conflictThere
		case o == originGone:
			it.kind = restoreMkdir
		}
		claimed[f.OriginalPath] = true
		r.items = append(r.items, it)
	}
	conflicts := false
	for i := range r.items {
		if r.items[i].conflict != conflictNone {
			if !conflicts {
				r.cursor = i
			}
			conflicts = true
			r.items[i].kind = restoreRename
			r.items[i].name = r.suggest(i)
		}
	}
	m.restore = r
	switch {
	case conflicts:
		r.phase, r.pane = phasePane, true
		return nil
	case m.restoreConfirm:
		r.phase = phaseConfirm
		return nil
	}
	return m.runRestore()
}

// placeOf is the directory the item's file goes back to
func (it restoreItem) placeOf() string { return filepath.Dir(it.file.OriginalPath) }

// nameAs is the name the item's file goes back as
func (it restoreItem) nameAs() string {
	if it.kind == restoreRename {
		return it.name
	}
	return filepath.Base(it.file.OriginalPath)
}

// dst is where the item's file goes back to
func (it restoreItem) dst() string { return filepath.Join(it.placeOf(), it.nameAs()) }

// taken reports whether name is taken in dir for the item at i: something
// is there now, or another file of the restore goes back as it
func (r *restoreRound) taken(i int, dir, name string) bool {
	if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		return true
	}
	for j, it := range r.items {
		if j == i || it.kind == restoreSkip || it.done() || it.placeOf() != dir {
			continue
		}
		if it.nameAs() == name {
			return true
		}
	}
	return false
}

// canReplace reports whether the item at i may put what is at its
// original path in the trash: not when that is, or holds, or is inside a
// file this restore put back or puts back
func (r *restoreRound) canReplace(i int) bool {
	dst := r.items[i].file.OriginalPath
	for j, o := range r.items {
		if j == i {
			continue
		}
		var other string
		switch {
		case o.done():
			other = o.result.Dst
		case o.kind != restoreSkip:
			other = o.dst()
		default:
			continue
		}
		if overlaps(dst, other) {
			return false
		}
	}
	return true
}

// overlaps reports whether a and b are one path, or one is inside the other
func overlaps(a, b string) bool {
	sep := string(filepath.Separator)
	return a == b || strings.HasPrefix(b, a+sep) || strings.HasPrefix(a, b+sep)
}

// suggest is the first free name for the item at i: its name with _1, _2
// and so on before the extension
func (r *restoreRound) suggest(i int) string {
	it := r.items[i]
	for n := 1; ; n++ {
		if c := candidate(it.file, n); !r.taken(i, it.placeOf(), c) {
			return c
		}
	}
}

// candidate is the n-th name suggested for f: notes.txt is notes_1.txt,
// archive.tar.gz archive.tar_1.gz, a directory src src_1
func candidate(f File, n int) string {
	base := filepath.Base(f.OriginalPath)
	stem, ext := base, ""
	if !f.IsDir {
		ext = filepath.Ext(base)
		stem = strings.TrimSuffix(base, ext)
		if stem == "" {
			// a name such as .bashrc has no extension
			stem, ext = base, ""
		}
	}
	return fmt.Sprintf("%s_%d%s", stem, n, ext)
}

// validate tells what is wrong with name as the new name of the item at
// i, or ""
func (r *restoreRound) validate(i int, name string) string {
	switch {
	case name == "":
		return "the name is empty"
	case strings.ContainsAny(name, "/\x00") || strings.ContainsRune(name, filepath.Separator):
		return "a name cannot have /"
	case name == "." || name == "..":
		return "the name cannot be " + name
	case r.taken(i, r.items[i].placeOf(), name):
		return name + " is taken there"
	}
	return ""
}

// toRun are the items the next run restores: not skipped, and not back
// already
func (r *restoreRound) toRun() []int {
	var out []int
	for i, it := range r.items {
		if it.kind != restoreSkip && !it.done() {
			out = append(out, i)
		}
	}
	return out
}

// countFailed is how many of the items could not be restored the last time
func (r *restoreRound) countFailed() int {
	n := 0
	for _, it := range r.items {
		if it.failed() {
			n++
		}
	}
	return n
}

// anyDone reports whether one of the items is back
func (r *restoreRound) anyDone() bool {
	return slices.ContainsFunc(r.items, restoreItem.done)
}

// record keeps what restoring a file did for the CLI, in place of what was
// kept for it before
func (m *Model) record(res RestoreResult) {
	m.report = slices.DeleteFunc(m.report, func(r RestoreResult) bool {
		if r.File.TrashPath != res.File.TrashPath {
			return false
		}
		if res.Trashed == "" {
			res.Trashed = r.Trashed
		}
		return true
	})
	m.report = append(m.report, res)
}

// runRestore restores the items of the restore that are not skipped, one
// by one, so that it shows how far it has got and ctrl+c can stop it
// between two files
func (m *Model) runRestore() tea.Cmd {
	r := m.restore
	for i := range r.items {
		// what is there may have changed since o was pressed
		if it := &r.items[i]; it.kind == restoreReplace && !it.done() && !r.canReplace(i) {
			it.kind, it.name = restoreRename, r.suggest(i)
		}
	}
	r.queue = r.toRun()
	for _, it := range r.items {
		if it.kind == restoreSkip && !it.done() {
			m.record(RestoreResult{File: it.file.File, Dst: it.dst(), Skipped: true})
		}
	}
	if len(r.queue) == 0 {
		return m.finishRestore()
	}
	r.phase = phaseRunning
	r.stop = false
	r.started = now()
	return tea.Batch(restoreCmd(m.trash, r.queue[0], r.items[r.queue[0]]), restoreTickCmd())
}

// restoreCmd restores the item at index. What is at the place of a file
// replaced goes to the trash first. An error from after the file was moved
// is a warning: the file is back.
func restoreCmd(t trash.Trash, index int, it restoreItem) tea.Cmd {
	return func() tea.Msg {
		res := RestoreResult{File: it.file.File, Dst: it.dst()}
		if it.kind == restoreReplace {
			if err := t.Put(res.Dst); err != nil {
				res.Err = fmt.Errorf("could not put %s in the trash: %w", res.Dst, err)
				return restoredMsg{index: index, result: res}
			}
			res.Trashed = res.Dst
		}
		err := t.Restore(it.file.File, res.Dst)
		switch {
		case err == nil:
		case errors.Is(err, gomifs.ErrSourceRemains), errors.Is(err, trash.ErrAfterMove):
			res.Warning = err
		default:
			res.Err = err
		}
		return restoredMsg{index: index, result: res}
	}
}

// restored takes what restoring an item did, and restores the next one;
// after the last one, the UI ends when every file is back, else the pane
// shows which could not be restored
func (m *Model) restored(msg restoredMsg) tea.Cmd {
	r := m.restore
	if r == nil || msg.index >= len(r.items) {
		return nil
	}
	it := &r.items[msg.index]
	res := msg.result
	it.result = &res
	m.record(res)
	switch {
	case res.Restored():
		m.selection.Remove(it.file)
		m.markGone(it.file.TrashPath)
	case res.Trashed != "":
		// what was there is in the trash, so the place is free now
		it.kind, it.conflict = restoreBack, conflictNone
	case errors.Is(res.Err, trash.ErrFileExists):
		// something came to its place since it was looked at: a file of
		// this restore, which is never replaced, or another
		it.conflict = conflictThere
		if slices.ContainsFunc(r.items, func(o restoreItem) bool { return o.done() && o.result.Dst == res.Dst }) {
			it.conflict = conflictRound
		}
		it.kind = restoreRename
		it.name = r.suggest(msg.index)
	}

	if len(r.queue) > 0 {
		r.queue = r.queue[1:]
	}
	if r.stop {
		for _, i := range r.queue {
			left := r.items[i]
			m.record(RestoreResult{File: left.file.File, Dst: left.dst(), Err: ErrRestoreStopped})
		}
		r.queue = nil
		return m.quitRestore()
	}
	if len(r.queue) > 0 {
		next := r.queue[0]
		return restoreCmd(m.trash, next, r.items[next])
	}
	return m.finishRestore()
}

// finishRestore ends a run: the UI ends when every file is back, else the
// pane shows the files that could not be restored. The list keeps what is
// left in the trash.
func (m *Model) finishRestore() tea.Cmd {
	r := m.restore
	back := map[string]bool{}
	for _, it := range r.items {
		if it.done() {
			back[it.file.TrashPath] = true
		}
	}
	m.files = slices.DeleteFunc(slices.Clone(m.files), func(f File) bool { return back[f.TrashPath] })
	m.list.setFiles(m.files, now())
	if r.countFailed() == 0 {
		return m.quitRestore()
	}
	r.phase, r.pane = phasePane, true
	for i, it := range r.items {
		if it.failed() {
			r.cursor = i
			break
		}
	}
	// what restoring the files left meets may have changed
	for _, f := range m.files {
		delete(m.origins, f.TrashPath)
	}
	return checkOriginsCmd(m.files)
}

// quitRestore ends the UI after a restore
func (m *Model) quitRestore() tea.Cmd {
	m.state.SetView(Quitting)
	return tea.Quit
}

// closeRestore closes the restore and goes back to the list; the files
// stay selected
func (m *Model) closeRestore() {
	m.restore = nil
}

// updateRestore handles keys while a restore is open
func (m Model) updateRestore(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	r := m.restore
	k := m.keyMap.Restore
	if r.phase == phaseRunning {
		if key.Matches(msg, k.Stop) {
			r.stop = true
		}
		return m, nil
	}
	if msg.String() == "ctrl+c" {
		return m, m.quitRestore()
	}

	switch r.phase {
	case phaseConfirm:
		switch {
		case key.Matches(msg, k.Yes):
			return m, m.runRestore()
		case key.Matches(msg, k.No):
			m.closeRestore()
		case key.Matches(msg, m.keyMap.Common.Quit):
			return m, m.quitRestore()
		}
		return m, nil

	case phaseEdit:
		switch {
		case key.Matches(msg, k.OK):
			name := strings.TrimSpace(r.input.Value())
			if r.editErr = r.validate(r.cursor, name); r.editErr != "" {
				return m, nil
			}
			it := &r.items[r.cursor]
			it.kind, it.name, it.result = restoreRename, name, nil
			r.phase = phasePane
			return m, nil
		case key.Matches(msg, k.Cancel):
			r.phase, r.editErr = phasePane, ""
			return m, nil
		}
		var cmd tea.Cmd
		r.input, cmd = r.input.Update(msg)
		r.editErr = ""
		return m, cmd
	}

	// the pane
	it := &r.items[r.cursor]
	switch {
	case key.Matches(msg, k.Up):
		r.cursor = max(0, r.cursor-1)
	case key.Matches(msg, k.Down):
		r.cursor = min(len(r.items)-1, r.cursor+1)
	case key.Matches(msg, k.Rename):
		if it.done() {
			break
		}
		name := it.name
		if it.kind != restoreRename {
			name = r.suggest(r.cursor)
		}
		r.input = textinput.New()
		r.input.Prompt = ""
		r.input.SetValue(name)
		r.input.CursorEnd()
		r.phase, r.editErr = phaseEdit, ""
		return m, r.input.Focus()
	case key.Matches(msg, k.Replace):
		// only what is there now is put in the trash, never a file the
		// restore has just put back
		if it.done() || it.conflict != conflictThere || !r.canReplace(r.cursor) {
			break
		}
		it.kind, it.result = restoreReplace, nil
	case key.Matches(msg, k.Skip):
		if it.done() {
			break
		}
		if it.kind == restoreSkip {
			it.kind = it.was
		} else {
			it.was, it.kind = it.kind, restoreSkip
		}
		it.result = nil
	case key.Matches(msg, k.Restore):
		switch {
		case len(r.toRun()) > 0:
			return m, m.runRestore()
		case r.anyDone():
			// what could not be restored is skipped; what is back is told
			return m, m.runRestore()
		}
		m.closeRestore()
		return m, m.setStatus("nothing to restore")
	case key.Matches(msg, k.Back):
		m.closeRestore()
	case key.Matches(msg, m.keyMap.Common.Quit):
		return m, m.quitRestore()
	}
	return m, nil
}
