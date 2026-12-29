package apppath

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWindowsCachePaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(local, "Iridium"); root != want {
		t.Fatalf("root = %q, want %q", root, want)
	}
	for _, tc := range []struct {
		name string
		got  func() (string, error)
		want string
	}{
		{"cache", Cache, filepath.Join(root, "cache")},
		{"shadow", ShadowBase, filepath.Join(root, "cache", "ir-shadow")},
	} {
		if got, err := tc.got(); err != nil || got != tc.want {
			t.Errorf("%s = %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestAdoptLegacyCaches(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	local, temp := t.TempDir(), t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("TEMP", temp)
	wasTemp, wasOwn := tempDir, ownExe
	tempDir = func() string { return temp }
	ownExe = func() (string, error) { return filepath.Join(local, "Programs", "Iridium", "iridium.exe"), nil }
	t.Cleanup(func() { tempDir, ownExe = wasTemp, wasOwn })
	root := filepath.Join(local, "Iridium")
	files := map[string]string{
		filepath.Join(local, "ir-cu", "default", "state.json"): "cu",
		filepath.Join(temp, "ir-shadow", "abc", "trace.jsonl"): "shadow",
		filepath.Join(root, "iridium.exe.old.20261229"):        "old",
		filepath.Join(root, "iridium.exe.prev"):                "prev",
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	AdoptLegacy()
	for old := range files {
		if _, err := os.Lstat(old); !os.IsNotExist(err) {
			t.Errorf("legacy file remains at %s: %v", old, err)
		}
	}
	for _, p := range []string{
		filepath.Join(root, "cache", "computer-use", "default", "state.json"),
		filepath.Join(root, "cache", "ir-shadow", "abc", "trace.jsonl"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("migrated cache missing at %s: %v", p, err)
		}
	}
}

func TestCleanLegacyBinaries(t *testing.T) {
	root := t.TempDir()
	other := filepath.Join(t.TempDir(), "Programs", "Iridium", "iridium.exe")
	write := func(names ...string) {
		for _, name := range names {
			p := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Active legacy install (iridium.exe still in root): keep .prev and .old.*.
	write("iridium.exe", "iridium.exe.prev", "iridium.exe.old.12345", "iridium.exe.old.notes", "state/iridium.db")
	cleanLegacyBinaries(root, other)
	for _, name := range []string{"iridium.exe", "iridium.exe.prev", "iridium.exe.old.12345"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("removed %s while legacy iridium.exe still exists: %v", name, err)
		}
	}

	// Migrated away (iridium.exe parked and gone): remove only .prev and numeric .old.*.
	if err := os.Remove(filepath.Join(root, "iridium.exe")); err != nil {
		t.Fatal(err)
	}
	cleanLegacyBinaries(root, filepath.Join(root, "iridium.exe.old.12345"))
	if _, err := os.Stat(filepath.Join(root, "iridium.exe.prev")); err != nil {
		t.Fatalf("cleaned while running from root: %v", err)
	}
	cleanLegacyBinaries(root, other)
	for _, gone := range []string{"iridium.exe.prev", "iridium.exe.old.12345"} {
		if _, err := os.Stat(filepath.Join(root, gone)); !os.IsNotExist(err) {
			t.Errorf("left %s after migration: %v", gone, err)
		}
	}
	for _, kept := range []string{"iridium.exe.old.notes", "state/iridium.db"} {
		if _, err := os.Stat(filepath.Join(root, kept)); err != nil {
			t.Errorf("removed unrelated %s: %v", kept, err)
		}
	}
}
