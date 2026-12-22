//go:build !windows

package xdg

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func TestIsOnSameDevice(t *testing.T) {
	dir := t.TempDir()

	fileA := filepath.Join(dir, "a.txt")
	fileB := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(fileA, []byte("a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("b"), 0644); err != nil {
		t.Fatal(err)
	}

	same, err := isOnSameDevice(fileA, fileB)
	if err != nil {
		t.Fatalf("isOnSameDevice() error = %v", err)
	}
	if !same {
		t.Error("files in same tmpdir should be on same device")
	}
}

func TestIsOnSameDevice_NonExistent(t *testing.T) {
	_, err := isOnSameDevice("/nonexistent/path1", "/nonexistent/path2")
	if err == nil {
		t.Error("expected error for non-existent paths")
	}
}

func TestIsOnSameDevice_WithSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.txt")
	link := filepath.Join(dir, "link.txt")

	if err := os.WriteFile(real, []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	same, err := isOnSameDevice(real, link)
	if err != nil {
		t.Fatalf("isOnSameDevice() error = %v", err)
	}
	if !same {
		t.Error("symlink and target should be on same device")
	}
}

// The link itself is what is moved to the trash, so where its target is, or
// whether it exists, makes no difference (#245)
func TestIsOnSameDevice_SymlinkItself(t *testing.T) {
	dir := t.TempDir()
	otherDevice := deviceOtherThan(t, dir)

	for name, target := range map[string]string{
		"broken":                 "nonexistent",
		"target on other device": otherDevice,
	} {
		t.Run(name, func(t *testing.T) {
			if target == "" {
				t.Skip("no path on another device")
			}
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			same, err := isOnSameDevice(link, dir)
			if err != nil {
				t.Fatalf("isOnSameDevice() error = %v", err)
			}
			if !same {
				t.Error("symlink should be on the device of its directory")
			}
		})
	}
}

func TestIsOnSameDevice_RootIsSymlink(t *testing.T) {
	dir := t.TempDir()
	otherDevice := deviceOtherThan(t, dir)
	if otherDevice == "" {
		t.Skip("no path on another device")
	}
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, nil, 0644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "root")
	if err := os.Symlink(otherDevice, root); err != nil {
		t.Fatal(err)
	}
	same, err := isOnSameDevice(file, root)
	if err != nil {
		t.Fatalf("isOnSameDevice() error = %v", err)
	}
	if same {
		t.Error("a root that is a symlink should be compared by its target")
	}
}

// deviceOtherThan returns a path on another device than dir, or "" when
// there is none
func deviceOtherThan(t *testing.T, dir string) string {
	t.Helper()
	const dev = "/dev"
	same, err := isOnSameDevice(dev, dir)
	if err != nil || same {
		return ""
	}
	return dev
}

func TestIsValidExternalTrash_NotExists(t *testing.T) {
	if isValidExternalTrash("/nonexistent/path") {
		t.Error("non-existent path should not be valid")
	}
}

func TestIsValidExternalTrash_RegularFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notadir")
	if err := os.WriteFile(file, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	if isValidExternalTrash(file) {
		t.Error("regular file should not be valid external trash")
	}
}

func TestIsValidExternalTrash_ValidDir(t *testing.T) {
	dir := t.TempDir()
	trashDir := filepath.Join(dir, ".Trash-1000")
	if err := os.MkdirAll(filepath.Join(trashDir, "files"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(trashDir, "info"), 0700); err != nil {
		t.Fatal(err)
	}

	if !isValidExternalTrash(trashDir) {
		t.Error("properly structured trash dir should be valid")
	}
}

func TestIsValidExternalTrash_Symlink(t *testing.T) {
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	if err := os.MkdirAll(filepath.Join(realDir, "files"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(realDir, "info"), 0700); err != nil {
		t.Fatal(err)
	}

	linkDir := filepath.Join(dir, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}

	if isValidExternalTrash(linkDir) {
		t.Error("symlink should not be valid external trash")
	}
}

func TestEnsureTrashDir(t *testing.T) {
	dir := t.TempDir()
	trashDir := filepath.Join(dir, "newtrash")

	if err := ensureTrashDir(trashDir); err != nil {
		t.Fatalf("ensureTrashDir() error = %v", err)
	}

	for _, sub := range []string{"files", "info"} {
		subPath := filepath.Join(trashDir, sub)
		fi, err := os.Stat(subPath)
		if err != nil {
			t.Errorf("subdirectory %q not created: %v", sub, err)
			continue
		}
		if !fi.IsDir() {
			t.Errorf("%q is not a directory", sub)
		}
		if fi.Mode().Perm() != 0700 {
			t.Errorf("%q permissions = %o, want 0700", sub, fi.Mode().Perm())
		}
	}
}

func TestGetMountPoints(t *testing.T) {
	points, err := getMountPoints()
	if err != nil {
		t.Fatalf("getMountPoints() error = %v", err)
	}
	if len(points) == 0 {
		t.Error("getMountPoints() returned empty list")
	}

	// Root should always be present
	var hasRoot bool
	if slices.Contains(points, "/") {
		hasRoot = true
	}
	if !hasRoot {
		t.Error("mount points should include /")
	}
}

// makeTrashDir makes dir with files/ and info/ in it.
func makeTrashDir(t *testing.T, dir string) {
	t.Helper()
	for _, sub := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

// makeSharedTrash makes $topdir/.Trash, sticky or not, and returns it.
func makeSharedTrash(t *testing.T, topdir string, sticky bool) string {
	t.Helper()
	dir := filepath.Join(topdir, ".Trash")
	if err := os.MkdirAll(dir, 0777); err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0777)
	if sticky {
		mode |= os.ModeSticky
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode()&os.ModeSticky != 0; got != sticky {
		t.Skipf("cannot set the sticky bit to %v here", sticky)
	}
	return dir
}

// The spec: $topdir/.Trash must have the sticky bit set, or it is not used.
func TestIsValidExternalTrash_SharedTrashStickyBit(t *testing.T) {
	top := t.TempDir()
	if dir := makeSharedTrash(t, top, true); !isValidExternalTrash(dir) {
		t.Error(".Trash with the sticky bit should be valid")
	}
	top = t.TempDir()
	if dir := makeSharedTrash(t, top, false); isValidExternalTrash(dir) {
		t.Error(".Trash without the sticky bit should not be valid")
	}
}

// scanExternalTrashes asks isValidExternalTrash about $topdir/.Trash/$uid,
// and the spec says that one is not used unless $topdir/.Trash is a sticky,
// non-symlink directory (the user falls back to $topdir/.Trash-$uid).
func TestIsValidExternalTrash_UidDirUnderNonStickyTrash(t *testing.T) {
	top := t.TempDir()
	shared := makeSharedTrash(t, top, false)
	uidDir := filepath.Join(shared, strconv.Itoa(os.Getuid()))
	makeTrashDir(t, uidDir)

	if isValidExternalTrash(uidDir) {
		t.Error("$topdir/.Trash/$uid under a non-sticky .Trash should not be valid")
	}
}

func TestIsValidExternalTrash_UidDirUnderSymlinkedTrash(t *testing.T) {
	top := t.TempDir()
	elsewhere := makeSharedTrash(t, t.TempDir(), true)
	if err := os.Symlink(elsewhere, filepath.Join(top, ".Trash")); err != nil {
		t.Fatal(err)
	}
	uidDir := filepath.Join(top, ".Trash", strconv.Itoa(os.Getuid()))
	makeTrashDir(t, uidDir)

	if isValidExternalTrash(uidDir) {
		t.Error("$topdir/.Trash/$uid through a symlinked .Trash should not be valid")
	}
}

// The $uid directory under a proper sticky .Trash is valid.
func TestIsValidExternalTrash_UidDirUnderStickyTrash(t *testing.T) {
	shared := makeSharedTrash(t, t.TempDir(), true)
	uidDir := filepath.Join(shared, strconv.Itoa(os.Getuid()))
	makeTrashDir(t, uidDir)
	if !isValidExternalTrash(uidDir) {
		t.Error("$topdir/.Trash/$uid under a sticky .Trash should be valid")
	}
}

// .Trash-$uid needs no sticky bit; it belongs to one user.
func TestIsValidExternalTrash_UserTrashWithoutSticky(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".Trash-"+strconv.Itoa(os.Getuid()))
	makeTrashDir(t, dir)
	fi, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSticky != 0 {
		t.Fatal("test dir unexpectedly sticky")
	}
	if !isValidExternalTrash(dir) {
		t.Error(".Trash-$uid without the sticky bit should be valid")
	}
}

// A trash made by another tool with looser modes on files/ and info/ is
// still used, so what is in it stays listable and restorable.
func TestIsValidExternalTrash_LooseSubdirModes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".Trash-"+strconv.Itoa(os.Getuid()))
	makeTrashDir(t, dir)
	for _, sub := range []string{"files", "info"} {
		if err := os.Chmod(filepath.Join(dir, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if !isValidExternalTrash(dir) {
		t.Error("trash with 0755 subdirectories should still be valid")
	}
}

// A trash whose files/ and info/ cannot be looked at cannot take files.
func TestIsValidExternalTrash_UnsearchableTrash(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root is never denied permission")
	}
	dir := filepath.Join(t.TempDir(), ".Trash-"+strconv.Itoa(os.Getuid()))
	makeTrashDir(t, dir)
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })

	if isValidExternalTrash(dir) {
		t.Error("trash whose subdirectories cannot be stat'ed should not be valid")
	}
}

// An existing directory is used as it is; one that is not a directory of
// the user is refused rather than followed
func TestEnsureTrashDir_Existing(t *testing.T) {
	dir := t.TempDir()

	t.Run("existing trash", func(t *testing.T) {
		trashDir := filepath.Join(dir, "trash")
		if err := os.MkdirAll(filepath.Join(trashDir, "files"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := ensureTrashDir(trashDir); err != nil {
			t.Fatalf("ensureTrashDir() error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(trashDir, "info")); err != nil {
			t.Errorf("info not created: %v", err)
		}
	})

	t.Run("symlink", func(t *testing.T) {
		target := t.TempDir()
		link := filepath.Join(dir, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if err := ensureTrashDir(link); err == nil {
			t.Error("ensureTrashDir() on a symlink succeeded, want an error")
		}
		if _, err := os.Stat(filepath.Join(target, "files")); !os.IsNotExist(err) {
			t.Errorf("files was created through the symlink: %v", err)
		}
	})

	t.Run("file", func(t *testing.T) {
		file := filepath.Join(dir, "file")
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := ensureTrashDir(file); err == nil {
			t.Error("ensureTrashDir() on a file succeeded, want an error")
		}
	})

	t.Run("symlinked files", func(t *testing.T) {
		trashDir := filepath.Join(dir, "trash2")
		if err := os.Mkdir(trashDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), filepath.Join(trashDir, "files")); err != nil {
			t.Fatal(err)
		}
		if err := ensureTrashDir(trashDir); err == nil {
			t.Error("ensureTrashDir() with files as a symlink succeeded, want an error")
		}
	})
}

func TestTopdirOf(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "sub")
	subx := filepath.Join(root, "subx")
	for _, d := range []string{sub, subx} {
		if err := os.Mkdir(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(sub, link); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		path   string
		mounts []string
		want   string
	}{
		{"in the mount", filepath.Join(root, "f"), []string{root}, root},
		{"the longest mount", filepath.Join(sub, "f"), []string{root, sub}, sub},
		{"not a mount sharing a prefix", filepath.Join(subx, "f"), []string{root, sub}, root},
		{"through a symlinked parent", filepath.Join(link, "f"), []string{root, sub}, sub},
		{"no mount", filepath.Join(root, "f"), nil, ""},
		{"another mount only", filepath.Join(root, "f"), []string{sub}, ""},
		{"missing parent", filepath.Join(root, "missing", "f"), []string{root}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := topdirOf(tt.path, tt.mounts); got != tt.want {
				t.Errorf("topdirOf(%q, %v) = %q, want %q", tt.path, tt.mounts, got, tt.want)
			}
		})
	}
}
