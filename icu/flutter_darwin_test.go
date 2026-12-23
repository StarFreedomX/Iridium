//go:build darwin

package icu

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHasFlutter(t *testing.T) {
	contents := filepath.Join(t.TempDir(), "A.app", "Contents")
	exe := filepath.Join(contents, "MacOS", "A")
	if hasFlutter(exe) {
		t.Error("an app without the engine")
	}
	if err := os.MkdirAll(filepath.Join(contents, "Frameworks", "FlutterMacOS.framework"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !hasFlutter(exe) {
		t.Error("an app with the engine")
	}
	if flutterApp(int32(os.Getpid())) {
		t.Error("this test")
	}
}

// Flutter tells a held modifier by the bit of its left key alone.
func TestModifierFlagsNameTheLeftKey(t *testing.T) {
	for m, want := range map[Modifier]uint64{ModMeta: 0x100008, ModShift: 0x20002, ModAlt: 0x80020, ModCtrl: 0x40001} {
		if got := modifierFlags([]Modifier{m}); got != want {
			t.Errorf("%v: %#x, want %#x", m, got, want)
		}
	}
}
