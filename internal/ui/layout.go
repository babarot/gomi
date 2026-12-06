package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// side is where the list shows the preview of the file on the cursor
type side int

const (
	sideNone side = iota
	sideRight
	sideBelow
)

const (
	// autoRightWidth is the narrowest terminal "auto" shows the preview
	// right of the list in
	autoRightWidth = 100
	// the preview right of the list takes 42% of the width, within these
	minRightPane = 40
	maxRightPane = 64
	// minListWidth is the narrowest the list gets beside the preview
	minListWidth = 40
	// minListRows is the fewest rows the list keeps over the preview
	minListRows = 3
	// minDraggedPane is the narrowest the preview right of the list is
	// dragged to
	minDraggedPane = 24
)

// layout is how the list view splits its rows and columns
type layout struct {
	side side
	// listW is the list's width, rows how many rows of it are shown
	listW, rows int
	// paneW and paneH are the preview's size, when there is one
	paneW, paneH int
}

// listLayout lays out the list view: the rows of the list, and the
// preview right of them or under them, as ui.preview.position says and as
// the terminal has room for.
func (m Model) listLayout() layout {
	chrome := 1 + 2 + lipgloss.Height(m.helpView()) // header; count and status; help
	if m.paneShown() {
		// the restore pane takes the place of the status and the help
		chrome = 1 + 1 + m.restoreHeight()
	}
	if m.list.filtering || m.list.filter.Value() != "" {
		chrome++
	}
	avail := max(1, m.height-chrome)
	if m.paneShown() {
		// on a short terminal the pane keeps its rows, and the list none
		avail = max(0, m.height-chrome)
	}
	l := layout{listW: m.width, rows: avail}

	switch m.config.Preview.Position {
	case "none":
	case "below":
		l.below(m.width, avail, m.paneH)
	case "right":
		l.rightOf(m.width, avail, m.paneW)
	default: // auto
		if m.width >= autoRightWidth {
			l.rightOf(m.width, avail, m.paneW)
		}
	}
	return l
}

// below puts the preview under the list, half the rows or the height it
// was dragged to, when both keep room. The count line is between them.
func (l *layout) below(width, avail, dragged int) {
	paneH := avail / 2
	if dragged > 0 {
		paneH = max(dragged, paneInfoRows+3)
	}
	if avail-paneH < minListRows {
		paneH = avail - minListRows
	}
	if paneH >= paneInfoRows+3 {
		l.side, l.paneW, l.paneH, l.rows = sideBelow, width, paneH, avail-paneH
	}
}

// rightOf puts the preview right of the list, when the list keeps room. A
// width it was dragged to gives way to the list on a narrower terminal.
func (l *layout) rightOf(width, avail, dragged int) {
	paneW := min(max(width*42/100, minRightPane), maxRightPane)
	if dragged > 0 {
		paneW = min(max(dragged, minDraggedPane), max(minDraggedPane, width-1-minListWidth))
	}
	if width-paneW-1 < minListWidth || avail < paneInfoRows+3 {
		return
	}
	l.side, l.paneW, l.paneH, l.listW = sideRight, paneW, avail, width-paneW-1
}

// previewDelay is how long the cursor rests on a file before its preview
// is read, so that holding a key down does not read every file it passes
var previewDelay = 80 * time.Millisecond

// previewDueMsg says the cursor rested; seq tells which move it was for
type previewDueMsg struct{ seq int }

// followCursor makes the preview beside the list show the file on the
// cursor, and has it read once the cursor rests there
func (m Model) followCursor(cmd tea.Cmd) (Model, tea.Cmd) {
	if m.state.current == DetailView {
		return m.reloadStaleImage(cmd)
	}
	if m.state.current != ListView || m.listLayout().side == sideNone {
		return m, cmd
	}
	if r, ok := m.list.currentRow(now()); ok && r.kind == rowFold {
		// a fold's preview is what is in it, drawn from the list; a file is
		// read again when the cursor comes back to one. A read due for the
		// file the cursor left is dropped.
		m.detailFile = File{}
		m.previewSeq++
		return m, cmd
	}
	f, ok := m.list.current(now())
	// the preview shows no file yet before the first one
	if !ok || (m.detailFile.File != nil && f.TrashPath == m.detailFile.TrashPath) {
		m.resizePreview()
		return m.reloadStaleImage(cmd)
	}
	m.detailFile = f
	m.viewport = m.newViewportModel(f)
	m.resizePreview()
	m.previewSeq++
	seq := m.previewSeq
	due := tea.Tick(previewDelay, func(time.Time) tea.Msg { return previewDueMsg{seq: seq} })
	return m, tea.Batch(cmd, due)
}
