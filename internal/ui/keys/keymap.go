package keys

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/viewport"
)

// KeyMapConfig holds configuration for key bindings
type KeyMapConfig struct {
	// DeleteEnabled controls whether delete functionality is available
	DeleteEnabled bool
}

// Common keys shared across views
type Common struct {
	Quit key.Binding
	Help key.Binding
}

// List view specific keys
type List struct {
	Esc       key.Binding
	Select    key.Binding
	Band      key.Binding
	SelectAll key.Binding
	View      key.Binding
	Sort      key.Binding
	Scope     key.Binding
	Open      key.Binding
	Close     key.Binding
	Enter     key.Binding
	Delete    *key.Binding // Optional key based on configuration
}

// Detail view specific keys
type Detail struct {
	Esc          key.Binding
	PreviewUp    key.Binding
	PreviewDown  key.Binding
	HalfPageUp   key.Binding
	HalfPageDown key.Binding
	Next         key.Binding
	Prev         key.Binding
	GotoTop      key.Binding
	GotoBottom   key.Binding
	Delete       *key.Binding // Optional key based on configuration
}

// Confirm view specific keys
type Confirm struct {
	Yes key.Binding
	No  key.Binding
}

// Restore holds the keys of the restore pane and of the restore asked
// about on the status line
type Restore struct {
	Yes     key.Binding
	No      key.Binding
	Restore key.Binding
	Rename  key.Binding
	Replace key.Binding
	Skip    key.Binding
	Up      key.Binding
	Down    key.Binding
	// Move is the help of Up and Down together
	Move   key.Binding
	Back   key.Binding
	OK     key.Binding
	Cancel key.Binding
	Stop   key.Binding
}

// KeyMap holds all key bindings and help functions
type KeyMap struct {
	Common  Common
	List    List
	Detail  Detail
	Confirm Confirm
	Restore Restore

	// Function to generate help view
	shortHelp func() []key.Binding
	fullHelp  func() [][]key.Binding
}

var (
	DefaultKeyMapListCursorUp      = list.DefaultKeyMap().CursorUp
	DefaultKeyMapListCursorDown    = list.DefaultKeyMap().CursorDown
	DefaultKeyMapListNextPage      = list.DefaultKeyMap().NextPage
	DefaultKeyMapListPrevPage      = list.DefaultKeyMap().PrevPage
	DefaultKeyMapListGoToStart     = list.DefaultKeyMap().GoToStart
	DefaultKeyMapListGoToEnd       = list.DefaultKeyMap().GoToEnd
	DefaultKeyMapListFilter        = list.DefaultKeyMap().Filter
	DefaultKeyMapListClearFilter   = list.DefaultKeyMap().ClearFilter
	DefaultKeyMapListShowFullHelp  = list.DefaultKeyMap().ShowFullHelp
	DefaultKeyMapListCloseFullHelp = list.DefaultKeyMap().CloseFullHelp
)

// PreviewKeys holds key bindings for preview viewport
var PreviewKeys = viewport.KeyMap{
	Up:           key.NewBinding(key.WithKeys("k", "up")),
	Down:         key.NewBinding(key.WithKeys("j", "down")),
	HalfPageUp:   key.NewBinding(key.WithKeys("u")),
	HalfPageDown: key.NewBinding(key.WithKeys("d")),
}

// NewKeyMap creates a new key map with the given configuration
func NewKeyMap(cfg KeyMapConfig) *KeyMap {
	km := &KeyMap{}

	// Initialize common keys
	km.Common = Common{
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
		),
	}

	// Initialize list view keys
	km.List = List{
		Esc: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "reset"),
		),
		Select: key.NewBinding(
			key.WithKeys("space"),
			key.WithHelp("space", "select"),
		),
		Band: key.NewBinding(
			key.WithKeys("a"),
			key.WithHelp("a", "band"),
		),
		SelectAll: key.NewBinding(
			key.WithKeys("ctrl+a"),
			key.WithHelp("ctrl+a", "all"),
		),
		View: key.NewBinding(
			key.WithKeys("v"),
			key.WithHelp("v", "view"),
		),
		Scope: key.NewBinding(
			key.WithKeys("."),
			key.WithHelp(".", "here / all"),
		),
		Sort: key.NewBinding(
			key.WithKeys("s"),
			key.WithHelp("s", "sort"),
		),
		Open: key.NewBinding(
			key.WithKeys("l", "right"),
			key.WithHelp("l/→", "open"),
		),
		Close: key.NewBinding(
			key.WithKeys("h", "left"),
			key.WithHelp("h/←", "close"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "restore"),
		),
	}

	// Initialize detail view keys
	km.Detail = Detail{
		Esc: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		PreviewUp: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "preview up"),
		),
		PreviewDown: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "preview down"),
		),
		HalfPageUp: key.NewBinding(
			key.WithKeys("u"),
			key.WithHelp("u", "½ page up"),
		),
		HalfPageDown: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "½ page down"),
		),
		Next: key.NewBinding(
			key.WithKeys("n"),
			key.WithHelp("n", "next"),
		),
		Prev: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "prev"),
		),
		GotoTop: key.NewBinding(
			key.WithKeys("g"),
			key.WithHelp("g", "go to start"),
		),
		GotoBottom: key.NewBinding(
			key.WithKeys("G"),
			key.WithHelp("G", "go to end"),
		),
	}

	// Add delete key if enabled
	if cfg.DeleteEnabled {
		deleteKey := key.NewBinding(
			key.WithKeys("D"),
			key.WithHelp("D", "delete"),
		)
		km.List.Delete = &deleteKey
		km.Detail.Delete = &deleteKey
	}

	km.Confirm = Confirm{
		Yes: key.NewBinding(
			key.WithKeys("y", "Y"),
			key.WithHelp("y", "delete"),
		),
		No: key.NewBinding(
			key.WithKeys("n", "N", "esc"),
			key.WithHelp("esc", "keep"),
		),
	}

	km.Restore = Restore{
		Yes:     key.NewBinding(key.WithKeys("y", "Y"), key.WithHelp("y", "restore")),
		No:      key.NewBinding(key.WithKeys("n", "N", "esc"), key.WithHelp("esc", "back")),
		Restore: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "restore")),
		Rename:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename")),
		Replace: key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "replace")),
		Skip:    key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "skip")),
		Up:      key.NewBinding(key.WithKeys("up", "k")),
		Down:    key.NewBinding(key.WithKeys("down", "j")),
		Move:    key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "move")),
		Back:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		OK:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "ok")),
		Cancel:  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
		Stop:    key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "stop after this file")),
	}

	// Set default full help function
	km.shortHelp = km.defaultShortHelp
	km.fullHelp = km.defaultFullHelp

	return km
}

// Help interface implementations

// ShortHelp returns condensed help view
func (k KeyMap) ShortHelp() []key.Binding {
	return k.shortHelp()
}

// FullHelp returns complete help view
func (k KeyMap) FullHelp() [][]key.Binding {
	return k.fullHelp()
}

// Default help function
func (k KeyMap) defaultShortHelp() []key.Binding {
	return []key.Binding{
		k.Common.Quit, k.Common.Help,
	}
}

// Default help function
func (k KeyMap) defaultFullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Common.Quit, k.Common.Help},
	}
}

// AsListKeyMap returns a KeyMap that only shows list view related help
func (k KeyMap) AsListKeyMap() KeyMap {
	newMap := k
	newMap.shortHelp = func() []key.Binding {
		return []key.Binding{
			DefaultKeyMapListCursorUp,
			DefaultKeyMapListCursorDown,
			k.List.Enter,
			k.List.Select,
			k.List.Band,
			DefaultKeyMapListFilter,
			k.List.View,
			DefaultKeyMapListShowFullHelp,
		}
	}
	newMap.fullHelp = func() [][]key.Binding {
		bindings := [][]key.Binding{
			{
				DefaultKeyMapListCursorUp,
				DefaultKeyMapListCursorDown,
				DefaultKeyMapListNextPage,
				DefaultKeyMapListPrevPage,
				DefaultKeyMapListGoToStart,
				DefaultKeyMapListGoToEnd,
			},
			{k.List.Enter, k.List.Esc, k.List.Select, k.List.Band, k.List.SelectAll},
			{k.List.View, k.List.Open, k.List.Close, k.List.Sort, k.Common.Quit, DefaultKeyMapListCloseFullHelp},
		}
		if k.List.Delete != nil {
			bindings[1] = append(bindings[1], *k.List.Delete)
		}
		return bindings
	}
	return newMap
}

// AsDetailKeyMap returns a KeyMap that only shows detail view related help
func (k KeyMap) AsDetailKeyMap() KeyMap {
	newMap := k
	newMap.shortHelp = func() []key.Binding {
		return []key.Binding{
			k.Detail.Esc, k.Detail.Next, k.Detail.Prev, DefaultKeyMapListShowFullHelp,
		}
	}
	newMap.fullHelp = func() [][]key.Binding {
		bindings := [][]key.Binding{
			{
				k.Detail.Next, k.Detail.Prev, k.Detail.Esc,
			},
			{
				k.Detail.PreviewUp, k.Detail.PreviewDown,
				k.Detail.HalfPageUp, k.Detail.HalfPageDown,
				k.Detail.GotoTop, k.Detail.GotoBottom,
			},
			{k.Common.Quit, DefaultKeyMapListCloseFullHelp},
		}
		if k.Detail.Delete != nil {
			bindings[0] = append(bindings[0], *k.Detail.Delete)
		}
		return bindings
	}
	return newMap
}

// AsFilterKeyMap returns a KeyMap that shows the keys of the filter while
// typing in it: in the picker, enter restores and esc hands the keys to the
// list; elsewhere enter keeps what was typed and esc clears it
func (k KeyMap) AsFilterKeyMap(picker bool) KeyMap {
	enter, esc := "apply", "clear"
	if picker {
		enter, esc = "restore", "list"
	}
	bindings := []key.Binding{
		key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", enter)),
		key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", esc)),
		key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "complete")),
		key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "move")),
	}
	newMap := k
	newMap.shortHelp = func() []key.Binding { return bindings }
	newMap.fullHelp = func() [][]key.Binding { return [][]key.Binding{bindings} }
	return newMap
}

// AsSortKeyMap returns a KeyMap that shows the keys of the sort menu
func (k KeyMap) AsSortKeyMap() KeyMap {
	bindings := []key.Binding{
		key.NewBinding(key.WithKeys("left", "right"), key.WithHelp("←/→", "move")),
		key.NewBinding(key.WithKeys("1", "2", "3", "4", "5"), key.WithHelp("1-5", "choose")),
		key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "set")),
		key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close")),
	}
	newMap := k
	newMap.shortHelp = func() []key.Binding { return bindings }
	newMap.fullHelp = func() [][]key.Binding { return [][]key.Binding{bindings} }
	return newMap
}
