//go:build windows

package install

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultWindowsProgramDirectory(t *testing.T) {
	local, otherExe := t.TempDir(), filepath.Join(t.TempDir(), "Downloads", "iridium.exe")
	t.Setenv("LOCALAPPDATA", local)
	wasOwn, wasInno := ownExecutable, innoInstallDir
	ownExecutable = func() (string, error) { return otherExe, nil }
	innoInstallDir = func() string { return "" }
	t.Cleanup(func() { ownExecutable, innoInstallDir = wasOwn, wasInno })

	got, err := defaultProgramDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(local, "Programs", "Iridium"); got != want {
		t.Fatalf("program dir = %q, want %q", got, want)
	}
	if HasManagedInstall() {
		t.Fatal("empty environment reported as managed")
	}
	if err := os.MkdirAll(got, 0o755); err != nil {
		t.Fatal(err)
	}
	if isManaged(got) {
		t.Fatal("empty directory reported as managed")
	}
	if err := os.WriteFile(filepath.Join(got, managedMarker), []byte("scope=user\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !isManaged(got) || !HasManagedInstall() {
		t.Fatal("managed marker not recognized")
	}

	// Custom Setup install directory (e.g. D:\Iridium) registered in HKCU wins over defaultProgramDir.
	custom := filepath.Join(t.TempDir(), "CustomIridium")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	customExe := filepath.Join(custom, exeName)
	for p, body := range map[string]string{
		filepath.Join(custom, managedMarker): "scope=user\n",
		customExe:                            "exe",
	} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	innoInstallDir = func() string { return custom }
	if dir := ProgramDir(); dir != custom {
		t.Fatalf("ProgramDir() = %q, want custom %q", dir, custom)
	}
	if p := ProgramPath(); p != customExe {
		t.Fatalf("ProgramPath() = %q, want %q", p, customExe)
	}
}

func TestPurgeUserDataKeepsOtherPrograms(t *testing.T) {
	local, roaming, temp, home := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("APPDATA", roaming)
	t.Setenv("TEMP", temp)
	t.Setenv("TMP", temp)
	t.Setenv("USERPROFILE", home)

	remove := []string{
		filepath.Join(local, "Iridium", "state", "iridium.db"),
		filepath.Join(local, "Iridium", "config.json"),
		filepath.Join(local, "Iridium", "cache", "WebView2", "Cookies"),
		filepath.Join(roaming, "Iridium", "app.json"),
		filepath.Join(local, "ir-cu", "default", "state.json"),
		filepath.Join(temp, "ir-shadow", "session", "trace.jsonl"),
	}
	keep := []string{
		filepath.Join(local, "OtherApp", "keep.txt"),
		filepath.Join(roaming, "OtherApp", "keep.txt"),
		filepath.Join(temp, "ir-shadow-other", "keep.txt"),
		filepath.Join(home, ".claude", "projects", "p", "transcript.jsonl"),
	}
	for _, p := range append(append([]string{}, remove...), keep...) {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := purgeUserData(); err != nil {
		t.Fatal(err)
	}
	for _, p := range remove {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("purge left %s: %v", p, err)
		}
	}
	for _, p := range keep {
		if data, err := os.ReadFile(p); err != nil || string(data) != "fixture" {
			t.Errorf("purge removed unrelated %s: %v", p, err)
		}
	}
}
