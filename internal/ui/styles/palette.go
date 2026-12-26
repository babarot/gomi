package styles

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/babarot/gomi/internal/config"
)

// Color is a color for a light and a dark terminal background. Values are
// hex colors or ANSI color numbers; an empty value is no color.
type Color struct {
	Light, Dark string
}

// same is a color that does not depend on the background.
func same(c string) Color { return Color{Light: c, Dark: c} }

// Of returns the color for a dark or light background.
func (c Color) Of(isDark bool) color.Color {
	if isDark {
		return lipgloss.Color(c.Dark)
	}
	return lipgloss.Color(c.Light)
}

// Palette is every color the TUI draws with, named by what it is used for.
type Palette struct {
	// The list
	Name              Color // a file name
	DirName           Color // a directory name
	CursorRow         Color // the background of the row under the cursor
	Heading           Color // the day over the files deleted on it
	Cursor            Color // the bar and the text of the row under the cursor
	Selected          Color // selected rows
	FilterMatch       Color // characters that match the filter
	FilterPrompt      Color // "Filter:"
	Description       Color // the line under a file name
	Dimmed            Color // file names while the filter is empty
	DimmedDescription Color // the line under them

	// The detail view
	Border        Color // the frame of the preview
	PreviewBorder Color // the rule between a file's details and its contents
	PreviewError  Color // the file type and the filler when a file cannot be previewed

	// The delete confirmation, and the ! mark
	Dialog Color // the question, and the mark and the name of each file it deletes

	// The help below each view
	HelpKey       Color
	HelpDesc      Color
	HelpSeparator Color
	HelpEllipsis  Color // the "…" when the help is cut off
}

// NewPalette returns the palette of the config's ui.theme. The "gomi"
// theme, also used when no theme is set, takes the colors set in ui.style
// over its own; other themes ignore ui.style. A config file written by an
// older gomi has every ui.style color, so those colors would otherwise hide
// any theme chosen later.
func NewPalette(cfg config.UI) Palette {
	if s, ok := schemes[cfg.Theme]; ok {
		return s.palette()
	}
	return gomiPalette(cfg.Style)
}

// gomiPalette is gomi's own colors, with the colors set in st over them.
func gomiPalette(st config.StyleConfig) Palette {
	// or is the config's color when it is set, else def
	or := func(c string, def Color) Color {
		if c == "" {
			return def
		}
		return same(c)
	}
	return Palette{
		Name:              Color{Light: "#262626", Dark: "#E4E4E4"},
		DirName:           Color{Light: "#1F6FB2", Dark: "#7AA2F7"},
		CursorRow:         Color{Light: "#CCCCCC", Dark: "#2E2E2E"},
		Heading:           Color{Light: "#4A4A4A", Dark: "#BBBBBB"},
		Cursor:            or(st.ListView.Cursor, Color{Light: "#9A3FA2", Dark: "#AD58B4"}),
		Selected:          or(st.ListView.Selected, Color{Light: "#357A30", Dark: "#5FB458"}),
		FilterMatch:       or(st.ListView.FilterMatch, Color{Light: "#A85500", Dark: "#F39C12"}),
		FilterPrompt:      or(st.ListView.FilterPrompt, Color{Light: "#1F6FB2", Dark: "#7AA2F7"}),
		Description:       Color{Light: "#626262", Dark: "#777777"},
		Dimmed:            Color{Light: "#808080", Dark: "#777777"},
		DimmedDescription: Color{Light: "#999999", Dark: "#4D4D4D"},

		Border:        or(st.DetailView.Border, Color{Light: "#808080", Dark: "#EEEEDD"}),
		PreviewBorder: or(st.DetailView.PreviewPane.Border, Color{Light: "#B0B0B0", Dark: "#3C3C3C"}),
		PreviewError:  same("8"),

		Dialog: or(st.DeletionDialog, Color{Light: "#D1365F", Dark: "#F7768E"}),

		HelpKey:       same("#626262"),
		HelpDesc:      Color{Light: "#808080", Dark: "#4A4A4A"},
		HelpSeparator: Color{Light: "#999999", Dark: "#3C3C3C"},
		// Bubbles v2 made its default a little lighter; this is v1's
		HelpEllipsis: Color{Light: "#DDDADA", Dark: "#3C3C3C"},
	}
}

// scheme is a theme of a few colors named by what they are for; every
// color of the palette is one of them. A scheme is made for one
// background, so it draws the same on either.
type scheme struct {
	Base    string // the terminal background the scheme is made for
	Surface string // labels and bars drawn on a background of their own
	Border  string // frames and lines
	Muted   string // the line under a file name, help
	Dim     string // what matters least
	Subtle  string // the frame around the file name
	Text    string // text on Surface, typed text
	Accent  string // the cursor, the filter prompt
	Dir     string // directory names
	OK      string // selected files
	Prompt  string // filter matches
	Warn    string // the delete confirmation

	// Syntax is the chroma style the preview is highlighted with
	Syntax string
}

// schemes are the themes besides "gomi", by name
var schemes = map[string]scheme{
	"catppuccin-mocha": {
		Base: "#1e1e2e", Surface: "#3b3b52", Border: "#525270", Muted: "#8888a4", Dim: "#706f87",
		Subtle: "#b0b8d1", Text: "#e0e4f0", Accent: "#96bfff", Dir: "#d4b0ff", OK: "#a6e3a1",
		Prompt: "#f9e2af", Warn: "#f5a3b5", Syntax: "catppuccin-mocha",
	},
	"catppuccin-latte": {
		Base: "#eff1f5", Surface: "#ccd0da", Border: "#bcc0cc", Muted: "#8c8fa1", Dim: "#9ca0b0",
		Subtle: "#6c6f85", Text: "#4c4f69", Accent: "#1e66f5", Dir: "#8839ef", OK: "#40a02b",
		Prompt: "#df8e1d", Warn: "#d20f39", Syntax: "catppuccin-latte",
	},
	"nord": {
		Base: "#2e3440", Surface: "#3b4252", Border: "#4c566a", Muted: "#7b88a1", Dim: "#616e88",
		Subtle: "#d8dee9", Text: "#eceff4", Accent: "#88c0d0", Dir: "#b48ead", OK: "#a3be8c",
		Prompt: "#ebcb8b", Warn: "#b48ead", Syntax: "nord",
	},
	// Tokyo Night's styles, from folke/tokyonight.nvim: Muted is its dark5,
	// Dim its dark3, Subtle its fg_dark, Border its terminal_black
	"tokyonight-night": {
		Base: "#1a1b26", Surface: "#292e42", Border: "#414868", Muted: "#737aa2", Dim: "#545c7e",
		Subtle: "#a9b1d6", Text: "#c0caf5", Accent: "#7aa2f7", Dir: "#bb9af7", OK: "#9ece6a",
		Prompt: "#e0af68", Warn: "#f7768e", Syntax: "tokyonight-night",
	},
	"tokyonight-storm": {
		Base: "#24283b", Surface: "#292e42", Border: "#414868", Muted: "#737aa2", Dim: "#545c7e",
		Subtle: "#a9b1d6", Text: "#c0caf5", Accent: "#7aa2f7", Dir: "#bb9af7", OK: "#9ece6a",
		Prompt: "#e0af68", Warn: "#f7768e", Syntax: "tokyonight-storm",
	},
	"tokyonight-moon": {
		Base: "#222436", Surface: "#2f334d", Border: "#444a73", Muted: "#737aa2", Dim: "#545c7e",
		Subtle: "#828bb8", Text: "#c8d3f5", Accent: "#82aaff", Dir: "#c099ff", OK: "#c3e88d",
		Prompt: "#ffc777", Warn: "#ff757f", Syntax: "tokyonight-moon",
	},
	"tokyonight-day": {
		Base: "#e1e2e7", Surface: "#c4c8da", Border: "#a1a6c5", Muted: "#68709a", Dim: "#8990b3",
		Subtle: "#6172b0", Text: "#3760bf", Accent: "#2e7de9", Dir: "#9854f1", OK: "#587539",
		Prompt: "#8c6c3e", Warn: "#f52a65", Syntax: "tokyonight-day",
	},
}

// PreviewColorscheme returns the chroma style the preview is highlighted
// with: the style of the theme, or for the "gomi" theme
// ui.preview.colorscheme; when it is not set, nord on a dark background
// and catppuccin-latte on a light one. Like ui.style, a config
// file written by an older gomi has ui.preview.colorscheme, so it would
// otherwise hide any theme chosen later.
func PreviewColorscheme(cfg config.UI, isDark bool) string {
	if s, ok := schemes[cfg.Theme]; ok {
		return s.Syntax
	}
	switch {
	case cfg.Preview.Colorscheme != "":
		return cfg.Preview.Colorscheme
	case isDark:
		return "nord"
	}
	return "catppuccin-latte"
}

func (s scheme) palette() Palette {
	return Palette{
		Name:              same(s.Text),
		DirName:           same(s.Dir),
		CursorRow:         same(s.Surface),
		Heading:           same(s.Subtle),
		Cursor:            same(s.Accent),
		Selected:          same(s.OK),
		FilterMatch:       same(s.Prompt),
		FilterPrompt:      same(s.Accent),
		Description:       same(s.Muted),
		Dimmed:            same(s.Muted),
		DimmedDescription: same(s.Dim),

		Border:        same(s.Subtle),
		PreviewBorder: same(s.Border),
		PreviewError:  same(s.Dim),

		Dialog: same(s.Warn),

		HelpKey:       same(s.Muted),
		HelpDesc:      same(s.Dim),
		HelpSeparator: same(s.Border),
		HelpEllipsis:  same(s.Border),
	}
}
