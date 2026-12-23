//go:build windows

package icu

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The patch shows its covered window solid at the tip and thinned out toward
// the edge, and fades out when the mouse leaves.
func TestWinPatchShowsCoveredWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if procSetThreadDpiAwarenessContext.Find() == nil {
		old, _, _ := procSetThreadDpiAwarenessContext.Call(dpiPerMonitorAware)
		defer procSetThreadDpiAwarenessContext.Call(old)
	}
	class, _ := windows.UTF16PtrFromString("IridiumICUPatchTest")
	brush, _, _ := windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush").Call(0x0000ff00) // green
	wc := struct {
		Size, Style                uint32
		WndProc                    uintptr
		ClsExtra, WndExtra         int32
		Instance, Icon, Cursor, Bg uintptr
		MenuName, ClassName        *uint16
		IconSm                     uintptr
	}{Bg: brush, ClassName: class, WndProc: windows.NewCallback(func(h, msg, w, l uintptr) uintptr {
		r, _, _ := procDefWindowProcW.Call(h, msg, w, l)
		return r
	})}
	wc.Size = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	destroy := user32.NewProc("DestroyWindow")
	window := func(x, y, w, h uintptr) uintptr {
		// NOACTIVATE, TOOLWINDOW; POPUP
		hwnd, _, _ := procCreateWindowExW.Call(wsExNoActivate|wsExToolWindow, uintptr(unsafe.Pointer(class)), 0, 0x80000000, x, y, w, h, 0, 0, 0, 0)
		procShowWindow.Call(hwnd, 4) // SW_SHOWNOACTIVATE
		return hwnd
	}
	target := window(100, 100, 600, 500)
	cover := window(80, 80, 640, 540)
	if target == 0 || cover == 0 {
		t.Skip("no desktop to make windows on")
	}
	defer destroy.Call(target)
	defer destroy.Call(cover)
	if _, ok := onScreen(target); !ok {
		t.Skip("windows are not shown on this desktop")
	}
	if !winCovered(target) {
		t.Fatal("the target is not covered")
	}

	p := newWinPatch(class, 1)
	if p == nil {
		t.Fatal("no patch")
	}
	defer destroy.Call(p.hwnd)
	defer close(p.shoot)
	screen, _, _ := procGetDC.Call(0)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	var msg [48]byte
	run := func(on bool, what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(16 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("not %s: %+v", what, p.opacity)
			}
			for {
				if r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 1); r == 0 {
					break
				}
				procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg[0])))
			}
			p.step(on, target, [2]int32{400, 350}, time.Now(), screen, mem)
		}
	}
	visible := func() bool {
		r, _, _ := procIsWindowVisible.Call(p.hwnd)
		return r != 0
	}
	pixel := func(dx int) [4]byte {
		i := (int(p.n)/2*int(p.n) + int(p.n)/2 + dx) * 4
		return [4]byte(p.bits[i:])
	}
	// A window just made is black until the compositor has its first frame.
	run(true, "shown, solid green at the tip", func() bool {
		return p.opacity.v == 1 && visible() && pixel(0) == [4]byte{0, 255, 0, 255}
	})
	if got := pixel(115); got[1] < 90 || got[1] > 165 || got[3] != got[1] {
		t.Errorf("halfway out %v, want half of it", got)
	}
	if got := pixel(169); got[3] > 1 {
		t.Errorf("at the rim %v, want nothing", got)
	}
	run(false, "gone", func() bool { return p.opacity.v == 0 && !visible() })
}
