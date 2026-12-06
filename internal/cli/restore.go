package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/babarot/gomi/internal/state"
	"github.com/babarot/gomi/internal/trash"
	"github.com/babarot/gomi/internal/ui"
)

// Restore handles the restoration of files from trash
func (c *CLI) Restore() error {
	slog.Debug("cli.restore started")
	defer slog.Debug("cli.restore finished")

	// Show UI for file selection; it reads the trash once it has started
	opts := ui.RenderOptions{
		Config:         c.config.UI,
		DeleteEnabled:  c.config.Core.PermanentDelete.Enable,
		RestoreConfirm: c.config.Core.Restore.Confirm,
	}
	// the sizes the preview was dragged to are kept for the next launch
	if dir, err := state.DefaultDir(); err == nil {
		opts.Layout = state.Open(dir)
	}
	results, err := render(c.trash, c.loadFiles, opts)
	switch {
	case errors.Is(err, errTrashEmpty):
		fmt.Println("The trash is empty. Let's try deleting a file first")
		return nil
	case errors.Is(err, errNothingToShow):
		fmt.Println("Could not find any files to display. The trash may be empty, or all files may be filtered out")
		return nil
	case err != nil:
		return err
	}

	return c.report(results)
}

// errNotRestored is returned when a file chosen could not be restored, so
// that gomi exits with an error once it has told which
var errNotRestored = errors.New("some files were not restored")

// report tells what restoring each file did, once the UI is gone: what
// was replaced always, what was restored and skipped when restore.verbose
// is set, and on stderr what went wrong. What was put in the trash to
// make room for a file is always told, even when the file did not go
// back there.
func (c *CLI) report(results []ui.RestoreResult) error {
	failed := false
	for _, r := range results {
		name := r.File.Name
		if r.Trashed != "" && !r.Replaced() {
			fmt.Fprintf(os.Stderr, "Put %s in the trash to restore '%s' there, but '%s' did not go back there\n", r.Trashed, name, name)
		}
		switch {
		case r.Skipped:
			c.printVerbose("Skipped '%s'\n", name)
		case r.Err != nil:
			failed = true
			if errors.Is(r.Err, ui.ErrRestoreStopped) {
				fmt.Fprintf(os.Stderr, "'%s' was not restored (stopped)\n", name)
				break
			}
			fmt.Fprintf(os.Stderr, "Could not restore '%s': %v\n", name, r.Err)
		default:
			if r.Replaced() {
				fmt.Printf("Replaced %s with '%s' (the old one is in the trash)\n", r.Dst, name)
			} else {
				c.printVerbose("Restored '%s' to %s\n", name, r.Dst)
			}
			if r.Warning != nil {
				fmt.Fprintf(os.Stderr, "Restored '%s' to %s, but: %v\n", name, r.Dst, r.Warning)
			}
		}
	}
	if failed {
		return errNotRestored
	}
	return nil
}

// render shows the UI; tests replace it
var render = ui.Render

var (
	// errTrashEmpty and errNothingToShow end the UI when there is no file
	// to show; Restore tells which after the UI is gone
	errTrashEmpty    = errors.New("trash is empty")
	errNothingToShow = errors.New("no files to show")
)

// progressLister is a Trash that counts how far its listing has got
type progressLister interface {
	ListWithProgress(p *trash.Progress) ([]*trash.File, error)
}

// loadFiles lists the files the UI shows, counting into p when the trash
// can tell how far it has got
func (c *CLI) loadFiles(p *trash.Progress) ([]*trash.File, error) {
	var files []*trash.File
	var err error
	if l, ok := c.trash.(progressLister); ok {
		files, err = l.ListWithProgress(p)
	} else {
		files, err = c.trash.List()
	}
	if err != nil {
		return nil, fmt.Errorf("failed to list trash contents: %w", err)
	}
	if len(files) == 0 {
		return nil, errTrashEmpty
	}

	// Filter files based on configuration
	filtered := c.filterFiles(files)
	if len(filtered) == 0 {
		return nil, errNothingToShow
	}
	return filtered, nil
}

// filterFiles applies configured filters to the list of files
func (c *CLI) filterFiles(files []*trash.File) []*trash.File {
	var filtered []*trash.File

	for _, file := range files {
		// Skip files that don't exist anymore
		if !file.Exists() {
			slog.Debug("skipping non-existent file", "path", file.TrashPath)
			continue
		}

		// TODO: Add filters here based on configuration
		// For example: time-based filters, name patterns, etc.

		filtered = append(filtered, file)
	}

	return filtered
}

// printVerbose logs the message if verbose is true
func (c *CLI) printVerbose(msg string, args ...any) {
	if c.config.Core.Restore.Verbose {
		fmt.Printf(msg, args...)
	}
}
