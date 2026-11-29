package ui

// ViewType represents the current view state
type ViewType uint8

const (
	ListView ViewType = iota
	DetailView
	Quitting
	// Loading is while the files are read, before the list is shown
	Loading
)

func (v ViewType) String() string {
	switch v {
	case ListView:
		return "list view"
	case DetailView:
		return "detail view"
	case Quitting:
		return "quit"
	case Loading:
		return "loading"
	}
	return "unknown"
}

type ViewState struct {
	current      ViewType
	confirmation confirmation
}

// confirmation is the delete confirmation: while it is open, the status
// line asks about files and the rest of the view is dimmed
type confirmation struct {
	open  bool
	files []File
}

// NewViewState creates a new ViewState with default values
func NewViewState() *ViewState {
	return &ViewState{current: ListView}
}

// SetView changes the current view
func (v *ViewState) SetView(newView ViewType) {
	v.current = newView
}

// OpenConfirm opens the confirmation for deleting files
func (v *ViewState) OpenConfirm(files []File) {
	v.confirmation = confirmation{open: true, files: files}
}

// CloseConfirm closes the confirmation
func (v *ViewState) CloseConfirm() {
	v.confirmation.open = false
}

// Confirming reports whether the confirmation is open
func (v *ViewState) Confirming() bool {
	return v.confirmation.open
}
