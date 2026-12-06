// Package trash provides the core functionality for trash management
package trash

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// StorageType represents the type of trash storage
type StorageType int

const (
	// StorageTypeXDG represents XDG-compliant trash storage
	StorageTypeXDG StorageType = iota

	// StorageTypeLegacy represents legacy (.gomi) trash storage
	StorageTypeLegacy
)

func (t StorageType) String() string {
	switch t {
	case StorageTypeXDG:
		return "xdg"
	case StorageTypeLegacy:
		return "legacy"
	default:
		return "unknown"
	}
}

// StorageLocation represents where the trash storage is located
type StorageLocation int

const (
	// LocationHome indicates home directory storage
	LocationHome StorageLocation = iota

	// LocationExternal indicates external device storage
	LocationExternal
)

// StorageInfo provides information about a trash storage
type StorageInfo struct {
	// Location indicates whether this is a home or external storage
	Location StorageLocation

	// Trashes is the root directory of this storage (e.g., ~/.local/share/Trash)
	Trashes []string

	// Available indicates whether this storage is currently available
	// (e.g., external storage might become unavailable)
	Available bool

	// Type indicates the storage implementation type
	Type StorageType
}

// File represents a file in trash
type File struct {
	// Name is the original base name of the file
	Name string

	// OriginalPath is the absolute path where the file was located
	OriginalPath string

	// TrashPath is the absolute path where the file is stored in trash
	TrashPath string

	// DeletedAt is when the file was moved to trash
	DeletedAt time.Time

	// RunID identifies the gomi run that moved the file to trash, so the
	// files removed together share it. Empty when the trash did not record
	// one
	RunID string

	// Size is the size of the file in bytes
	Size int64

	// SizeKnown reports whether Size is the total size of the contents. For
	// a directory, what stat reports is not, so it starts unknown
	SizeKnown bool

	// FilterSize is the size the size filter judges the file by, when
	// FilterSizeKnown; else Measure, when set, measures it. The XDG trash
	// sets them for a directory, which it judges by its disk usage; the
	// others leave them, and the filter goes by Size
	FilterSize      int64
	FilterSizeKnown bool
	Measure         func() (int64, error)

	// IsDir indicates if this is a directory
	IsDir bool

	// Missing is set when the storage could not find the file at TrashPath
	// as it listed it: it is gone, or could not be looked at. The legacy
	// storage lists such entries of its history, so that pruning by age
	// still removes them; the browser leaves them out. It is what was seen
	// then: a file not Missing may be gone since.
	Missing bool

	// FileMode is the original mode of the file
	FileMode fs.FileMode

	// MountRoot is the root path of the mount point containing this trash
	// This is used to resolve relative paths in .trashinfo files
	MountRoot string
}

func (f *File) GetName() string {
	return f.Name
}

func (f *File) GetPath() string {
	return f.TrashPath
}

func (f *File) GetDeletedAt() time.Time {
	return f.DeletedAt
}

func (f *File) GetSize() int64 {
	return f.Size
}

// SetSize records the total size of the contents, as the size filter
// computes it
func (f *File) SetSize(n int64) {
	f.Size = n
	f.SizeKnown = true
}

// MeasuredSize returns the size the size filter judges the file by, which
// it measures once when needed. ok is false when the file has no such
// size, and the filter is to go by its contents
func (f *File) MeasuredSize() (size int64, ok bool, err error) {
	if f.FilterSizeKnown {
		return f.FilterSize, true, nil
	}
	if f.Measure == nil {
		return 0, false, nil
	}
	n, err := f.Measure()
	if err != nil {
		return 0, true, err
	}
	f.FilterSize, f.FilterSizeKnown = n, true
	return n, true, nil
}

// RequiresAdmin returns true if administrator privileges are required
// to restore or remove this file
func (f *File) RequiresAdmin() bool {
	info, err := os.Stat(f.TrashPath)
	if err != nil {
		return false
	}
	return info.Mode().Perm()&0200 == 0
}

// GetOriginalPath returns the absolute original path of the file
// It handles both absolute and relative paths from .trashinfo files
func (f *File) GetOriginalPath() string {
	// If original path is already absolute, return as is
	if filepath.IsAbs(f.OriginalPath) {
		return f.OriginalPath
	}

	// For relative paths, join with mount root
	if f.MountRoot != "" {
		return filepath.Join(f.MountRoot, f.OriginalPath)
	}

	// Fallback to original path if no mount root is available
	return f.OriginalPath
}

// GetRelativePath returns the path relative to the mount root
// This is used when saving .trashinfo files
func (f *File) GetRelativePath() string {
	if f.MountRoot == "" || !filepath.IsAbs(f.OriginalPath) {
		return f.OriginalPath
	}

	rel, err := filepath.Rel(f.MountRoot, f.OriginalPath)
	if err != nil {
		return f.OriginalPath
	}
	return rel
}

// Storage defines the interface for different trash implementations
type Storage interface {
	// Put moves the file at src path to trash
	Put(src string) error

	// Restore restores the given file from trash to its original location.
	// An error returned after the file is moved wraps ErrAfterMove, or
	// fs.ErrSourceRemains when the file was copied and its copy in the
	// trash could not be removed, so that the caller does not take the
	// file for one still in the trash.
	// If dst is specified, the file will be restored to that location instead
	Restore(file *File, dst string) error

	// Remove permanently removes the file from trash
	Remove(file *File) error

	// List returns a list of all files in trash
	List() ([]*File, error)

	// Info returns detailed information about the storage
	Info() *StorageInfo
}

// StorageConstructor is a function type for creating new Storage instances
type StorageConstructor func(Config) (Storage, error)

// IsExistLegacy checks if legacy storage exists
func IsExistLegacy() (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, fmt.Errorf("failed to get home directory: %w", err)
	}

	legacyPath := filepath.Join(home, ".gomi")
	if fi, err := os.Stat(legacyPath); err == nil && fi.IsDir() {
		return true, nil
	}

	return false, nil
}
