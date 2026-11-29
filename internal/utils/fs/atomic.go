package fs

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	cp "github.com/otiai10/copy"
)

// Create creates a new file with O_EXCL flag to ensure atomic creation.
// Returns error if the file already exists.
func Create(path string, perm os.FileMode) (*os.File, error) {
	// O_EXCL ensures the file doesn't exist and creates it atomically
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
}

// ErrSourceRemains is returned by Move when src was copied to dst but could
// not be removed afterwards. dst holds all of the data, and src may still
// hold part of it.
var ErrSourceRemains = errors.New("source remains after copy")

// Move moves a file or directory from src to dst.
// If rename(2) fails and fallbackCopy is true, it falls back to copy and
// delete, which also moves src across devices.
func Move(src, dst string, fallbackCopy bool) error {
	// Ensure the destination directory exists
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	// Try rename(2) first
	if err := os.Rename(src, dst); err != nil {
		if !fallbackCopy {
			return fmt.Errorf("failed to move file: %w", err)
		}

		// Fallback to copy and delete
		if err := copyTo(src, dst); err != nil {
			return fmt.Errorf("failed to copy file: %w", err)
		}

		// If copy succeeds, remove the original. RemoveAll can fail after
		// removing part of a directory, so the copy is kept: it is the only
		// complete one
		if err := os.RemoveAll(src); err != nil {
			return fmt.Errorf("%w: %w", ErrSourceRemains, err)
		}
	}

	return nil
}

// copyTo copies src to dst for Move. When dst does not exist yet, the copy
// is made in a temporary directory next to dst and renamed into place, so
// that a copy that fails partway, as when the disk fills up, leaves nothing
// behind. An existing dst is copied onto as before, a directory getting the
// contents of src merged into it, and what was copied before a failure
// stays, since dst holds data of its own that cannot be told apart.
func copyTo(src, dst string) error {
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		return cp.Copy(src, dst)
	}

	tmp, err := os.MkdirTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".gomi-")
	if err != nil {
		return err
	}
	defer removeCopy(tmp)

	staged := filepath.Join(tmp, filepath.Base(dst))
	if err := cp.Copy(src, staged); err != nil {
		return err
	}
	return os.Rename(staged, dst)
}

// removeCopy removes the temporary directory of copyTo with what was
// copied into it. The copy gives directories the mode of the source, and a
// read-only one keeps its entries from being removed, so the directories
// are made writable first. They are all copies made by copyTo, never the
// source.
func removeCopy(tmp string) {
	_ = filepath.WalkDir(tmp, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0700)
		}
		return nil
	})
	if err := os.RemoveAll(tmp); err != nil {
		slog.Warn("failed to remove a partial copy", "path", tmp, "error", err)
	}
}

// CreateWithBackup creates a new file while preserving the old one as a backup.
// The backup will have the same name as the original with ".backup" appended.
// Returns:
// - temporary file for writing
// - cleanup function to remove temporary file
// - commit function to save changes and create backup
// - error if any
func CreateWithBackup(path string) (*os.File, func(), func() error, error) {
	// Create temporary file
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create temporary file: %w", err)
	}

	// Cleanup removes the temporary file
	cleanup := func() {
		name := temp.Name()
		_ = temp.Close()
		_ = os.Remove(name)
	}

	// Commit saves changes and creates backup
	commit := func() error {
		name := temp.Name()
		if err := temp.Close(); err != nil {
			return fmt.Errorf("failed to close temporary file: %w", err)
		}

		// If original file exists, make a backup
		if _, err := os.Stat(path); err == nil {
			backupPath := path + ".backup"
			if err := os.Rename(path, backupPath); err != nil {
				return fmt.Errorf("failed to create backup: %w", err)
			}
		}

		// Move temporary file to final location
		if err := os.Rename(name, path); err != nil {
			return fmt.Errorf("failed to move temporary file: %w", err)
		}

		return nil
	}

	return temp, cleanup, commit, nil
}
