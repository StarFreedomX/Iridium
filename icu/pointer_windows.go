//go:build windows

package icu

import (
	"image"
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procUpdateLayeredWindow      = user32.NewProc("UpdateLayeredWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procShowWindow               = user32.NewProc("ShowWindow")
	procPeekMessageW             = user32.NewProc("PeekMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procSetWindowDisplayAffinity = user32.NewProc("SetWindowDisplayAffinity")
	procGetDpiForSystem          = user32.NewProc("GetDpiForSystem")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procWindowFromPoint          = user32.NewProc("WindowFromPoint")
)

// How long the pointer stays after its last move: through the pause while a
// model looks at the result.
const (
	pointerStay     = 15 * time.Second
	pointerFade     = 250 * time.Millisecond
	pointerPressMin = 140 * time.Millisecond
	pointerPressed  = 0.82
)

type pointerMove struct {
	p       FloatPoint
	pressed bool
	target  uintptr
}

var pointerWin struct {
	once  sync.Once
	moves chan pointerMove
}

// showPointer moves the virtual pointer and tracks its bound target HWND so
// moving the real cursor near it opens an X-Ray peephole. Never blocks.
func showPointer(p FloatPoint, pressed bool, target uintptr) {
	w := &pointerWin
	w.once.Do(func() {
		w.moves = make(chan pointerMove, 64)
		go runPointerWindow(w.moves)
	})
	select {
	case w.moves <- pointerMove{p: p, pressed: pressed, target: target}:
	default:
	}
}

func isWinTargetOccludedAt(target uintptr, px, py int32) bool {
	if target == 0 {
		return false
	}
	if v, _, _ := procIsWindowVisible.Call(target); v == 0 {
		return false
	}
	if ic, _, _ := procIsIconic.Call(target); ic != 0 {
		return false
	}
	var wr winRect
	procGetWindowRect.Call(target, uintptr(unsafe.Pointer(&wr)))
	if px < wr.Left || py < wr.Top || px >= wr.Right || py >= wr.Bottom {
		return false
	}
	packedPt := uintptr(uint32(px)) | uintptr(uint32(py))<<32
	hit, _, _ := procWindowFromPoint.Call(packedPt)
	if hit == 0 {
		return false
	}
	topRoot, _, _ := procGetAncestor.Call(hit, 2) // GA_ROOT
	if topRoot == 0 {
		topRoot = hit
	}
	return topRoot != target
}

// runPointerWindow owns one click-through layered window above every other
// window: it takes no click, no focus, no taskbar button, stays out of
// screenshots via WDA_EXCLUDEFROMCAPTURE, and expands a radially feathered
// peephole revealing an occluded target HWND when the real cursor approaches.
func runPointerWindow(moves <-chan pointerMove) {
	runtime.LockOSThread()
	if procSetThreadDpiAwarenessContext.Find() == nil {
		procSetThreadDpiAwarenessContext.Call(dpiPerMonitorAware)
	}
	scale := 1.0
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d > 0 {
			scale = float64(d) / 96
		}
	}

	canvasPx := max(64, int(math.Round(peepholeCanvasSizePt*scale)))
	halfPx := canvasPx / 2
	arrowPx := max(16, int(math.Round(pointerSizePt*scale)))
	pressedPx := max(14, int(math.Round(float64(arrowPx)*pointerPressed)))
	normalArt := renderPointerImage(arrowPx)
	pressedArt := renderPointerImage(pressedPx)

	bmi := bitmapInfo{Size: 40, Width: int32(canvasPx), Height: -int32(canvasPx), Planes: 1, BitCount: 32}
	var bitsPtr unsafe.Pointer
	canvasBmp, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if canvasBmp == 0 || bitsPtr == nil {
		return
	}
	dstBGRA := unsafe.Slice((*byte)(bitsPtr), canvasPx*canvasPx*4)
	srcBGRA := make([]byte, canvasPx*canvasPx*4)

	class, _ := windows.UTF16PtrFromString("IridiumICUPointer")
	wc := struct {
		Size, Style                uint32
		WndProc                    uintptr
		ClsExtra, WndExtra         int32
		Instance, Icon, Cursor, Bg uintptr
		MenuName, ClassName        *uint16
		IconSm                     uintptr
	}{WndProc: windows.NewCallback(func(h, msg, w, l uintptr) uintptr {
		r, _, _ := procDefWindowProcW.Call(h, msg, w, l)
		return r
	}), ClassName: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	const ex = 0x00080000 | 0x00000020 | 0x00000008 | 0x00000080 | 0x08000000 // LAYERED, TRANSPARENT, TOPMOST, TOOLWINDOW, NOACTIVATE
	hwnd, _, _ := procCreateWindowExW.Call(ex, uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, uintptr(canvasPx), uintptr(canvasPx), 0, 0, 0, 0)
	if hwnd == 0 {
		return
	}
	procSetWindowDisplayAffinity.Call(hwnd, 0x11) // WDA_EXCLUDEFROMCAPTURE
	screen, _, _ := procGetDC.Call(0)
	mem, _, _ := procCreateCompatibleDC.Call(screen)

	var (
		at            [2]int32
		curPx         [2]int32
		curTarget     uintptr
		visible, down bool
		occluded      bool
		hasCrop       bool
		dirtyHole     [4]int
		dirtyArrow    [4]int
		curRadiusPt   float64
		shownRadiusPt float64
		lastOccCheck  time.Time
		lastCapAt     time.Time
		downAt, last  time.Time
		prevTick      = time.Now()
		alpha         = byte(255)
	)

	paint := func() {
		clearBGRABox(dstBGRA, canvasPx, dirtyHole[0], dirtyHole[1], dirtyHole[2], dirtyHole[3])
		clearBGRABox(dstBGRA, canvasPx, dirtyArrow[0], dirtyArrow[1], dirtyArrow[2], dirtyArrow[3])
		dirtyHole = [4]int{}

		if curRadiusPt >= 1.0 && hasCrop {
			c := float64(halfPx)
			x0, y0, x1, y1 := compositePeepholeBGRA(dstBGRA, srcBGRA, canvasPx, c, c, curRadiusPt*scale, scale, 1.0)
			dirtyHole = [4]int{x0, y0, x1, y1}
		}

		isDown := down || time.Since(downAt) < pointerPressMin
		art := normalArt
		k := 1.0
		if isDown {
			art = pressedArt
			k = pointerPressed
		}
		ox := halfPx - int(math.Round(pointerHotX*scale*k))
		oy := halfPx - int(math.Round(pointerHotY*scale*k))
		overlayRGBAOntoBGRA(dstBGRA, canvasPx, art, ox, oy, 1.0)
		ab := art.Bounds()
		dirtyArrow = [4]int{ox, oy, ox + ab.Dx(), oy + ab.Dy()}

		old, _, _ := procSelectObject.Call(mem, canvasBmp)
		size := [2]int32{int32(canvasPx), int32(canvasPx)}
		src := [2]int32{}
		blend := uint32(0) | uint32(alpha)<<16 | 1<<24 // AC_SRC_OVER, alpha, AC_SRC_ALPHA
		procUpdateLayeredWindow.Call(hwnd, screen, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)), mem, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
		procSelectObject.Call(mem, old)
		shownRadiusPt = curRadiusPt
	}

	captureTargetCrop := func() bool {
		if curTarget == 0 {
			return false
		}
		img, vis, err := captureHWNDPrintWindow(windows.HWND(curTarget))
		if err != nil || img == nil {
			return false
		}
		rgbaToPremulBGRA(srcBGRA, canvasPx, img, int(vis.Left)-int(at[0]), int(vis.Top)-int(at[1]))
		hasCrop = true
		lastCapAt = time.Now()
		return true
	}

	// Ensure image import is referenced cleanly alongside captureHWNDPrintWindow.
	var _ *image.RGBA

	var msg [48]byte
	tick := time.NewTicker(16 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case m := <-moves:
			px, py := int32(math.Round(m.p.X)), int32(math.Round(m.p.Y))
			if px != curPx[0] || py != curPx[1] || m.target != curTarget {
				hasCrop = false
				lastOccCheck = time.Time{}
			}
			curPx = [2]int32{px, py}
			curTarget = m.target
			at = [2]int32{px - int32(halfPx), py - int32(halfPx)}
			if m.pressed && !down {
				downAt = time.Now()
			}
			down, alpha, last = m.pressed, 255, time.Now()
			if curRadiusPt >= 1.0 {
				captureTargetCrop()
			}
			paint()
			if !visible {
				procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|0x0010|0x0040) // HWND_TOPMOST; NOSIZE, NOMOVE, NOACTIVATE, SHOWWINDOW
				visible = true
			}
		case now := <-tick.C:
			dt := now.Sub(prevTick).Seconds()
			prevTick = now
			for {
				if r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 1); r == 0 {
					break
				}
				procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
				procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg[0])))
			}
			if !visible {
				continue
			}

			needPaint := false
			if curTarget != 0 {
				var cur [2]int32
				if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur[0]))); r != 0 {
					distPt := math.Hypot(float64(cur[0]-curPx[0]), float64(cur[1]-curPx[1])) / scale
					if distPt < peepholeOuterDistPt+24 || curRadiusPt > 0 {
						if now.Sub(lastOccCheck) >= 150*time.Millisecond {
							occluded = isWinTargetOccludedAt(curTarget, curPx[0], curPx[1])
							lastOccCheck = now
						}
						targetR := peepholeTargetRadius(distPt, occluded)
						curRadiusPt = peepholeStepRadius(curRadiusPt, targetR, dt)
						if curRadiusPt >= 1.0 {
							if !hasCrop || now.Sub(lastCapAt) >= 40*time.Millisecond {
								if captureTargetCrop() {
									needPaint = true
								}
							}
							if math.Abs(curRadiusPt-shownRadiusPt) >= 0.25 {
								needPaint = true
							}
						} else if shownRadiusPt > 0 {
							hasCrop = false
							needPaint = true
						}
					}
				}
			}

			age := now.Sub(last)
			switch {
			case age >= pointerStay+pointerFade:
				curRadiusPt, shownRadiusPt, hasCrop = 0, 0, false
				procShowWindow.Call(hwnd, 0)
				visible = false
				continue
			case age > pointerStay:
				alpha = byte(255 * (1 - float64(age-pointerStay)/float64(pointerFade)))
				needPaint = true
			case !down && now.Sub(downAt) < pointerPressMin+20*time.Millisecond:
				needPaint = true
			}
			if needPaint {
				paint()
			}
		}
	}
}
