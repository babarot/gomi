package ui

import (
	"errors"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dustin/go-humanize"

	"github.com/babarot/gomi/internal/config"
	"github.com/babarot/gomi/internal/trash"
)

// ListDensityType represents the density of the list view
type ListDensityType uint8

const (
	// Compact shows items without descriptions
	Compact ListDensityType = iota
	// Spacious shows items with descriptions
	Spacious
)

// Density configuration values
const (
	CompactDensityVal  = "compact"
	SpaciousDensityVal = "spacious"
)

// UI constants
const (
	bullet   = "•"
	ellipsis = "…"

	defaultWidth  = 66 // 56
	defaultHeight = 30 // 26

	// minHeight is the fewest rows the UI takes: the header, a row of the
	// list and the three lines under it
	minHeight = 5
)

const (
	PaginatorDots   = "dots"
	PaginatorArabic = "arabic"
)

// Common errors
var (
	ErrCannotPreview = errors.New("cannot preview")
)

// now returns the current time; tests replace it to render fixed relative times
var now = time.Now

// relativeTime formats t like humanize.Time, relative to now
func relativeTime(t time.Time) string {
	return humanize.RelTime(t, now(), "ago", "from now")
}

// RenderOptions holds the configuration needed by the UI layer.
// This avoids passing the full config.Config to the UI package.
type RenderOptions struct {
	Config        config.UI
	DeleteEnabled bool
	// Layout keeps the sizes the preview was dragged to; nil keeps none
	Layout Layout
	// RestoreConfirm asks before restoring files nothing is in the way of
	RestoreConfirm bool
}

// Init implements tea.Model
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		// styles depend on whether the background is dark
		tea.RequestBackgroundColor,
	}
	// images drawn with half blocks ask the terminal nothing
	switch {
	case m.config.Preview.Image == imageHalfBlocks:
	case m.config.Preview.Image == imageKitty:
		cmds = append(cmds, tea.Raw(requestCellSize))
	case noPlaceholders():
	default:
		// the cell size is asked first, so that it is known by the time
		// the terminal answers the query
		cmds = append(cmds, tea.Raw(requestCellSize+kittyQuery))
	}
	if m.load != nil {
		cmds = append(cmds, m.loadCmd(), loadTick())
	} else {
		cmds = append(cmds, loadFileListCmd(m.files))
	}
	if m.waitsForCursor() {
		// the height reaches from the prompt down; a terminal that does not
		// tell where the cursor is gets half its rows after a while
		cmds = append(cmds, tea.RequestCursorPosition, tea.Tick(cursorWait, func(time.Time) tea.Msg {
			return cursorWaitedMsg{}
		}))
	}
	return tea.Batch(cmds...)
}

// cursorWait is how long the UI waits for the terminal to tell where the
// cursor is before drawing without it
var cursorWait = 250 * time.Millisecond

// cursorWaitedMsg says the wait for the cursor position is over
type cursorWaitedMsg struct{}

// Render shows the files in the trash, restores those chosen, and returns
// what restoring each did, for the caller to tell once the UI is gone. The
// UI starts at once and reads the files with load, showing that it reads
// them until they are all read. The error load returns ends the UI with
// nothing drawn, and is returned as it is.
func Render(t trash.Trash, load Loader, opts RenderOptions) ([]RestoreResult, error) {
	// Create and initialize the model
	m := NewModel(t, nil, opts)
	m.load = load
	// the files of each trash are shown as soon as it is read
	m.batches = &batchQueue{}
	m.progress = trash.NewProgress(m.batches.push)
	m.loadStart = now()
	m.state.SetView(Loading)
	m.kittyGraphics = m.config.Preview.Image == imageKitty

	// Initialize UI program
	p := tea.NewProgram(m)

	// Run the UI
	result, err := p.Run()
	if final, ok := result.(Model); ok {
		var ids []int
		for _, r := range final.previews {
			if r.imageID != 0 {
				ids = append(ids, r.imageID)
			}
		}
		// the images are kept in the terminal until they are freed
		fmt.Fprint(os.Stdout, deleteImages(ids))
	}
	if err != nil {
		return nil, fmt.Errorf("failed to show file selection UI: %w", err)
	}

	// Process results
	finalModel, ok := result.(Model)
	if !ok {
		return nil, fmt.Errorf("unexpected model type: %T", result)
	}
	if finalModel.loadErr != nil {
		return nil, finalModel.loadErr
	}
	if len(finalModel.report) == 0 {
		if msg := opts.Config.ExitMessage; msg != "" {
			fmt.Println(msg)
		}
	}
	return finalModel.report, nil
}
