package ui

import (
	"image"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/gabriel-vasile/mimetype"

	"github.com/babarot/gomi/internal/ui/styles"
	"github.com/babarot/gomi/internal/utils/fs"
)

// previewResult is a file's preview, read in the background
type previewResult struct {
	content string
	// available is false when the file cannot be previewed; mimeType then
	// says what it is
	available bool
	mimeType  string
	// graphics is the sequence that sends the image of the preview to the
	// terminal, and imageID the image; content then holds its placeholders
	graphics string
	imageID  int
	// kitty is whether the preview was read to draw images with the kitty
	// graphics protocol
	kitty bool
	// size is the pane an image was drawn for, as columns by rows
	size image.Point
	// colorscheme is the chroma style a text is highlighted with; empty
	// when nothing is
	colorscheme string
}

// previewLoadedMsg carries the preview of the file at path
type previewLoadedMsg struct {
	path string
	previewResult
}

// sizeLoadedMsg carries the total size of the contents at path
type sizeLoadedMsg struct {
	path string
	size int64
	err  error
	// queued is set when the list's queue sized it, so the next one starts
	queued bool
}

// loadSlots bounds how many previews and sizes are read at once, since
// each may walk a large directory or run a command
var loadSlots = make(chan struct{}, 4)

// slot waits for a free slot and returns its release
func slot() func() {
	loadSlots <- struct{}{}
	return func() { <-loadSlots }
}

// loadPreviewCmd reads the preview of f, which may run a command, decode
// an image or highlight a whole file; with kitty, an image is drawn with
// the kitty graphics protocol on cells of cell pixels
func loadPreviewCmd(f File, w, h int, kitty bool, cell image.Point) tea.Cmd {
	return func() tea.Msg {
		defer slot()()
		if kitty {
			if r, ok := kittyPreview(f.TrashPath, w, h, cell); ok {
				r.kitty = true
				r.size = image.Pt(w, h)
				return previewLoadedMsg{path: f.TrashPath, previewResult: r}
			}
		}
		content, err := f.Browse(w, h)
		r := previewResult{content: content, available: err == nil, kitty: kitty}
		mtype, _ := mimetype.DetectFile(f.TrashPath)
		if err != nil {
			slog.Warn("file.Browse returned error", "content", err)
			if mtype != nil {
				r.mimeType = mtype.String()
			}
		}
		if mtype != nil && isImageFile(mtype.String()) {
			// half blocks are drawn for the pane as well, and may not be
			// drawn in one too small for the image
			r.size = image.Pt(w, h)
		}
		if err == nil && f.syntaxHighlight && mtype != nil && isTextFile(mtype) {
			r.colorscheme = f.colorscheme
		}
		return previewLoadedMsg{path: f.TrashPath, previewResult: r}
	}
}

// loadSizeCmd walks f for the total size of its contents
func loadSizeCmd(f File) tea.Cmd {
	return func() tea.Msg {
		defer slot()()
		size, err := fs.DirSize(f.TrashPath)
		return sizeLoadedMsg{path: f.TrashPath, size: size, err: err}
	}
}

// loadDetail returns the commands that read what the detail view of f
// shows and has been neither read nor started; moving back and forth
// between files does not start the same read twice. An image drawn for a
// pane of another size is read again.
func (m Model) loadDetail(f File) []tea.Cmd {
	var cmds []tea.Cmd
	path := f.TrashPath
	if _, ok := m.previews[path]; (!ok || m.staleImage(path)) && !m.reading[previewKey(path)] {
		m.reading[previewKey(path)] = true
		f.colorscheme = m.colorscheme()
		// the viewport is sized for the pane f is shown in
		cmds = append(cmds, loadPreviewCmd(f, m.viewport.Width(), m.viewport.Height(), m.kittyGraphics, m.cell))
	}
	if _, ok := m.sizes[path]; !ok && !f.SizeKnown && !m.reading[sizeKey(path)] {
		m.reading[sizeKey(path)] = true
		cmds = append(cmds, loadSizeCmd(f))
	}
	return cmds
}

// colorscheme is the chroma style previews are highlighted with
func (m Model) colorscheme() string {
	return styles.PreviewColorscheme(m.config, m.isDark)
}

// staleColors tells whether r is a text highlighted for another
// background than the terminal has
func (m Model) staleColors(r previewResult) bool {
	return r.colorscheme != "" && r.colorscheme != m.colorscheme()
}

// staleImage tells whether the preview of path is an image drawn for a
// pane of another size than the viewport
func (m Model) staleImage(path string) bool {
	r, ok := m.previews[path]
	return ok && r.size != (image.Point{}) && r.size != image.Pt(m.viewport.Width(), m.viewport.Height())
}

// reloadStaleImage has the image of the preview read again once the pane
// rests at a size it was not drawn for, so that resizing the terminal
// does not read it at every size it passes
func (m Model) reloadStaleImage(cmd tea.Cmd) (Model, tea.Cmd) {
	if m.detailFile.File == nil || !m.staleImage(m.detailFile.TrashPath) {
		return m, cmd
	}
	m.previewSeq++
	seq := m.previewSeq
	due := tea.Tick(previewDelay, func(time.Time) tea.Msg { return previewDueMsg{seq: seq} })
	return m, tea.Batch(cmd, due)
}

// previewKey and sizeKey name the reads in Model.reading
func previewKey(path string) string { return "preview:" + path }
func sizeKey(path string) string    { return "size:" + path }

// listSizers is how many directories of the list are sized at once. They
// are sized apart from loadSlots, so that the detail view does not wait
// behind them.
const listSizers = 2

// queueSizes queues the directories among files whose size is not known,
// in the order the list shows them, and starts sizing as many as there is
// room for; the list is queued again after files are deleted, while some
// are still being sized
func (m *Model) queueSizes(files []File) []tea.Cmd {
	m.sizeQueue = nil
	for _, f := range files {
		if !f.SizeKnown {
			m.sizeQueue = append(m.sizeQueue, f)
		}
	}
	return m.nextSizes()
}

// nextSizes starts sizing directories of the queue until listSizers are
// being sized, skipping those sized or being sized already
func (m *Model) nextSizes() []tea.Cmd {
	var cmds []tea.Cmd
	for m.sizing < listSizers && len(m.sizeQueue) > 0 {
		f := m.sizeQueue[0]
		m.sizeQueue = m.sizeQueue[1:]
		if _, ok := m.sizes[f.TrashPath]; ok || m.reading[sizeKey(f.TrashPath)] {
			continue
		}
		m.reading[sizeKey(f.TrashPath)] = true
		m.sizing++
		cmds = append(cmds, func() tea.Msg {
			size, err := fs.DirSize(f.TrashPath)
			return sizeLoadedMsg{path: f.TrashPath, size: size, err: err, queued: true}
		})
	}
	return cmds
}

// sizeText is the size of f as the detail view shows it
func (m Model) sizeText(f File) string {
	size, ok := m.sizes[f.TrashPath]
	switch {
	case f.SizeKnown:
		return compactBytes(f.Size)
	case !ok:
		return ellipsis
	case size < 0:
		return "(cannot be calculated)"
	}
	return compactBytes(size)
}
