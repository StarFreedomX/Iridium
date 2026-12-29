package install

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// COM object methods used below, in IShellLinkW and IPersistFile vtable order.
type shellLink struct {
	query, addRef, release                                            uintptr
	getPath, getIDList, setIDList, getDescription, setDescription     uintptr
	getDir, setDir, getArgs, setArgs, getHotkey, setHotkey            uintptr
	getShow, setShow, getIcon, setIcon, setRelative, resolve, setPath uintptr
}

type persistFile struct {
	query, addRef, release, getClass, dirty, load, save uintptr
}

func hr(result uintptr) error {
	if int32(result) < 0 {
		return fmt.Errorf("shortcut: HRESULT %#x", uint32(result))
	}
	return nil
}

func withShellLink(fn func(l **shellLink, self uintptr, f **persistFile) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return err
	}
	defer windows.CoUninitialize()
	cls, _ := windows.GUIDFromString("{00021401-0000-0000-C000-000000000046}")
	iid, _ := windows.GUIDFromString("{000214F9-0000-0000-C000-000000000046}")
	persist, _ := windows.GUIDFromString("{0000010B-0000-0000-C000-000000000046}")
	var l **shellLink
	r, _, _ := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance").Call(
		uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&l)))
	if err := hr(r); err != nil {
		return err
	}
	self := uintptr(unsafe.Pointer(l))
	defer syscall.SyscallN((*l).release, self)
	var f **persistFile
	r, _, _ = syscall.SyscallN((*l).query, self, uintptr(unsafe.Pointer(&persist)), uintptr(unsafe.Pointer(&f)))
	if err := hr(r); err != nil {
		return err
	}
	defer syscall.SyscallN((*f).release, uintptr(unsafe.Pointer(f)))
	return fn(l, self, f)
}

func loadShortcut(f **persistFile, file string) error {
	path, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	r, _, _ := syscall.SyscallN((*f).load, uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(path)), 0)
	return hr(r)
}

func saveShortcut(f **persistFile, file string) error {
	path, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	r, _, _ := syscall.SyscallN((*f).save, uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(path)), 1)
	return hr(r)
}

// shortcut saves a shortcut that opens Iridium normally, with its own icon and description.
func shortcut(file, dst string) error {
	return withShellLink(func(l **shellLink, self uintptr, f **persistFile) error {
		for _, v := range []struct {
			fn uintptr
			s  string
		}{{(*l).setPath, dst}, {(*l).setDir, filepath.Dir(dst)}, {(*l).setIcon, dst}, {(*l).setDescription, "Iridium"}} {
			p, err := windows.UTF16PtrFromString(v.s)
			if err != nil {
				return err
			}
			r, _, _ := syscall.SyscallN(v.fn, self, uintptr(unsafe.Pointer(p)), 0)
			if err := hr(r); err != nil {
				return err
			}
		}
		r, _, _ := syscall.SyscallN((*l).setShow, self, windows.SW_SHOWNORMAL)
		if err := hr(r); err != nil {
			return err
		}
		return saveShortcut(f, file)
	})
}

// readShortcutTarget reads a .lnk file's target path without requiring the target file to exist.
func readShortcutTarget(file string) (string, error) {
	var target string
	err := withShellLink(func(l **shellLink, self uintptr, f **persistFile) error {
		if err := loadShortcut(f, file); err != nil {
			return err
		}
		buf := make([]uint16, windows.MAX_PATH*4)
		for _, flags := range []uintptr{0, 4} { // 0: stored path, 4: SLGP_RAWPATH
			r, _, _ := syscall.SyscallN((*l).getPath, self, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, flags)
			if err := hr(r); err != nil {
				return err
			}
			if s := windows.UTF16ToString(buf); s != "" {
				target = s
				return nil
			}
		}
		return nil
	})
	return target, err
}

// retargetShortcut updates an existing .lnk in place to point at dst while preserving arguments,
// taskbar metadata, and any custom icon that does not point at legacyExe.
func retargetShortcut(file, legacyExe, dst string) error {
	return withShellLink(func(l **shellLink, self uintptr, f **persistFile) error {
		if err := loadShortcut(f, file); err != nil {
			return err
		}
		iconBuf := make([]uint16, windows.MAX_PATH*4)
		var iconIdx int32
		iconPath := ""
		if r, _, _ := syscall.SyscallN((*l).getIcon, self, uintptr(unsafe.Pointer(&iconBuf[0])), uintptr(len(iconBuf)), uintptr(unsafe.Pointer(&iconIdx))); hr(r) == nil {
			iconPath = windows.UTF16ToString(iconBuf)
		}
		updates := []struct {
			fn uintptr
			s  string
		}{{(*l).setPath, dst}, {(*l).setDir, filepath.Dir(dst)}}
		if iconPath != "" && sameWinPath(iconPath, legacyExe) {
			updates = append(updates, struct {
				fn uintptr
				s  string
			}{(*l).setIcon, dst})
		}
		for _, v := range updates {
			p, err := windows.UTF16PtrFromString(v.s)
			if err != nil {
				return err
			}
			r, _, _ := syscall.SyscallN(v.fn, self, uintptr(unsafe.Pointer(p)), 0)
			if err := hr(r); err != nil {
				return err
			}
		}
		return saveShortcut(f, file)
	})
}
