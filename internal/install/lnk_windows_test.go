//go:build windows

package install

import (
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func makeTestShortcut(t *testing.T, file, target, args, icon string, iconIdx int32) {
	t.Helper()
	err := withShellLink(func(l **shellLink, self uintptr, f **persistFile) error {
		for _, v := range []struct {
			fn uintptr
			s  string
		}{{(*l).setPath, target}, {(*l).setDir, filepath.Dir(target)}, {(*l).setArgs, args}} {
			p, err := windows.UTF16PtrFromString(v.s)
			if err != nil {
				return err
			}
			if r, _, _ := syscall.SyscallN(v.fn, self, uintptr(unsafe.Pointer(p))); hr(r) != nil {
				return hr(r)
			}
		}
		if icon != "" {
			p, err := windows.UTF16PtrFromString(icon)
			if err != nil {
				return err
			}
			if r, _, _ := syscall.SyscallN((*l).setIcon, self, uintptr(unsafe.Pointer(p)), uintptr(iconIdx)); hr(r) != nil {
				return hr(r)
			}
		}
		return saveShortcut(f, file)
	})
	if err != nil {
		t.Fatalf("makeTestShortcut(%s): %v", file, err)
	}
}

func readTestShortcut(t *testing.T, file string) (target, args, icon string, iconIdx int32) {
	t.Helper()
	var err error
	target, err = readShortcutTarget(file)
	if err != nil {
		t.Fatalf("readShortcutTarget(%s): %v", file, err)
	}
	err = withShellLink(func(l **shellLink, self uintptr, f **persistFile) error {
		if err := loadShortcut(f, file); err != nil {
			return err
		}
		argBuf := make([]uint16, windows.MAX_PATH*4)
		if r, _, _ := syscall.SyscallN((*l).getArgs, self, uintptr(unsafe.Pointer(&argBuf[0])), uintptr(len(argBuf))); hr(r) != nil {
			return hr(r)
		}
		args = windows.UTF16ToString(argBuf)
		iconBuf := make([]uint16, windows.MAX_PATH*4)
		if r, _, _ := syscall.SyscallN((*l).getIcon, self, uintptr(unsafe.Pointer(&iconBuf[0])), uintptr(len(iconBuf)), uintptr(unsafe.Pointer(&iconIdx))); hr(r) != nil {
			return hr(r)
		}
		icon = windows.UTF16ToString(iconBuf)
		return nil
	})
	if err != nil {
		t.Fatalf("readTestShortcut(%s): %v", file, err)
	}
	return target, args, icon, iconIdx
}

func TestWindowsShortcutRetarget(t *testing.T) {
	dir := t.TempDir()
	legacyExe := filepath.Join(dir, "legacy", "iridium.exe") // intentionally absent on disk
	dst := filepath.Join(dir, "Programs", "Iridium", "iridium.exe")

	// Case 1: icon pointed at legacyExe -> target & icon updated, args preserved.
	lnkLegacyIcon := filepath.Join(dir, "legacy-icon.lnk")
	makeTestShortcut(t, lnkLegacyIcon, legacyExe, "--probe-arg", legacyExe, 0)
	if err := retargetShortcut(lnkLegacyIcon, legacyExe, dst); err != nil {
		t.Fatalf("retargetShortcut(legacy-icon): %v", err)
	}
	target, args, icon, iconIdx := readTestShortcut(t, lnkLegacyIcon)
	t.Logf("legacy-icon after retarget: target=%q args=%q icon=%q idx=%d", target, args, icon, iconIdx)
	if !sameWinPath(target, dst) || args != "--probe-arg" || !sameWinPath(icon, dst) || iconIdx != 0 {
		t.Fatalf("legacy-icon mismatch: target=%q args=%q icon=%q idx=%d", target, args, icon, iconIdx)
	}

	// Case 2: user chose a custom icon -> target updated, args & custom icon preserved.
	lnkCustomIcon := filepath.Join(dir, "custom-icon.lnk")
	customIcon := `C:\Windows\System32\shell32.dll`
	makeTestShortcut(t, lnkCustomIcon, legacyExe, "--custom-arg", customIcon, 3)
	if err := retargetShortcut(lnkCustomIcon, legacyExe, dst); err != nil {
		t.Fatalf("retargetShortcut(custom-icon): %v", err)
	}
	target, args, icon, iconIdx = readTestShortcut(t, lnkCustomIcon)
	t.Logf("custom-icon after retarget: target=%q args=%q icon=%q idx=%d", target, args, icon, iconIdx)
	if !sameWinPath(target, dst) || args != "--custom-arg" || !sameWinPath(icon, customIcon) || iconIdx != 3 {
		t.Fatalf("custom-icon mismatch: target=%q args=%q icon=%q idx=%d", target, args, icon, iconIdx)
	}
}
