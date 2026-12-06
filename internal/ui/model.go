package ui

import (
	"image"
	"log/slog"
	"os"
	"slices"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	"github.com/babarot/gomi/internal/config"
	"github.com/babarot/gomi/internal/trash"
	"github.com/babarot/gomi/internal/ui/keys"
	"github.com/babarot/gomi/internal/ui/styles"
)

// Model represents the main UI model following the Bubble Tea pattern
type Model struct {
	// Trash handles trash operations (put, list, restore, remove)
	trash trash.Trash

	// State management
	state *ViewState

	// Key mappings
	keyMap *keys.KeyMap

	// Current detail view file if any
	detailFile File

	// previews and sizes keep what was read in the background, by trash
	// path; a size that could not be computed is -1
	previews map[string]previewResult
	sizes    map[string]int64
	// reading has the reads started and not yet returned
	reading map[string]bool
	// origins is what restoring each file would meet, by trash path, once
	// its place is looked at
	origins map[string]origin
	// helpOpen is set while ? shows the keys over the view
	helpOpen bool
	// statusSeq counts the statuses, so that only the last one is cleared
	statusSeq int

	// sortMenu is set while the picker's sort menu is open, on sortSel
	sortMenu bool
	sortSel  int

	// kittyGraphics is set once the terminal is known to draw images with
	// the kitty graphics protocol, and cell is how many pixels a cell is
	// once the terminal tells
	kittyGraphics bool
	cell          image.Point

	// previewSeq counts the cursor's moves, so that only the preview of the
	// file it rests on is read
	previewSeq int

	// sizeQueue is the directories of the list waiting to be sized, and
	// sizing how many of the list's are being sized
	sizeQueue []File
	sizing    int

	// File data
	files []File

	// restore is the restore enter started, while it asks or runs; report
	// is what restoring each file did, for Render to return
	restore *restoreRound
	report  []RestoreResult
	// restoreConfirm asks before restoring files no other file or name is
	// in the way of, as restore.confirm says
	restoreConfirm bool

	// Selection tracking
	selection *SelectionManager

	// UI components and config
	config   config.UI
	palette  styles.Palette
	help     help.Model
	list     *fileList
	viewport viewport.Model
	isDark   bool

	// width and height are the columns and rows the UI takes
	width, height int
	// termHeight is the terminal's rows, and cursorY the row the prompt
	// left the cursor on, or -1 until the terminal tells it
	termHeight, cursorY int
	// settled is set once the height no longer waits for cursorY; nothing
	// is drawn before, so that the terminal reports the cursor where the
	// prompt left it
	settled bool
	// paneW and paneH are the width and height the preview right of the
	// list and under it were dragged to, or 0 for the size they start at;
	// layoutStore keeps them for the next launch
	paneW, paneH int
	layoutStore  Layout
	// drag is the edge of the preview being dragged, and edgeClick when an
	// edge was last clicked, to tell a second click
	drag      drag
	edgeClick time.Time

	// home is the home directory, written as ~ in paths
	home string
	// status tells what was just done, such as deleting files
	status string
	// statusErr tells what could not be done; it stays until a key is
	// pressed
	statusErr string

	// Error state if any
	err error

	// batches are the trashes the load has listed, for the list to show
	// before the load returns; readingRest is set while the list is shown
	// and the rest is read. gone are the files restored or deleted since
	// the UI started, by trash path, which a list read before still has.
	// scopeFixed is set once the scope no longer follows what is read: a
	// key was pressed, or every trash is read.
	batches     *batchQueue
	readingRest bool
	gone        map[string]bool
	scopeFixed  bool

	// load reads the files when the UI starts, counting into progress, and
	// loadStart is when it started; loadErr is the error it returned. A
	// model made with the files has no load.
	load      Loader
	progress  *trash.Progress
	loadStart time.Time
	loadErr   error
	// bgKnown is set once the terminal has told its background
	bgKnown bool
}

// NewModel creates a new UI model instance
func NewModel(t trash.Trash, files []*trash.File, opts RenderOptions) Model {
	uiCfg, startSort := readViews(opts.Config)

	// Convert trash files to UI files
	var fileList []File
	for _, file := range files {
		fileList = append(fileList, newFile(file, uiCfg))
	}

	// Initialize key map
	keyMap := keys.NewKeyMap(keys.KeyMapConfig{
		DeleteEnabled: opts.DeleteEnabled,
	})

	home, _ := os.UserHomeDir()
	list := newFileList()
	list.view = startView(uiCfg)
	list.sort = startSort
	list.startScope = uiCfg.Scope
	if wd, err := getwd(); err == nil {
		list.cwd = wd
	}
	if list.view == viewPicker {
		// the picker starts with the focus in the filter
		list.filtering = true
		list.filter.Prompt = pickerPrompt
		list.filter.Focus()
	}
	m := Model{
		trash:     t,
		state:     NewViewState(),
		keyMap:    keyMap,
		selection: &SelectionManager{items: []File{}},
		files:     fileList,
		config:    uiCfg,
		palette:   styles.NewPalette(uiCfg),
		list:      &list,
		viewport:  viewport.Model{},
		previews:  map[string]previewResult{},
		sizes:     map[string]int64{},
		reading:   map[string]bool{},
		origins:   map[string]origin{},
		help:      help.New(),
		width:     defaultWidth,
		height:    defaultHeight,
		cursorY:   -1,
		home:      home,

		restoreConfirm: opts.RestoreConfirm,
	}
	m.settled = !m.waitsForCursor()
	if opts.Layout != nil {
		m.layoutStore = opts.Layout
		m.paneW, m.paneH = opts.Layout.PaneWidth(), opts.Layout.PaneHeight()
	}
	m.list.sizeOf = m.knownSize
	sizes := m.sizes
	m.list.sizeCount = func() int { return len(sizes) }
	m.list.home = home
	// Until the terminal reports its background, assume a dark one
	m.setBackground(true)
	return m
}

// setBackground styles the model for a dark or light terminal background
func (m *Model) setBackground(isDark bool) {
	m.isDark = isDark
	m.help.Styles = helpStyles(m.palette, isDark)

	prompt := lipgloss.NewStyle().Foreground(m.palette.FilterPrompt.Of(isDark)).Bold(true)
	st := textinput.DefaultStyles(isDark)
	st.Focused.Prompt, st.Blurred.Prompt = prompt, prompt
	m.list.filter.SetStyles(st)
}

// uiHeight is how many rows the UI takes in a terminal of termHeight
// rows, as ui.height says: "auto" for the rows from cursorY, the row the
// prompt left the cursor on, to the bottom, but at least half the
// terminal; a number of rows; or a share of the terminal. A cursorY below
// zero is not known yet, and "auto" takes half the terminal. The UI is
// never taller than the terminal.
func uiHeight(spec string, termHeight, cursorY int) int {
	if spec == "" {
		spec = config.DefaultHeight
	}
	var n int
	switch rows, percent, ok := config.ParseHeight(spec); {
	case spec == config.HeightAuto:
		n = termHeight / 2
		if cursorY >= 0 {
			n = max(n, termHeight-cursorY)
		}
	case !ok:
		n = termHeight
	case percent:
		n = termHeight * rows / 100
	default:
		n = rows
	}
	// the header, a row and the three lines at the bottom
	return min(max(n, minHeight), termHeight)
}

// waitsForCursor reports whether the UI waits for the terminal to tell
// where the prompt left the cursor before drawing. It always does: an
// "auto" height reaches from there down, and the mouse finds the rows from
// where the UI starts (frameTop). Asked after the first frame, the answer
// would be where the frame left the cursor instead.
func (m Model) waitsForCursor() bool {
	return true
}

// defaultViews are the views v goes through when ui.views is not set
var defaultViews = []string{viewGroup, viewBatches, viewPicker}

// readViews reads ui.view and ui.views written with the names of the
// views before group: recent is group, and places is group by where files
// came from, which sort says. Two names that read as one view are kept
// once. Old names are logged, not refused: a config file written by an
// older gomi has them, and gomi has to start.
func readViews(cfg config.UI) (config.UI, int) {
	sort := 0
	read := func(v string) string {
		switch v {
		case "recent":
			return viewGroup
		case "places":
			return viewGroup
		}
		return v
	}
	old := slices.ContainsFunc(append([]string{cfg.View}, cfg.Views...), func(v string) bool { return v == "recent" || v == "places" })
	if cfg.View == "places" {
		sort = sortByFrom
	}
	cfg.View = read(cfg.View)
	var views []string
	for _, v := range cfg.Views {
		if v = read(v); !slices.Contains(views, v) {
			views = append(views, v)
		}
	}
	cfg.Views = views
	if old {
		slog.Info("ui.view and ui.views name recent and places, the views before group; they are read as group")
	}
	return cfg, sort
}

// startView is the view the list starts in: ui.view when ui.views has it,
// else the first of ui.views
func startView(cfg config.UI) string {
	views := cfg.Views
	if len(views) == 0 {
		views = defaultViews
	}
	if slices.Contains(views, cfg.View) {
		return cfg.View
	}
	return views[0]
}

// getwd is where gomi was started; tests replace it
var getwd = os.Getwd
