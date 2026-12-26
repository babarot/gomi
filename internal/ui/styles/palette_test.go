package styles

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	chromastyles "github.com/alecthomas/chroma/v2/styles"

	"github.com/babarot/gomi/internal/config"
)

// TestNewPalette_EveryColor checks that every theme the config accepts
// gives every color of the palette, for both backgrounds, so that nothing
// is drawn without a color by accident.
func TestNewPalette_EveryColor(t *testing.T) {
	for _, name := range append(config.ThemeNames, "") {
		// an empty ui.style, as in a config that leaves the colors out
		p := NewPalette(config.UI{Theme: name})
		v := reflect.ValueOf(p)
		for i := range v.NumField() {
			c, ok := reflect.TypeAssert[Color](v.Field(i))
			if !ok {
				t.Fatalf("%s is not a Color", v.Type().Field(i).Name)
			}
			if c.Light == "" || c.Dark == "" {
				t.Errorf("theme %q: %s has no color", name, v.Type().Field(i).Name)
			}
		}
	}
}

func TestNewPalette_Style(t *testing.T) {
	style := config.StyleConfig{ListView: config.ListViewConfig{Cursor: "#123456"}}

	// ui.style adjusts the gomi theme, with or without its name
	for _, name := range []string{"", "gomi"} {
		if got := NewPalette(config.UI{Theme: name, Style: style}).Cursor; got != same("#123456") {
			t.Errorf("theme %q: Cursor = %v, want the ui.style color", name, got)
		}
	}
	// and no other theme
	if got := NewPalette(config.UI{Theme: "nord", Style: style}).Cursor; got == same("#123456") {
		t.Error("nord: Cursor is the ui.style color")
	}
}

// TestPreviewColorscheme checks that ui.preview.colorscheme highlights the
// preview of the gomi theme only, and that every other theme names a
// style chroma has.
func TestPreviewColorscheme(t *testing.T) {
	preview := config.PreviewConfig{Colorscheme: "monokai"}
	for _, name := range []string{"", "gomi"} {
		for _, isDark := range []bool{true, false} {
			if got := PreviewColorscheme(config.UI{Theme: name, Preview: preview}, isDark); got != "monokai" {
				t.Errorf("theme %q, dark %v: colorscheme = %q, want monokai", name, isDark, got)
			}
		}
	}
	// gomi's preview follows the background when ui.preview.colorscheme is
	// not set, as in a config file written by this gomi
	for isDark, want := range map[bool]string{true: "nord", false: "catppuccin-latte"} {
		if got := PreviewColorscheme(config.UI{}, isDark); got != want {
			t.Errorf("no colorscheme, dark %v: %q, want %q", isDark, got, want)
		}
		if _, ok := chromastyles.Registry[want]; !ok {
			t.Errorf("chroma has no style %q", want)
		}
	}
	for name, s := range schemes {
		if got := PreviewColorscheme(config.UI{Theme: name, Preview: preview}, true); got != s.Syntax {
			t.Errorf("theme %q: colorscheme = %q, want %q", name, got, s.Syntax)
		}
		if _, ok := chromastyles.Registry[s.Syntax]; !ok {
			t.Errorf("theme %q: chroma has no style %q", name, s.Syntax)
		}
	}
}

// TestNewPalette_OldConfig checks that the colors of a config file written
// by an older gomi, which has ui.style and ui.preview.colorscheme, are
// still drawn with the gomi theme.
func TestNewPalette_OldConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(home, "config.yaml")
	content := `ui:
  theme: gomi
  preview:
    colorscheme: monokai
  style:
    list_view:
      cursor: "#123456"
    deletion_dialog: "#FF007F"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPalette(cfg.UI)
	if p.Cursor != same("#123456") || p.Dialog != same("#FF007F") {
		t.Errorf("Cursor, Dialog = %v, %v, want the ui.style colors", p.Cursor, p.Dialog)
	}
	if got := PreviewColorscheme(cfg.UI, false); got != "monokai" {
		t.Errorf("colorscheme = %q, want monokai", got)
	}
}
