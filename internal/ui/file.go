package ui

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/babarot/gomi/internal/trash"
	"github.com/babarot/gomi/internal/utils/shell"

	"al.essio.dev/pkg/shellescape"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/dustin/go-humanize"
	"github.com/fatih/color"
	"github.com/gabriel-vasile/mimetype"
)

type File struct {
	*trash.File

	dirListCommand  string
	syntaxHighlight bool
	// colorscheme is set when the preview is read, since it depends on the
	// background of the terminal
	colorscheme string
}

func (f File) Description() string {
	return fmt.Sprintf("%s %s %s",
		relativeTime(f.DeletedAt),
		bullet,
		filepath.Dir(f.OriginalPath),
	)
}

func (f File) Title() string {
	if f.IsDir {
		return f.Name + "/"
	}
	return f.Name
}

func (f File) FilterValue() string {
	return f.Name
}

// listDir is the builtin preview of the directory at path: its entries,
// one a line, with their mode and size
func listDir(path string) (string, error) {
	// the preview is read in the background, so the directory may be
	// deleted while it is listed
	dirs, err := os.ReadDir(path)
	if err != nil {
		return "", ErrCannotPreview
	}
	lines := []string{}
	for _, dir := range dirs {
		info, err := dir.Info()
		if err != nil {
			continue
		}
		name := dir.Name()
		if info.IsDir() {
			name += "/"
		}
		lines = append(lines,
			fmt.Sprintf("%s %7s  %s",
				info.Mode().String(),
				humanize.Bytes(uint64(info.Size())),
				name,
			),
		)
	}
	return strings.Join(lines, "\n"), nil
}

// maxPreviewLines is the most lines of a text file the preview reads and
// highlights; the preview is read again for each file the cursor rests on
const maxPreviewLines = 1000

// Browse reads the preview of f for a pane whose contents are w columns
// by h rows: an image is drawn to fit them.
func (f File) Browse(w, h int) (string, error) {
	var content string

	fi, err := os.Lstat(f.TrashPath)
	if err != nil {
		slog.Debug("no such file", "file", f.TrashPath)
		return content, ErrCannotPreview
	}
	if fi.IsDir() {
		if f.dirListCommand == "" {
			slog.Debug("preview dir command is not set, fallback to builtin dir func")
			return listDir(f.TrashPath)
		}
		input := fmt.Sprintf("cd %s; %s", shellescape.Quote(f.TrashPath), f.dirListCommand)
		slog.Debug("run ls-like command", "input", input)
		out, _, err := shell.RunCommand(input)
		if err != nil {
			slog.Error("command failed", "command", input, "error", err)
			return out, err
		}
		// a command that lists nothing for a directory that is not empty
		// is taken as not working, such as eza without a path, which reads
		// the paths from stdin when it is not a terminal
		if strings.TrimSpace(out) == "" {
			if entries, err := os.ReadDir(f.TrashPath); err == nil && len(entries) > 0 {
				slog.Warn("preview dir command listed nothing, fallback to builtin dir func",
					"command", input)
				return listDir(f.TrashPath)
			}
		}
		return out, nil
	}
	mtype, err := mimetype.DetectFile(f.TrashPath)
	if err != nil {
		return content, err
	}
	if isImageFile(mtype.String()) {
		slog.Debug("file is an image, trying to preview", "mimetype", mtype.String())
		if w <= 0 || h <= 0 {
			w, h = defaultWidth, defaultHeight
		}
		return f.previewImage(f.TrashPath, w, h)
	}
	if isTextFile(mtype) {
		// ok
	} else {
		slog.Debug("cannot preview", "mimetype", mtype.String())
		return content, ErrCannotPreview
	}
	fp, err := os.Open(f.TrashPath)
	if err != nil {
		return content, ErrCannotPreview
	}
	defer fp.Close()
	var fileContent strings.Builder
	scanner := bufio.NewScanner(fp)
	for lines := 0; scanner.Scan(); lines++ {
		if lines == maxPreviewLines {
			fmt.Fprintf(&fileContent, "… (only the first %d lines are shown)\n", maxPreviewLines)
			break
		}
		fileContent.WriteString(scanner.Text() + "\n")
	}
	if err := scanner.Err(); err != nil {
		return content, err
	}
	content = fileContent.String()
	if f.syntaxHighlight {
		content, _ = f.colorize(content)
	}
	return content, nil
}

func (f File) colorize(content string) (string, error) {
	defer color.Unset()
	var l chroma.Lexer
	l = lexers.Get(f.Name)
	if l == nil {
		l = lexers.Analyse(content) //nolint:misspell // method name from chroma library
	}
	if l == nil {
		slog.Debug("highlight: fallback to default lexer")
		l = lexers.Fallback
	}
	style := styles.Get(f.colorscheme)
	switch {
	case style == nil:
		style = styles.Get("monokai")
	case style.Name == "swapoff":
		style = styles.Get("monokai")
	}
	var buf bytes.Buffer
	if err := quick.Highlight(&buf, content, l.Config().Name, "terminal16m", style.Name); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// isTextFile checks whether a file of the given MIME type is previewed as text
func isTextFile(mtype *mimetype.MIME) bool {
	return mtype.Is("text/plain") || (mtype.Parent() != nil && mtype.Parent().Is("text/plain"))
}

// isImageFile checks whether the given MIME type is an image
func isImageFile(mimeType string) bool {
	return strings.HasPrefix(mimeType, "image/")
}

// previewImage converts an image file for terminal display
func (f File) previewImage(path string, maxWidth, maxHeight int) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("failed to open image: %w", err)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return "", fmt.Errorf("failed to decode image: %w", err)
	}

	// Get the original image dimensions.
	bounds := img.Bounds()
	origWidth, origHeight := bounds.Dx(), bounds.Dy()
	slog.Debug("reading image",
		"path", path,
		"width", origWidth,
		"height", origHeight,
	)

	// the last row tells the size
	content := halfBlocks(img, maxWidth, max(1, maxHeight-1))
	return content + fmt.Sprintf("\nImage: %dx%d pixels", origWidth, origHeight), nil
}
