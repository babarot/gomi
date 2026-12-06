package ui

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"sort"

	tea "charm.land/bubbletea/v2"
	"github.com/samber/lo"
)

// loadFileListCmd creates a command to load the initial file list
func loadFileListCmd(files []File) tea.Cmd {
	return func() tea.Msg {
		slog.Info("loading file list", "len(files)", len(files))

		if len(files) == 0 {
			return errorMsg{errors.New("no deleted files found")}
		}

		// Sort files by deletion time, newest first
		sort.Slice(files, func(i, j int) bool {
			return files[i].DeletedAt.After(files[j].DeletedAt)
		})

		// existence already checked by cli.filterFiles
		return FileListLoadedMsg{files: files}
	}
}

// deletePermanentlyCmd permanently deletes files. A file that cannot be
// deleted does not stop the rest. What is left in the list goes by what is
// left in the trash, not by the errors: a storage can fail after the file
// is gone, as the legacy one does when it cannot save its history.
func deletePermanentlyCmd(m *Model, files ...File) tea.Cmd {
	shown := m.files
	return func() tea.Msg {
		var deleted []File
		var failed []deleteFailure
		for _, file := range files {
			slog.Debug("permanently delete", "file", file.TrashPath)
			err := m.trash.Remove(file.File)
			if err != nil {
				slog.Error("failed to delete permanently", "file", file.TrashPath, "error", err)
				failed = append(failed, deleteFailure{file: file, err: err})
			}
			if err == nil || gone(file.TrashPath) {
				deleted = append(deleted, file)
			}
		}
		rest := lo.Reject(shown, func(f File, _ int) bool {
			return slices.Contains(deleted, f)
		})
		return FileListLoadedMsg{files: rest, deleted: deleted, tried: len(files), failed: failed}
	}
}

// gone reports whether nothing is at path any more
func gone(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}
