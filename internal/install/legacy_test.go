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
