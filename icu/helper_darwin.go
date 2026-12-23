package icu

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// helperExe is this program, for a helper process with panels of its own (_pointer, _vdisplay).
// Of one inside an app bundle it is a copy outside it: a helper registers with LaunchServices, and
// from the bundle, by a link to it as well, it counts as the app running, so opening the app
// brought the helper to the front and no window came.
func helperExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	if !strings.Contains(exe, ".app/Contents/MacOS/") {
		return exe, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return copyOutside(exe, filepath.Join(cache, "iridium", "icu"))
}

// copyOutside is a copy of exe in dir, made again when exe has changed (an update). On APFS it is
// a clone, which takes no room.
func copyOutside(exe, dir string) (string, error) {
	fi, err := os.Stat(exe)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, filepath.Base(exe))
	if d, err := os.Stat(dst); err == nil && d.Size() == fi.Size() && d.ModTime().Equal(fi.ModTime()) {
		return dst, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, "new-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	made := filepath.Join(tmp, filepath.Base(exe))
	if unix.Clonefile(exe, made, 0) != nil {
		if err := copyFile(exe, made); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(made, 0o755); err != nil {
		return "", err
	}
	if err := os.Chtimes(made, fi.ModTime(), fi.ModTime()); err != nil {
		return "", err
	}
	return dst, os.Rename(made, dst)
}
