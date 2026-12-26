package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/babarot/gomi/internal/config"
	"github.com/babarot/gomi/internal/trash"
	"github.com/babarot/gomi/internal/ui/keys"
	"github.com/babarot/gomi/internal/ui/styles"
)

// asModel extracts Model from tea.Model with a fatal on type mismatch
func asModel(t *testing.T, m tea.Model) Model {
	t.Helper()
	model, ok := m.(Model)
	if !ok {
		t.Fatalf("unexpected model type: %T", m)
	}
	return model
}

// newTestModel creates a minimal Model for testing Update logic
func newTestModel() Model {
	cfg := config.NewDefaultConfig()
	km := keys.NewKeyMap(keys.KeyMapConfig{DeleteEnabled: true})

	l := newFileList()
	sizes := map[string]int64{}
	l.sizeCount = func() int { return len(sizes) }

	return Model{
		state:     NewViewState(),
		keyMap:    km,
		selection: &SelectionManager{items: []File{}},
		config:    cfg.UI,
		list:      &l,
		width:     80,
		height:    40,
		settled:   true,
		viewport:  viewport.Model{},
		previews:  map[string]previewResult{},
		sizes:     sizes,
		reading:   map[string]bool{},
		origins:   map[string]origin{},
		help:      help.New(),
	}
}

func TestUpdate_WindowSizeMsg(t *testing.T) {
	m := newTestModel()

	msg := tea.WindowSizeMsg{Width: 120, Height: 40}
	updated, _ := m.Update(msg)
	model := asModel(t, updated)

	if model.width != 120 {
		t.Errorf("width = %d, want 120", model.width)
	}
}

func TestUpdate_WindowSizeMsg_ShrinksListHeight(t *testing.T) {
	m := newTestModel()

	const termHeight = 20
	msg := tea.WindowSizeMsg{Width: 80, Height: termHeight}
	updated, _ := m.Update(msg)
	model := asModel(t, updated)

	if model.height > termHeight {
		t.Errorf("height = %d, want <= %d (terminal height); "+
			"the UI is not following the terminal height and will push items off-screen",
			model.height, termHeight)
	}
}

func TestUpdate_WindowSizeMsg_SetsHelpWidth(t *testing.T) {
	m := newTestModel()

	const termWidth = 70
	msg := tea.WindowSizeMsg{Width: termWidth, Height: 20}
	updated, _ := m.Update(msg)
	model := asModel(t, updated)

	if model.help.Width() == 0 {
		t.Fatal("help.Width = 0; the help model was not informed of the " +
			"terminal width, so its View() will not truncate and may overflow")
	}
	if model.help.Width() > termWidth {
		t.Errorf("help.Width = %d, want <= %d (terminal width)",
			model.help.Width(), termWidth)
	}
}

func TestView_FitsSmallTerminal(t *testing.T) {
	m := newTestModel()
	m.help.Styles = helpStyles(styles.NewPalette(m.config), true)
	m.state.SetView(ListView)

	const (
		termWidth  = 70
		termHeight = 20
	)
	msg := tea.WindowSizeMsg{Width: termWidth, Height: termHeight}
	updated, _ := m.Update(msg)
	model := asModel(t, updated)

	view := model.View().Content

	if h := lipgloss.Height(view); h > termHeight {
		t.Errorf("View height = %d lines, want <= %d; "+
			"output is taller than the terminal so the top rows scroll off",
			h, termHeight)
	}
	if w := lipgloss.Width(view); w > termWidth {
		t.Errorf("View width = %d cols, want <= %d; "+
			"output is wider than the terminal so the right edge is clipped/wrapped",
			w, termWidth)
	}
}

// TestUpdate_WindowSizeMsg_HeightZero verifies that a synthetic
// WindowSizeMsg with only Width set (sent by confirm-view cancel
// paths in update.go) does not collapse the list height.
func TestUpdate_WindowSizeMsg_HeightZero(t *testing.T) {
	m := newTestModel()

	// First, set a real terminal size.
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = asModel(t, updated)
	prevHeight := m.height

	// Then send a width-only message (Height == 0).
	updated, _ = m.Update(tea.WindowSizeMsg{Width: m.width})
	model := asModel(t, updated)

	if model.height != prevHeight {
		t.Errorf("height = %d, want %d; "+
			"width-only WindowSizeMsg must not change the height",
			model.height, prevHeight)
	}
}

func TestUpdate_ErrorMsg(t *testing.T) {
	m := newTestModel()

	msg := errorMsg{err: errors.New("test error")}
	updated, cmd := m.Update(msg)
	model := asModel(t, updated)

	if model.state.current != Quitting {
		t.Errorf("state = %v, want Quitting", model.state.current)
	}
	if model.err == nil {
		t.Error("err should be set")
	}
	if cmd == nil {
		t.Error("should return tea.Quit cmd")
	}
}

func TestUpdate_FileListLoadedMsg(t *testing.T) {
	m := newTestModel()

	file := newTestFile("loaded.txt")
	msg := FileListLoadedMsg{files: []File{file}}
	updated, _ := m.Update(msg)
	model := asModel(t, updated)

	items := model.list.files
	if len(items) != 1 {
		t.Errorf("items = %d, want 1", len(items))
	}
}

// A file that cannot be deleted keeps the UI open: the others are deleted,
// it stays in the list and in the selection, and the status line tells why
// until a key is pressed.
func TestUpdate_DeletePartlyFails(t *testing.T) {
	m := newTestModel()
	dir := t.TempDir()
	path := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	denied := &fs.PathError{Op: "unlinkat", Path: "b.txt", Err: syscall.EACCES}
	rec := &removeRecorder{fail: map[string]error{"b.txt": denied}}
	m.trash = rec
	f1 := File{File: &trash.File{Name: "a.txt", TrashPath: path("a.txt")}}
	f2 := File{File: &trash.File{Name: "b.txt", TrashPath: path("b.txt")}}
	f3 := File{File: &trash.File{Name: "c.txt", TrashPath: path("c.txt")}}
	m.files = []File{f1, f2, f3}
	m.list.setFiles(m.files, now())
	m.selection.Add(f1)
	m.selection.Add(f2)
	m.selection.Add(f3)
	m.state.SetView(ListView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	m = asModel(t, updated)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = asModel(t, updated)
	updated, quit := m.Update(cmd())
	m = asModel(t, updated)

	if m.state.current == Quitting {
		t.Fatal("the UI should stay open")
	}
	if quit != nil {
		if _, ok := quit().(tea.QuitMsg); ok {
			t.Fatal("the UI should not quit")
		}
	}
	if len(rec.removed) != 2 || rec.removed[0] != "a.txt" || rec.removed[1] != "c.txt" {
		t.Errorf("removed = %v, want [a.txt c.txt]", rec.removed)
	}
	if len(m.list.files) != 1 || m.list.files[0] != f2 {
		t.Errorf("list = %v, want [b.txt]", m.list.files)
	}
	if len(m.selection.items) != 1 || m.selection.items[0] != f2 {
		t.Errorf("selection = %v, want [b.txt]", m.selection.items)
	}
	want := "could not delete 1 of 3 files: b.txt (permission denied)"
	if m.statusErr != want {
		t.Errorf("status = %q, want %q", m.statusErr, want)
	}

	// the next delete lists the rest from what is left
	if len(m.files) != 1 || m.files[0] != f2 {
		t.Errorf("files = %v, want [b.txt]", m.files)
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	if got := asModel(t, updated).statusErr; got != "" {
		t.Errorf("status after a key = %q, want none", got)
	}
}

// A storage that fails after the file is gone, as the legacy one does when
// it cannot save its history, still has the file dropped from the list and
// the selection; the error is told all the same.
func TestUpdate_DeleteFailsAfterTheFileIsGone(t *testing.T) {
	m := newTestModel()
	m.trash = &removeRecorder{fail: map[string]error{"gone.txt": errors.New("failed to save history")}}
	f := File{File: &trash.File{Name: "gone.txt", TrashPath: filepath.Join(t.TempDir(), "gone.txt")}}
	m.files = []File{f}
	m.list.setFiles(m.files, now())
	m.selection.Add(f)
	m.state.SetView(ListView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	m = asModel(t, updated)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = asModel(t, updated)
	updated, _ = m.Update(cmd())
	m = asModel(t, updated)

	if len(m.list.files) != 0 || len(m.selection.items) != 0 {
		t.Errorf("list = %v, selection = %v, want both empty", m.list.files, m.selection.items)
	}
	if want := "could not delete 1 of 1 file: gone.txt (failed to save history)"; m.statusErr != want {
		t.Errorf("status = %q, want %q", m.statusErr, want)
	}
}

func TestDeleteFailedText(t *testing.T) {
	denied := &fs.PathError{Op: "unlinkat", Path: "/trash/build", Err: syscall.EACCES}
	dir := File{File: &trash.File{Name: "build", IsDir: true}}
	other := File{File: &trash.File{Name: "x"}}
	tests := []struct {
		total  int
		failed []deleteFailure
		want   string
	}{
		{1, []deleteFailure{{dir, denied}}, "could not delete 1 of 1 file: build/ (permission denied)"},
		{3, []deleteFailure{{dir, denied}, {other, errors.New("busy")}}, "could not delete 2 of 3 files: build/ (permission denied) and 1 more"},
	}
	for _, tt := range tests {
		if got := deleteFailedText(tt.total, tt.failed); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestUpdate_ListView_Quit(t *testing.T) {
	m := newTestModel()
	m.state.SetView(ListView)

	msg := tea.KeyPressMsg{Code: 'q', Text: "q"}
	updated, cmd := m.Update(msg)
	model := asModel(t, updated)

	if model.state.current != Quitting {
		t.Errorf("state = %v, want Quitting", model.state.current)
	}
	if cmd == nil {
		t.Error("should return tea.Quit cmd")
	}
}

func TestUpdate_ListView_CtrlC(t *testing.T) {
	m := newTestModel()
	m.state.SetView(ListView)

	msg := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	updated, cmd := m.Update(msg)
	model := asModel(t, updated)

	if model.state.current != Quitting {
		t.Errorf("state = %v, want Quitting", model.state.current)
	}
	if cmd == nil {
		t.Error("should return tea.Quit cmd")
	}
}

func TestUpdate_DetailView_EscReturnsToList(t *testing.T) {
	m := newTestModel()
	m.state.SetView(DetailView)

	msg := tea.KeyPressMsg{Code: tea.KeyEscape}
	updated, _ := m.Update(msg)
	model := asModel(t, updated)

	if model.state.current != ListView {
		t.Errorf("state = %v, want ListView", model.state.current)
	}
}

func TestUpdate_DetailView_Quit(t *testing.T) {
	m := newTestModel()
	m.state.SetView(DetailView)

	msg := tea.KeyPressMsg{Code: 'q', Text: "q"}
	updated, cmd := m.Update(msg)
	model := asModel(t, updated)

	if model.state.current != Quitting {
		t.Errorf("state = %v, want Quitting", model.state.current)
	}
	if cmd == nil {
		t.Error("should return tea.Quit cmd")
	}
}

func TestUpdate_ConfirmView_Keep(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{{Code: 'n', Text: "n"}, {Code: 'N', Text: "N"}, {Code: tea.KeyEscape}} {
		m := newTestModel()
		m.selection = &SelectionManager{items: []File{}}
		m.state.OpenConfirm([]File{{File: &trash.File{Name: "a.txt"}}})

		updated, cmd := m.Update(k)
		model := asModel(t, updated)
		if model.state.Confirming() {
			t.Errorf("%s did not close the confirmation", k)
		}
		if cmd != nil {
			t.Errorf("%s returned a command", k)
		}
	}
}

func TestUpdate_ConfirmView_Quit(t *testing.T) {
	m := newTestModel()
	m.selection = &SelectionManager{items: []File{}}
	m.state.OpenConfirm([]File{{File: &trash.File{Name: "a.txt"}}})

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	model := asModel(t, updated)

	if model.state.current != Quitting {
		t.Errorf("state = %v, want Quitting", model.state.current)
	}
	if cmd == nil {
		t.Error("should return tea.Quit cmd")
	}
}

// A key pressed by mistake does not close the confirmation, so that
// nothing looks deleted that is not
func TestUpdate_ConfirmView_OtherKeysDoNothing(t *testing.T) {
	m := newTestModel()
	m.selection = &SelectionManager{items: []File{}}
	m.state.OpenConfirm([]File{{File: &trash.File{Name: "a.txt"}}})

	for _, k := range []tea.KeyPressMsg{{Code: 'j', Text: "j"}, {Code: 'D', Text: "D"}, {Code: tea.KeyEnter}, {Code: tea.KeyTab}, {Code: 'Y', Text: "E"}} {
		updated, cmd := m.Update(k)
		m = asModel(t, updated)
		if !m.state.Confirming() {
			t.Fatalf("%s closed the confirmation", k)
		}
		if cmd != nil {
			t.Errorf("%s returned a command", k)
		}
	}
}

func TestUpdate_ShowDetailMsg(t *testing.T) {
	m := newTestModel()

	file := File{File: &trash.File{Name: "detail.txt", TrashPath: "/trash/detail.txt"}}
	msg := ShowDetailMsg{file: file}
	updated, _ := m.Update(msg)
	model := asModel(t, updated)

	if model.state.current != DetailView {
		t.Errorf("state = %v, want DetailView", model.state.current)
	}
	if model.detailFile.Name != "detail.txt" {
		t.Errorf("detailFile.Name = %q, want %q", model.detailFile.Name, "detail.txt")
	}
}

func TestUpdate_ShowDetailMsg_ReadsOnce(t *testing.T) {
	m := newTestModel()
	dir := File{File: &trash.File{Name: "d", TrashPath: "/trash/d", IsDir: true}}
	file := File{File: &trash.File{Name: "f", TrashPath: "/trash/f", Size: 5, SizeKnown: true}}

	// a directory's preview and size are read; a file's size is known
	if got := len(m.loadDetail(dir)); got != 2 {
		t.Errorf("commands for a directory = %d, want 2", got)
	}
	if got := len(m.loadDetail(file)); got != 1 {
		t.Errorf("commands for a file = %d, want 1", got)
	}

	// a read that has started is not started again
	if got := len(m.loadDetail(dir)); got != 0 {
		t.Errorf("commands while reading = %d, want 0", got)
	}

	// what was read is not read again
	updated, _ := m.Update(previewLoadedMsg{path: "/trash/d", previewResult: previewResult{content: "a/", available: true}})
	updated, _ = updated.Update(sizeLoadedMsg{path: "/trash/d", size: 42})
	model := asModel(t, updated)
	if got := len(model.loadDetail(dir)); got != 0 {
		t.Errorf("commands after reading = %d, want 0", got)
	}
	if got := model.sizeText(dir); got != "42B" {
		t.Errorf("sizeText = %q, want %q", got, "42B")
	}
}

func TestUpdate_PreviewLoadedMsg_AfterMovingOn(t *testing.T) {
	m := newTestModel()
	a := File{File: &trash.File{Name: "a", TrashPath: "/trash/a"}}
	b := File{File: &trash.File{Name: "b", TrashPath: "/trash/b"}}

	updated, _ := m.Update(ShowDetailMsg{file: a})
	updated, _ = updated.Update(ShowDetailMsg{file: b})
	// a's preview comes after the view moved on to b
	updated, _ = updated.Update(previewLoadedMsg{path: "/trash/a", previewResult: previewResult{content: "content of a", available: true}})
	model := asModel(t, updated)

	if got := model.viewport.GetContent(); got == "content of a" {
		t.Error("b's view shows a's preview")
	}
	if _, ok := model.previews["/trash/a"]; !ok {
		t.Error("a's preview is not kept")
	}

	// going back to a shows it without reading it again
	updated, _ = model.Update(ShowDetailMsg{file: a})
	model = asModel(t, updated)
	if got := model.viewport.GetContent(); got != "content of a" {
		t.Errorf("viewport = %q, want a's preview", got)
	}
}

func TestUpdate_KittyGraphicsAnswer(t *testing.T) {
	m := newTestModel()
	a := File{File: &trash.File{Name: "a", TrashPath: "/trash/a"}}

	updated, _ := m.Update(ShowDetailMsg{file: a})
	updated, _ = updated.Update(previewLoadedMsg{path: "/trash/b", previewResult: previewResult{content: "half blocks", available: true}})

	// an answer to something else is not taken for one
	updated, _ = updated.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7}, Payload: []byte("OK")})
	if asModel(t, updated).kittyGraphics {
		t.Fatal("an answer to another ID turns on the kitty graphics protocol")
	}

	updated, cmd := updated.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyQueryID}, Payload: []byte("OK")})
	model := asModel(t, updated)
	if !model.kittyGraphics {
		t.Fatal("the answer does not turn on the kitty graphics protocol")
	}
	if _, ok := model.previews["/trash/b"]; ok {
		t.Error("a preview read before the answer is kept")
	}
	// a's preview is being read already, so it is not read twice
	if cmd != nil {
		t.Error("the answer reads a's preview again while it is being read")
	}

	// a's preview read before the answer is read again
	updated, cmd = model.Update(previewLoadedMsg{path: "/trash/a", previewResult: previewResult{content: "half blocks", available: true}})
	model = asModel(t, updated)
	if _, ok := model.previews["/trash/a"]; ok {
		t.Error("a preview read before the answer is kept")
	}
	if cmd == nil || !model.reading[previewKey("/trash/a")] {
		t.Error("a's preview is not read again")
	}
}

func TestLoadDetail_ImageOfAnotherSize(t *testing.T) {
	m := newTestModel()
	m.viewport.SetWidth(40)
	m.viewport.SetHeight(20)
	f := File{File: &trash.File{Name: "a.png", TrashPath: "/trash/a.png", SizeKnown: true}}

	m.previews[f.TrashPath] = previewResult{available: true, kitty: true, imageID: 1, size: image.Pt(40, 20)}
	if got := len(m.loadDetail(f)); got != 0 {
		t.Errorf("commands for an image of the same size = %d, want 0", got)
	}

	// the pane grew, as when the detail view opens over the list
	m.viewport.SetWidth(80)
	if got := len(m.loadDetail(f)); got != 1 {
		t.Fatalf("commands for an image of another size = %d, want 1", got)
	}

	// the image read again frees the one it replaces
	updated, cmd := m.Update(previewLoadedMsg{path: f.TrashPath, previewResult: previewResult{available: true, kitty: true, imageID: 2, size: image.Pt(80, 20), graphics: "image"}})
	if got := asModel(t, updated).previews[f.TrashPath].imageID; got != 2 {
		t.Errorf("imageID = %d, want 2", got)
	}
	raw, ok := cmd().(tea.RawMsg)
	if !ok {
		t.Fatalf("got %T, want tea.RawMsg", cmd())
	}
	if want := "image" + deleteImages([]int{1}); raw.Msg != want {
		t.Errorf("sent %q, want %q", raw.Msg, want)
	}
}

func TestLoadDetail_HalfBlocksOfAnotherSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	fp, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(fp, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	fp.Close()
	f := File{File: &trash.File{Name: "a.png", TrashPath: path, SizeKnown: true}}

	msg, ok := loadPreviewCmd(f, 40, 20, false, image.Point{})().(previewLoadedMsg)
	if !ok {
		t.Fatalf("got %T, want previewLoadedMsg", msg)
	}
	if msg.size != image.Pt(40, 20) {
		t.Errorf("size = %v, want the pane the image was drawn for", msg.size)
	}

	m := newTestModel()
	m.viewport.SetWidth(40)
	m.viewport.SetHeight(20)
	m.previews[path] = msg.previewResult
	if got := len(m.loadDetail(f)); got != 0 {
		t.Errorf("commands for half blocks of the same size = %d, want 0", got)
	}
	m.viewport.SetWidth(80)
	if got := len(m.loadDetail(f)); got != 1 {
		t.Errorf("commands for half blocks of another size = %d, want 1", got)
	}

	// an image that could not be drawn is read again in another pane
	delete(m.reading, previewKey(path))
	broken := filepath.Join(t.TempDir(), "broken.png")
	if err := os.WriteFile(broken, []byte("\x89PNG\r\n\x1a\nbroken"), 0o644); err != nil {
		t.Fatal(err)
	}
	bf := File{File: &trash.File{Name: "broken.png", TrashPath: broken, SizeKnown: true}}
	msg, ok = loadPreviewCmd(bf, 40, 20, false, image.Point{})().(previewLoadedMsg)
	if !ok || msg.available {
		t.Fatalf("got %+v, want a preview that cannot be drawn", msg)
	}
	m.previews[broken] = msg.previewResult
	if got := len(m.loadDetail(bf)); got != 1 {
		t.Errorf("commands for an image that could not be drawn = %d, want 1", got)
	}

	// half blocks free nothing in the terminal
	updated, cmd := m.Update(previewLoadedMsg{path: path, previewResult: previewResult{available: true, size: image.Pt(80, 20)}})
	if got := asModel(t, updated).previews[path].size; got != image.Pt(80, 20) {
		t.Errorf("size = %v, want %v", got, image.Pt(80, 20))
	}
	if cmd != nil {
		if _, ok := cmd().(tea.RawMsg); ok {
			t.Error("replacing half blocks sends something to the terminal")
		}
	}
}

// A text is highlighted for the background of the terminal: one read before
// the terminal told a light background is read again, whether the read ended
// before the answer or after it
func TestBackground_HighlightsAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(path, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := File{File: &trash.File{Name: "main.go", TrashPath: path, SizeKnown: true}, syntaxHighlight: true}
	light := tea.BackgroundColorMsg{Color: color.White}

	read := func(m Model) previewLoadedMsg {
		t.Helper()
		cmds := m.loadDetail(f)
		if len(cmds) != 1 {
			t.Fatalf("commands = %d, want the read of the preview", len(cmds))
		}
		msg, ok := cmds[0]().(previewLoadedMsg)
		if !ok {
			t.Fatalf("got %T, want previewLoadedMsg", msg)
		}
		return msg
	}
	newModel := func() Model {
		m := newTestModel()
		m.isDark = true
		m.detailFile = f
		return m
	}

	t.Run("read before the answer", func(t *testing.T) {
		m := newModel()
		updated, _ := m.Update(read(m))
		m = asModel(t, updated)
		if got := m.previews[path].colorscheme; got != "nord" {
			t.Fatalf("colorscheme = %q, want nord", got)
		}
		updated, cmd := m.Update(light)
		if _, ok := asModel(t, updated).previews[path]; ok || cmd == nil {
			t.Error("the preview for a dark background is kept")
		}
	})

	t.Run("read ends after the answer", func(t *testing.T) {
		m := newModel()
		msg := read(m)
		updated, _ := m.Update(light)
		updated, cmd := asModel(t, updated).Update(msg)
		m = asModel(t, updated)
		if _, ok := m.previews[path]; ok || cmd == nil {
			t.Fatal("the preview for a dark background is shown")
		}
		delete(m.reading, previewKey(path))
		updated, _ = m.Update(read(m))
		if got := asModel(t, updated).previews[path].colorscheme; got != "catppuccin-latte" {
			t.Errorf("colorscheme = %q, want catppuccin-latte", got)
		}
	})
}

// removeRecorder is a trash that records which files are removed; a file
// named in fail is not removed and fails with its error.
type removeRecorder struct {
	trash.Trash
	removed []string
	fail    map[string]error
}

func (r *removeRecorder) Remove(file *trash.File) error {
	if err := r.fail[file.Name]; err != nil {
		return err
	}
	r.removed = append(r.removed, file.Name)
	return nil
}

func TestUpdate_DetailView_DeleteConfirmsDetailFile(t *testing.T) {
	m := newTestModel()
	file := File{File: &trash.File{Name: "detail.txt"}}
	m.detailFile = file
	m.state.SetView(DetailView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	model := asModel(t, updated)

	if !model.state.Confirming() {
		t.Fatal("should have opened the confirmation")
	}
	if got := model.state.confirmation.files; len(got) != 1 || got[0] != file {
		t.Errorf("confirmation files = %v, want [detail.txt]", got)
	}
}

func TestUpdate_DetailView_DeleteConfirmsSelection(t *testing.T) {
	m := newTestModel()
	f1 := File{File: &trash.File{Name: "a.txt"}}
	f2 := File{File: &trash.File{Name: "b.txt"}}
	m.selection.Add(f1)
	m.selection.Add(f2)
	m.detailFile = File{File: &trash.File{Name: "detail.txt"}}
	m.state.SetView(DetailView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	model := asModel(t, updated)

	if got := model.state.confirmation.files; len(got) != 2 || got[0] != f1 || got[1] != f2 {
		t.Errorf("confirmation files = %v, want [a.txt b.txt]", got)
	}
}

func TestUpdate_ConfirmView_DeletesConfirmedFiles(t *testing.T) {
	m := newTestModel()
	rec := &removeRecorder{}
	m.trash = rec
	confirmed := File{File: &trash.File{Name: "confirmed.txt"}}
	other := File{File: &trash.File{Name: "other.txt"}}
	m.list.setFiles([]File{other}, now())
	m.selection.Add(confirmed)
	m.state.SetView(ListView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	m = asModel(t, updated)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	model := asModel(t, updated)

	if cmd == nil {
		t.Fatal("should return the delete cmd")
	}
	updated, _ = model.Update(cmd())
	model = asModel(t, updated)
	if len(rec.removed) != 1 || rec.removed[0] != "confirmed.txt" {
		t.Errorf("removed = %v, want [confirmed.txt]", rec.removed)
	}
	if model.selection.Contains(confirmed) {
		t.Error("deleted file should be dropped from the selection")
	}
}

// More than one file is deleted with y alone, as one is
func TestUpdate_ConfirmView_DeletesManyWithY(t *testing.T) {
	m := newTestModel()
	rec := &removeRecorder{}
	m.trash = rec
	f1 := File{File: &trash.File{Name: "a.txt"}}
	f2 := File{File: &trash.File{Name: "b.txt"}}
	kept := File{File: &trash.File{Name: "kept.txt"}}
	m.list.setFiles([]File{kept}, now())
	m.selection.Add(f1)
	m.selection.Add(f2)
	m.state.SetView(ListView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	m = asModel(t, updated)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	model := asModel(t, updated)

	if cmd == nil {
		t.Fatal("should return the delete cmd")
	}
	updated, _ = model.Update(cmd())
	model = asModel(t, updated)
	if len(rec.removed) != 2 || rec.removed[0] != "a.txt" || rec.removed[1] != "b.txt" {
		t.Errorf("removed = %v, want [a.txt b.txt]", rec.removed)
	}
	if len(model.selection.items) != 0 {
		t.Errorf("selection = %v, want empty", model.selection.items)
	}
}

func TestUpdate_ListView_DeleteSelectionWithoutCursor(t *testing.T) {
	m := newTestModel()
	f1 := File{File: &trash.File{Name: "a.txt"}}
	m.selection.Add(f1)
	m.state.SetView(ListView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	model := asModel(t, updated)

	if !model.state.Confirming() {
		t.Fatal("should have opened the confirmation")
	}
	if got := model.state.confirmation.files; len(got) != 1 || got[0] != f1 {
		t.Errorf("confirmation files = %v, want [a.txt]", got)
	}
}

// Deleting from the detail view with files selected deletes the selection
// the confirmation was opened for, not the file on the cursor.
func TestUpdate_DetailView_DeleteRemovesSelectionNotCursor(t *testing.T) {
	m := newTestModel()
	rec := &removeRecorder{}
	m.trash = rec
	f1 := File{File: &trash.File{Name: "a.txt"}}
	f2 := File{File: &trash.File{Name: "b.txt"}}
	cursor := File{File: &trash.File{Name: "cursor.txt"}}
	m.list.setFiles([]File{cursor}, now())
	m.selection.Add(f1)
	m.selection.Add(f2)
	m.detailFile = cursor
	m.state.SetView(DetailView)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	m = asModel(t, updated)
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})

	if cmd == nil {
		t.Fatal("should return the delete cmd")
	}
	cmd()
	if len(rec.removed) != 2 || rec.removed[0] != "a.txt" || rec.removed[1] != "b.txt" {
		t.Errorf("removed = %v, want [a.txt b.txt]", rec.removed)
	}
}

func TestLoadPreviewCmd_DirectoryGone(t *testing.T) {
	// the directory is deleted before its preview is read
	f := File{File: &trash.File{Name: "gone", TrashPath: filepath.Join(t.TempDir(), "gone"), IsDir: true}}
	msg, ok := loadPreviewCmd(f, 60, 20, false, image.Point{})().(previewLoadedMsg)
	if !ok {
		t.Fatalf("got %T, want previewLoadedMsg", msg)
	}
	if msg.available {
		t.Error("a deleted directory has a preview")
	}
}

func TestUpdate_Filter_CtrlCQuits(t *testing.T) {
	m := newTestModel()
	m.list.filtering = true
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if asModel(t, updated).state.current != Quitting || cmd == nil {
		t.Error("ctrl+c while filtering does not quit")
	}
}

func TestUpdate_HeightFromCursor(t *testing.T) {
	m := newTestModel()
	m.settled = false
	m.cursorY = -1
	if v := m.View().Content; v != "" {
		t.Errorf("drawn before the cursor is known:\n%s", v)
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	updated, _ = updated.Update(tea.CursorPositionMsg{Y: 4})
	m = asModel(t, updated)
	if !m.settled || m.height != 36 {
		t.Errorf("settled %v, height %d; want true, 36 (the rows below the prompt)", m.settled, m.height)
	}
}

func TestTargets(t *testing.T) {
	m := newTestModel()
	a, b := listFile("a", time.Hour, "run"), listFile("b", time.Hour+time.Second, "run")
	c := listFile("c", 2*time.Hour, "")
	m.list.setFiles([]File{a, b, c}, listNow)
	m.list.setView(viewBatches, listNow)
	m.list.toggle(false, listNow) // close the run's fold, the cursor on it

	// on a fold: its files
	if got := m.targets(listNow); len(got) != 2 {
		t.Errorf("targets on a fold = %d files, want 2", len(got))
	}
	// the selection wins wherever the cursor is
	m.selection.Add(c)
	if got := m.targets(listNow); len(got) != 1 || got[0].Name != "c" {
		t.Errorf("targets with a selection = %v, want [c]", got)
	}
}

func TestNextView(t *testing.T) {
	m := newTestModel()
	m.config.Views = []string{"batches", "group"}
	m.list.view = viewGroup
	if got := m.nextView(); got != "batches" {
		t.Errorf("nextView after group = %q, want batches (the views wrap)", got)
	}
}

// Moving from a file to its fold before the file's preview is due must
// drop the read: the preview then shows no file.
func TestUpdate_PreviewDueAfterMovingToFold(t *testing.T) {
	m := newTestModel()
	m.width = 140 // the preview shows right of the list
	a, b := listFile("a", time.Hour, "run"), listFile("b", time.Hour+time.Second, "run")
	m.list.setFiles([]File{a, b}, listNow)
	m.list.setView(viewBatches, listNow)
	m.list.move(1, listNow) // on a, in the open fold
	m, _ = m.followCursor(nil)
	due := previewDueMsg{seq: m.previewSeq}

	m.list.toggle(false, listNow) // close the fold, the cursor on it
	m, _ = m.followCursor(nil)
	updated, cmd := m.Update(due) // must not panic
	if cmd != nil {
		t.Errorf("a read started for the file the cursor left")
	}
	_ = updated
}

func TestUpdate_PickerEscKeepsQuery(t *testing.T) {
	m := newTestModel()
	m.list.setFiles([]File{listFile("a", time.Hour, "")}, listNow)
	m.list.setView(viewPicker, listNow)
	m.list.filtering = true
	m.list.filter.Focus()
	m.list.filter.SetValue("a")
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = asModel(t, updated)
	if m.list.filtering || m.list.filter.Value() != "a" {
		t.Errorf("after esc: filtering %v, query %q; want false, a", m.list.filtering, m.list.filter.Value())
	}
	// v now works on the list
	updated, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	if got := asModel(t, updated).list.view; got == viewPicker {
		t.Error("v did not change the view after esc")
	}
}

func TestUpdate_SortMenu(t *testing.T) {
	m := newTestModel()
	m.list.setView(viewPicker, listNow)
	updated, _ := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	m = asModel(t, updated)
	if !m.sortMenu {
		t.Fatal("s did not open the sort menu")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: '3', Text: "3"})
	m = asModel(t, updated)
	if m.sortMenu || m.list.sort != 2 {
		t.Errorf("after 3: menu %v, sort %d; want closed, 2", m.sortMenu, m.list.sort)
	}
}

// A size that reorders the picker by size keeps the cursor, the preview
// and what enter acts on on the same file.
func TestUpdate_SizeKeepsCursorInSizeOrder(t *testing.T) {
	m := newTestModel()
	a, b := listFile("a", time.Hour, ""), listFile("b", 2*time.Hour, "")
	a.IsDir, b.IsDir = true, true
	m.list.setFiles([]File{a, b}, listNow)
	m.list.setView(viewPicker, listNow)
	m.list.sizeOf = m.knownSize
	m.list.sort = sortBySize
	m.sizes["/trash/a"] = 10
	m.list.toStart(listNow) // on a, the only one sized
	updated, _ := m.Update(sizeLoadedMsg{path: "/trash/b", size: 99})
	m = asModel(t, updated)
	if f, _ := m.list.current(listNow); f.Name != "a" {
		t.Errorf("cursor on %q after b was sized, want a", f.Name)
	}
}

// A paste into the filter narrows the list and moves the cursor as typing
// does.
func TestUpdate_PasteNarrows(t *testing.T) {
	m := newTestModel()
	m.list.setFiles([]File{listFile("apple", time.Hour, ""), listFile("berry", 2*time.Hour, "")}, listNow)
	m.list.setView(viewPicker, listNow)
	m.list.filtering = true
	m.list.filter.Focus()
	m.list.filter.Focus()
	updated, _ := m.Update(tea.PasteMsg{Content: "berry"})
	m = asModel(t, updated)
	if f, _ := m.list.current(listNow); f.Name != "berry" {
		t.Errorf("cursor on %q after pasting berry, want berry", f.Name)
	}
}

func TestUpdate_PickerHMovesByPage(t *testing.T) {
	m := newTestModel()
	var files []File
	for i := range 5 {
		files = append(files, listFile(fmt.Sprintf("f%d", i), time.Duration(i+1)*time.Hour, ""))
	}
	m.list.setFiles(files, listNow)
	m.list.setView(viewPicker, listNow)
	m.list.shownN = 2
	m.list.toEnd(listNow)
	updated, _ := m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	m = asModel(t, updated)
	// a page up from f4, not back to the top
	if f, _ := m.list.current(listNow); f.Name != "f2" {
		t.Errorf("cursor on %q after h, want f2", f.Name)
	}
}

func TestUpdate_HelpOverlay(t *testing.T) {
	for _, closeKey := range []tea.KeyPressMsg{
		{Code: '?', Text: "?"}, {Code: tea.KeyEscape}, {Code: 'q', Text: "q"},
	} {
		m := newTestModel()
		updated, _ := m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
		m = asModel(t, updated)
		if !m.helpOpen {
			t.Fatal("? did not open the key list")
		}
		// the keys go to the key list, not the view under it
		updated, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
		m = asModel(t, updated)
		if m.list.view != viewGroup {
			t.Error("v changed the view under the key list")
		}
		updated, cmd := m.Update(closeKey)
		m = asModel(t, updated)
		if m.helpOpen || cmd != nil {
			t.Errorf("%s: open %v, cmd %v; want closed, no quit", closeKey.String(), m.helpOpen, cmd != nil)
		}
	}
}

func TestUpdate_ScopeStatusClears(t *testing.T) {
	m := newTestModel()
	m.list.cwd = filepath.FromSlash("/home/user")
	m.list.setFiles([]File{listFile("a", time.Hour, "")}, listNow)
	updated, _ := m.Update(tea.KeyPressMsg{Code: '.', Text: "."})
	m = asModel(t, updated)
	if m.list.scoped || m.status == "" {
		t.Fatalf("after .: scoped %v, status %q; want false and a status", m.list.scoped, m.status)
	}
	first := m.statusSeq
	updated, _ = m.Update(tea.KeyPressMsg{Code: '.', Text: "."})
	m = asModel(t, updated)
	// the first status's timer does not clear the second
	updated, _ = m.Update(statusClearMsg{seq: first})
	if m = asModel(t, updated); m.status == "" {
		t.Error("an older timer cleared the status")
	}
	updated, _ = m.Update(statusClearMsg{seq: m.statusSeq})
	if m = asModel(t, updated); m.status != "" {
		t.Errorf("status %q after its time, want none", m.status)
	}
}

func TestUpdate_CtrlCQuitsOverMenus(t *testing.T) {
	for name, open := range map[string]func(*Model){
		"help": func(m *Model) { m.helpOpen = true },
		"sort": func(m *Model) { m.sortMenu = true },
	} {
		m := newTestModel()
		open(&m)
		updated, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		if asModel(t, updated).state.current != Quitting || cmd == nil {
			t.Errorf("%s: ctrl+c did not quit", name)
		}
	}
}

// space selects the file under the cursor and moves down; on a selected
// file it drops it, and it never opens the detail view
func TestUpdate_ListView_SpaceSelects(t *testing.T) {
	withNow(t)
	m := newTestModel()
	a, b := listFile("a", time.Hour, ""), listFile("b", 2*time.Hour, "")
	m.list.setFiles([]File{a, b}, listNow)
	space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}

	updated, cmd := m.Update(space)
	m = asModel(t, updated)
	if !m.selection.Contains(a) {
		t.Fatal("space did not select the file under the cursor")
	}
	if f, _ := m.list.current(listNow); f != b {
		t.Errorf("cursor on %v, want b", f.Name)
	}
	if cmd != nil {
		if _, ok := cmd().(ShowDetailMsg); ok {
			t.Error("space opened the detail view")
		}
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = asModel(t, updated)
	updated, _ = m.Update(space)
	m = asModel(t, updated)
	if m.selection.Contains(a) {
		t.Error("space did not drop the selected file")
	}
	if m.state.current != ListView {
		t.Errorf("view = %v, want list view", m.state.current)
	}
}

// tab and shift+tab no longer select; tab is kept for completing the filter
func TestUpdate_ListView_TabDoesNothing(t *testing.T) {
	withNow(t)
	m := newTestModel()
	a, b := listFile("a", time.Hour, ""), listFile("b", 2*time.Hour, "")
	m.list.setFiles([]File{a, b}, listNow)
	m.selection.Add(b)

	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyTab}, {Code: tea.KeyTab, Mod: tea.ModShift}} {
		updated, _ := m.Update(k)
		m = asModel(t, updated)
	}
	if m.selection.Contains(a) || !m.selection.Contains(b) {
		t.Errorf("selection = %v, want only b", m.selection.items)
	}
	if f, _ := m.list.current(listNow); f != a {
		t.Errorf("cursor on %v, want a", f.Name)
	}
}

// In the picker, space is typed into the filter, which takes several words
func TestUpdate_Picker_SpaceIsTyped(t *testing.T) {
	withNow(t)
	m := newTestModel()
	m.list.setFiles([]File{listFile("a b", time.Hour, "")}, listNow)
	m.list.setView(viewPicker, listNow)
	m.list.filtering = true
	m.list.filter.Focus()
	for _, k := range []tea.KeyPressMsg{{Code: 'a', Text: "a"}, {Code: tea.KeySpace, Text: " "}, {Code: 'b', Text: "b"}} {
		updated, _ := m.Update(k)
		m = asModel(t, updated)
	}
	if got := m.list.filter.Value(); got != "a b" {
		t.Errorf("filter = %q, want %q", got, "a b")
	}
	if len(m.selection.items) != 0 {
		t.Errorf("selection = %v, want none", m.selection.items)
	}
}

// A file the delete confirmation asks about stays in the list while it is
// open, even when its size, coming in then, leaves it out of the filter:
// the confirmation deletes it, so it must be seen
func TestConfirm_KeepsFilesTheFilterDrops(t *testing.T) {
	withNow(t)
	m := newTestModel()
	dir := listFile("dir", time.Hour, "")
	dir.IsDir = true
	big := listFile("big", 2*time.Hour, "")
	m.sizes[big.TrashPath] = 4096
	m.list.sizeOf = m.knownSize
	m.list.setFiles([]File{dir, big}, listNow)
	m.list.filter.SetValue("size:>1k")
	if !m.list.matches(dir) {
		t.Fatal("a directory not sized yet is dropped by size:")
	}

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	m = asModel(t, updated)
	if !m.state.Confirming() {
		t.Fatal("D did not open the confirmation")
	}
	m.sizes[dir.TrashPath] = 10 // its size comes in: too small for size:>1k
	if !m.list.matches(dir) {
		t.Error("the file the confirmation asks about left the list")
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = asModel(t, updated)
	if m.list.matches(dir) {
		t.Error("the filter does not drop the file once the confirmation is closed")
	}
}

// tab completes the key, then goes round the values of from:
func TestUpdate_Filter_TabCompletes(t *testing.T) {
	withNow(t)
	m := newTestModel()
	// paths in the OS's own form, as the trash has them
	p := filepath.FromSlash
	m.list.home = p("/home/user")
	a := listFile("a", time.Hour, "")
	a.OriginalPath = p("/home/user/src/a")
	b := listFile("b", 2*time.Hour, "")
	b.OriginalPath = p("/home/user/src/b")
	c := listFile("c", 3*time.Hour, "")
	c.OriginalPath = p("/tmp/c")
	m.list.setFiles([]File{a, b, c}, listNow)
	m.list.filtering = true
	m.list.filter.Focus()
	m.list.filter.SetValue("fr")
	m.list.filter.CursorEnd()

	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	for _, want := range []string{"from:", "from:~" + p("/src"), "from:" + p("/tmp"), "from:~" + p("/src")} {
		updated, _ := m.Update(tab)
		m = asModel(t, updated)
		if got := m.list.filter.Value(); got != want {
			t.Fatalf("filter = %q, want %q", got, want)
		}
	}
	if got := m.list.ghost(); got != " (1/2)" {
		t.Errorf("ghost = %q, want %q", got, " (1/2)")
	}
}
