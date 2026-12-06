package ui

import (
	"errors"
	"log/slog"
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
// deleted does not stop the rest; the list is what is left of the files
// the UI shows, the ones that could not be deleted among them.
func deletePermanentlyCmd(m *Model, files ...File) tea.Cmd {
	shown := m.files
	return func() tea.Msg {
		var deleted []File
		var failed []deleteFailure
		for _, file := range files {
			slog.Debug("permanently delete", "file", file.TrashPath)
			if err := m.trash.Remove(file.File); err != nil {
				slog.Error("failed to delete permanently", "file", file.TrashPath, "error", err)
				failed = append(failed, deleteFailure{file: file, err: err})
				continue
			}
			deleted = append(deleted, file)
		}
		rest := lo.Reject(shown, func(f File, _ int) bool {
			return slices.Contains(deleted, f)
		})
		return FileListLoadedMsg{files: rest, deleted: deleted, failed: failed}
	}
}
