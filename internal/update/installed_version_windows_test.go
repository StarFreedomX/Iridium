//go:build windows

package update

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestWriteInstalledVersionWindows(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "iridium.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}

	called := false
	was := openInnoUninstallKey
	openInnoUninstallKey = func() (registry.Key, error) {
		called = true
		return 0, registry.ErrNotExist
	}
	t.Cleanup(func() { openInnoUninstallKey = was })

	// Unmanaged installs must not touch the Inno Setup uninstall key.
	if err := writeInstalledVersion(exe, "v0.3.2"); err != nil || called {
		t.Fatalf("unmanaged install touched registry: called=%v err=%v", called, err)
	}

	// Managed installs without a matching registry key report a clear error.
	if err := os.WriteFile(filepath.Join(dir, ".iridium-setup"), []byte("scope=user\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeInstalledVersion(exe, ""); err != nil || called {
		t.Fatalf("empty version touched registry: called=%v err=%v", called, err)
	}
	if err := writeInstalledVersion(exe, "v0.3.2"); err == nil || !called {
		t.Fatalf("expected missing registry key error: called=%v err=%v", called, err)
	}
}
