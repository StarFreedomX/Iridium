package install

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRetargetLegacyLinks(t *testing.T) {
	desktop := filepath.Join(t.TempDir(), "Desktop")
	taskbar := filepath.Join(t.TempDir(), "TaskBar")
	for _, dir := range []string{desktop, taskbar} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	desktopLegacy := filepath.Join(desktop, "Iridium.lnk")
	desktopOther := filepath.Join(desktop, "Other.lnk")
	taskbarLegacy := filepath.Join(taskbar, "Iridium.LNK")
	taskbarCurrent := filepath.Join(taskbar, "IridiumNew.lnk")
	for _, f := range []string{desktopLegacy, desktopOther, taskbarLegacy, taskbarCurrent} {
		if err := os.WriteFile(f, []byte("lnk"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	legacyExe := `C:\Users\otae\AppData\Local\Iridium\iridium.exe`
	dst := `C:\Users\otae\AppData\Local\Programs\Iridium\iridium.exe`
	targets := map[string]string{
		desktopLegacy:  `c:\users\otae\appdata\local\iridium\iridium.exe`,
		desktopOther:   `C:\Program Files\Other\other.exe`,
		taskbarLegacy:  legacyExe,
		taskbarCurrent: dst,
	}
	var updated []string
	// legacyExe does not exist on disk: shortcuts must still be retargeted.
	err := retargetLegacyLinks(
		[]string{desktop, taskbar, filepath.Join(t.TempDir(), "missing")},
		legacyExe,
		dst,
		func(file string) (string, error) { return targets[file], nil },
		func(file, to string) error {
			targets[file] = to
			updated = append(updated, file)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("retargetLegacyLinks: %v", err)
	}
	if len(updated) != 2 || targets[desktopLegacy] != dst || targets[taskbarLegacy] != dst {
		t.Fatalf("updated=%v targets=%v", updated, targets)
	}
	if targets[desktopOther] != `C:\Program Files\Other\other.exe` {
		t.Fatalf("unrelated shortcut modified: %q", targets[desktopOther])
	}

	// Same path is a no-op.
	updated = nil
	if err := retargetLegacyLinks([]string{desktop}, legacyExe, legacyExe,
		func(file string) (string, error) { return legacyExe, nil },
		func(file, to string) error { updated = append(updated, file); return nil },
	); err != nil || len(updated) != 0 {
		t.Fatalf("same path modified links: err=%v updated=%v", err, updated)
	}
}

func TestRetireLegacyBinary(t *testing.T) {
	dir := t.TempDir()
	legacyDir := filepath.Join(dir, "Iridium")
	progDir := filepath.Join(dir, "Programs", "Iridium")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyExe := filepath.Join(legacyDir, "iridium.exe")
	dst := filepath.Join(progDir, "iridium.exe")
	reset := func() {
		if err := os.WriteFile(legacyExe, []byte("old-exe"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustExist := func(caseName string) {
		t.Helper()
		if _, err := os.Stat(legacyExe); err != nil {
			t.Fatalf("%s: legacy exe should remain untouched: %v", caseName, err)
		}
	}
	noOpSide := func(string) {}
	yesSvc := func() bool { return true }
	noSvc := func() bool { return false }
	okTask := func(string) error { return nil }

	// Legacy exe already absent: still cleans stale ir.cmd and PATH without touching Task Scheduler.
	var cleanedDir string
	taskChecked := false
	if err := retireLegacyBinary(legacyExe, dst, yesSvc,
		func(string) error { taskChecked = true; return nil },
		func() (string, error) { taskChecked = true; return "", nil },
		func(d string) { cleanedDir = d },
	); err != nil {
		t.Fatalf("missing legacy exe: %v", err)
	}
	if cleanedDir != legacyDir || taskChecked {
		t.Fatalf("missing legacy exe: cleanedDir=%q taskChecked=%v", cleanedDir, taskChecked)
	}

	// Task unreadable (empty target, e.g. schtasks exit 1) while service file exists: leave legacy exe untouched.
	reset()
	sideCalled := false
	if err := retireLegacyBinary(legacyExe, dst, yesSvc, okTask,
		func() (string, error) { return "", nil },
		func(string) { sideCalled = true },
	); err == nil {
		t.Fatal("expected error when service file exists but task target is empty")
	}
	mustExist("service file exists without readable task")
	if sideCalled {
		t.Fatal("removeSide called when task check failed")
	}

	// Task update error, query error, or task still pointing at legacy exe: leave legacy exe untouched.
	for name, tc := range map[string]struct {
		ensure func(string) error
		target func() (string, error)
	}{
		"ensureTask error":  {func(string) error { return os.ErrPermission }, func() (string, error) { return dst, nil }},
		"taskTarget error":  {okTask, func() (string, error) { return "", os.ErrPermission }},
		"task still legacy": {okTask, func() (string, error) { return legacyExe, nil }},
	} {
		reset()
		if err := retireLegacyBinary(legacyExe, dst, yesSvc, tc.ensure, tc.target, noOpSide); err == nil {
			t.Fatalf("%s: expected error", name)
		}
		mustExist(name)
	}

	// Verified task pointing at dst retires legacy exe and cleans side entries.
	reset()
	cleanedDir = ""
	if err := retireLegacyBinary(legacyExe, dst, yesSvc, okTask,
		func() (string, error) { return dst, nil },
		func(d string) { cleanedDir = d },
	); err != nil {
		t.Fatalf("retire with updated task: %v", err)
	}
	if _, err := os.Stat(legacyExe); !os.IsNotExist(err) {
		t.Fatalf("legacy exe still exists after retirement: %v", err)
	}
	if cleanedDir != legacyDir {
		t.Fatalf("cleanedDir = %q, want %q", cleanedDir, legacyDir)
	}

	// No service file and no task also retires legacy exe cleanly.
	reset()
	if err := retireLegacyBinary(legacyExe, dst, noSvc, okTask,
		func() (string, error) { return "", nil },
		noOpSide,
	); err != nil {
		t.Fatalf("retire without service: %v", err)
	}
	if _, err := os.Stat(legacyExe); !os.IsNotExist(err) {
		t.Fatalf("legacy exe still exists without service: %v", err)
	}
}
