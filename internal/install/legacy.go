package install

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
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
