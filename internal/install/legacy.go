package install

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// sameWinPath compares two Windows paths case-insensitively across slash styles.
func sameWinPath(a, b string) bool {
	norm := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return ""
		}
		return path.Clean(strings.ReplaceAll(s, `\`, "/"))
	}
	na, nb := norm(a), norm(b)
	return na != "" && strings.EqualFold(na, nb)
}

// retargetLegacyLinks updates every .lnk in dirs whose target still points at legacyExe so it
// points at dst instead, regardless of whether legacyExe still exists on disk.
func retargetLegacyLinks(
	dirs []string,
	legacyExe, dst string,
	readTarget func(string) (string, error),
	updateTarget func(file, dst string) error,
) error {
	if legacyExe == "" || dst == "" || sameWinPath(legacyExe, dst) {
		return nil
	}
	var errs []error
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".lnk") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			target, err := readTarget(full)
			if err != nil || !sameWinPath(target, legacyExe) {
				continue
			}
			if err := updateTarget(full, dst); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// retireLegacyBinary moves legacyExe aside after ensuring and verifying that the scheduled task no
// longer points at it, then cleans legacy CLI entries (ir.cmd and PATH). Any task migration or
// verification failure (including a missing task read while the service file still exists) leaves
// legacyExe untouched; when legacyExe is already gone, legacy CLI entries are still cleaned.
func retireLegacyBinary(
	legacyExe, dst string,
	hasService func() bool,
	ensureTask func(dst string) error,
	taskTarget func() (string, error),
	removeSide func(legacyDir string),
) error {
	if legacyExe == "" || dst == "" || sameWinPath(legacyExe, dst) {
		return nil
	}
	fi, err := os.Stat(legacyExe)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !fi.IsDir() {
		if err := ensureTask(dst); err != nil {
			return err
		}
		cur, err := taskTarget()
		if err != nil {
			return err
		}
		if cur != "" && sameWinPath(cur, legacyExe) {
			return fmt.Errorf("scheduled task still points to %s", legacyExe)
		}
		if cur == "" && hasService() {
			return fmt.Errorf("service file exists but scheduled task for %s could not be read", legacyExe)
		}
		parked := legacyExe + ".old." + strconv.FormatInt(time.Now().UnixNano(), 10)
		if err := os.Rename(legacyExe, parked); err != nil {
			return err
		}
		_ = os.Remove(parked)
	}
	removeSide(filepath.Dir(legacyExe))
	return nil
}
