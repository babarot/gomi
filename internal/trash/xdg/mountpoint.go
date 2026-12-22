//go:build !windows

package xdg

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/moby/sys/mountinfo"

	"github.com/babarot/gomi/internal/trash"
)

// Unix/Linux implementation of XDG trash handling

// Skip file systems that can't have trash directories
var skipFSTypes = map[string]bool{
	"proc":        true,
	"sysfs":       true,
	"devtmpfs":    true,
	"devpts":      true,
	"tmpfs":       true,
	"cgroup":      true,
	"cgroup2":     true,
	"pstore":      true,
	"securityfs":  true,
	"debugfs":     true,
	"configfs":    true,
	"fusectl":     true,
	"bpf":         true,
	"nsfs":        true,
	"efivarfs":    true,
	"hugetlbfs":   true,
	"mqueue":      true,
	"binfmt_misc": true,
}

// getMountPoints returns a list of valid mount points that can contain trash directories
func getMountPoints() ([]string, error) {
	// Get all mount points
	mounts, err := mountinfo.GetMounts(func(info *mountinfo.Info) (skip, stop bool) {
		// Skip known unsuitable filesystems
		if skipFSTypes[info.FSType] {
			slog.Debug("skipping filesystem", "type", info.FSType, "mountpoint", info.Mountpoint)
			return true, false
		} else {
			slog.Debug("checking filesystem", "type", info.FSType, "mountpoint", info.Mountpoint)
		}

		// Skip read-only filesystems
		if slices.Contains(strings.Split(info.Options, ","), "ro") {
			slog.Debug("skipping read-only filesystem", "mountpoint", info.Mountpoint)
			return true, false
		}

		return false, false
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get mount info: %w", err)
	}

	// Convert to simple path list, ensuring uniqueness
	seen := make(map[string]bool)
	var points []string

	for _, m := range mounts {
		if !seen[m.Mountpoint] && m.Mountpoint != "" {
			points = append(points, m.Mountpoint)
			seen[m.Mountpoint] = true
			slog.Debug("found mount point", "mountpoint", m.Mountpoint, "fstype", m.FSType)
		}
	}

	// Always ensure root filesystem is included
	if !seen["/"] {
		points = append(points, "/")
		slog.Debug("added root filesystem")
	}

	return points, nil
}

// isOnSameDevice checks if the file at path is on the device of root, a
// trash directory or a mount point. When path is a symlink, the link itself
// is compared, since that is what is moved: its target may be missing or on
// another device. A root that is a symlink stands for its target.
func isOnSameDevice(path, root string) (bool, error) {
	real1, err := resolveParent(path)
	if err != nil {
		return false, fmt.Errorf("failed to resolve path %s: %w", path, err)
	}
	slog.Debug("resolved parent", "from", path, "to", real1)

	real2, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false, fmt.Errorf("failed to resolve path %s: %w", root, err)
	}
	slog.Debug("resolved symlink", "from", root, "to", real2)

	info1, err := os.Lstat(real1)
	if err != nil {
		return false, fmt.Errorf("failed to stat %s: %w", real1, err)
	}

	info2, err := os.Stat(real2)
	if err != nil {
		return false, fmt.Errorf("failed to stat %s: %w", real2, err)
	}

	stat1, ok1 := info1.Sys().(*syscall.Stat_t)
	stat2, ok2 := info2.Sys().(*syscall.Stat_t)

	if !ok1 || !ok2 {
		return false, trash.NewStorageError("check-device", "", fmt.Errorf("failed to get device information"))
	}

	slog.Debug("device comparison",
		"path1", real1, "dev1", stat1.Dev,
		"path2", real2, "dev2", stat2.Dev)

	sameDevice := stat1.Dev == stat2.Dev
	slog.Debug("device comparison result", "sameDevice", sameDevice)

	return sameDevice, nil
}

// isValidExternalTrash checks if a directory is a valid trash directory according to the XDG spec
func isValidExternalTrash(path string) bool {
	// $topdir/.Trash/$uid is used only under a $topdir/.Trash that is a
	// directory, not a symbolic link, and has the sticky bit set
	if parent := filepath.Dir(path); filepath.Base(parent) == ".Trash" {
		if !isValidSharedTrash(parent) {
			slog.Debug("external trash directory not valid", "reason", "invalid .Trash", "path", path)
			return false
		}
	}

	info, err := os.Lstat(path)
	if err != nil {
		slog.Debug("no trash directory", "path", path)
		return false
	}

	// Must be a directory
	if !info.IsDir() {
		slog.Debug("not a directory", "path", path)
		return false
	}

	// Must not be a symbolic link
	if info.Mode()&os.ModeSymlink != 0 {
		slog.Debug("is a symbolic link", "path", path)
		return false
	}

	// If it's a .Trash directory (not .Trash-$uid), check sticky bit
	if filepath.Base(path) == ".Trash" {
		if info.Mode()&os.ModeSticky == 0 {
			slog.Debug("missing sticky bit", "path", path)
			slog.Debug("external trash directory not valid", "reason", "missing sticky bit", "path", path)
			return false
		}
	}

	// All internal directories must be mode 0700
	for _, subdir := range []string{"files", "info"} {
		subdirPath := filepath.Join(path, subdir)
		info, err := os.Stat(subdirPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			slog.Debug("failed to stat subdirectory",
				"path", subdirPath,
				"error", err)
			return false
		}

		if info.Mode().Perm() != 0700 {
			slog.Warn("incorrect permissions on trash subdirectory",
				"path", subdirPath,
				"mode", info.Mode().Perm(),
				"expected", 0700,
				"actual", info.Mode().Perm())
		}
	}
	slog.Debug("external trash directory is valid", "path", path)

	return true
}

// isValidSharedTrash reports whether $topdir/.Trash at path may hold the
// trash directories of users: the spec requires it to be a directory, not
// a symbolic link, with the sticky bit set
func isValidSharedTrash(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		slog.Debug("no shared trash directory", "path", path)
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		slog.Debug("is a symbolic link", "path", path)
		return false
	}
	if !info.IsDir() {
		slog.Debug("not a directory", "path", path)
		return false
	}
	if info.Mode()&os.ModeSticky == 0 {
		slog.Debug("missing sticky bit", "path", path)
		return false
	}
	return true
}

// ensureTrashDir makes path a trash directory of the user, with files and
// info in it, creating what is missing with mode 0700. A path that exists
// already is used only if it is a directory, not a symbolic link, owned by
// the user, so that files are never put where someone else could read
// them.
func ensureTrashDir(path string) error {
	for _, dir := range []string{path, filepath.Join(path, "files"), filepath.Join(path, "info")} {
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("failed to create trash directory: %w", err)
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return fmt.Errorf("failed to check trash directory: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("trash directory %s is not a directory", dir)
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || int(st.Uid) != os.Getuid() {
			return fmt.Errorf("trash directory %s is not owned by the user", dir)
		}
	}
	slog.Debug("trash directory ready", "path", path)
	return nil
}

// topdirOf returns the mount point among mounts that holds path, the
// $topdir of the XDG trash spec, or "" when none of them does. It is the
// longest of mounts containing the parent of path with its symlinks
// resolved, and must be on the device of that parent: when the mount that
// holds path was left out of mounts (a tmpfs, a read-only one), the
// shorter one found is another file system.
func topdirOf(path string, mounts []string) string {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return ""
	}
	var topdir string
	for _, m := range mounts {
		if m == dir || m == "/" || strings.HasPrefix(dir, m+string(filepath.Separator)) {
			if len(m) > len(topdir) {
				topdir = m
			}
		}
	}
	if topdir == "" {
		return ""
	}
	if same, err := isOnSameDevice(dir, topdir); err != nil || !same {
		slog.Debug("mount point is on another device", "path", path, "mountpoint", topdir)
		return ""
	}
	return topdir
}
