//go:build windows

package icu

import (
	"encoding/binary"
	"image"
	"math"
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procRegisterClassExW           = user32.NewProc("RegisterClassExW")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procUpdateLayeredWindow        = user32.NewProc("UpdateLayeredWindow")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowLongPtrW          = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procPeekMessageW               = user32.NewProc("PeekMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procSetWindowDisplayAffinity   = user32.NewProc("SetWindowDisplayAffinity")
	procGetDpiForSystem            = user32.NewProc("GetDpiForSystem")
	procGetCursorPos               = user32.NewProc("GetCursorPos")
	procGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")
	procSetCapture                 = user32.NewProc("SetCapture")
	procReleaseCapture             = user32.NewProc("ReleaseCapture")

	procDwmRegisterThumbnail         = dwmapi.NewProc("DwmRegisterThumbnail")
	procDwmUnregisterThumbnail       = dwmapi.NewProc("DwmUnregisterThumbnail")
	procDwmUpdateThumbnailProperties = dwmapi.NewProc("DwmUpdateThumbnailProperties")
	procDwmQueryThumbnailSourceSize  = dwmapi.NewProc("DwmQueryThumbnailSourceSize")
)

// How long the pointer stays after its last move: through the pause while a
// model looks at the result.
const (
	pointerStay     = 15 * time.Second
	pointerFade     = 250 * time.Millisecond
	pointerPressMin = 140 * time.Millisecond
	pointerPressed  = 0.82

	wsExTransparent = 0x20
	wsExLayered     = 0x80000
	// LAYERED, TRANSPARENT, TOPMOST, TOOLWINDOW, NOACTIVATE
	overlayExStyle = wsExLayered | wsExTransparent | 0x8 | wsExToolWindow | wsExNoActivate

	gwHwndNext = 2
	gwHwndPrev = 3

	wmMouseActivate  = 0x0021
	wmCaptureChanged = 0x0215
)

type pointerMove struct {
	p       FloatPoint
	pressed bool
	target  uintptr
}

// pointerWin is the pointer's window, shared by the actions that move it and
// the thread that owns it.
var pointerWin struct {
	once  sync.Once
	moves chan pointerMove

	mu     sync.Mutex
	hwnd   uintptr
	acting int  // actions under way
	takes  bool // the window takes the mouse
}

// showPointer moves the virtual pointer, which works in window target. It
// never blocks an action.
func showPointer(p FloatPoint, pressed bool, target uintptr) {
	w := &pointerWin
	w.once.Do(func() {
		w.moves = make(chan pointerMove, 64)
		go runPointerWindow(w.moves)
	})
	select {
	case w.moves <- pointerMove{p, pressed, target}:
	default:
	}
}

// pointerActing keeps the pointer's window out of the mouse's way until the
// returned func is called: UI Automation finds controls by what is on screen.
func pointerActing() (done func()) {
	w := &pointerWin
	w.mu.Lock()
	w.acting++
	took := w.takes
	w.takes = false
	w.mu.Unlock()
	if took {
		// Not under mu: this waits for the window's thread, which may want it.
		procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, overlayExStyle)
	}
	return sync.OnceFunc(func() {
		w.mu.Lock()
		w.acting--
		w.mu.Unlock()
	})
}

// pointerTakesMouse is for the window's own thread.
func pointerTakesMouse(take bool) {
	w := &pointerWin
	w.mu.Lock()
	defer w.mu.Unlock()
	take = take && w.acting == 0
	if w.hwnd == 0 || take == w.takes {
		return
	}
	w.takes = take
	ex := uintptr(overlayExStyle)
	if take {
		ex &^= wsExTransparent
	}
	procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, ex)
}

func newOverlayWindow(class *uint16, w, h int) uintptr {
	hwnd, _, _ := procCreateWindowExW.Call(overlayExStyle, uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, uintptr(w), uintptr(h), 0, 0, 0, 0)
	if hwnd != 0 {
		procSetWindowDisplayAffinity.Call(hwnd, 0x11) // WDA_EXCLUDEFROMCAPTURE
	}
	return hwnd
}

func raiseOverlay(hwnd uintptr) {
	procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|0x0010|0x0040) // HWND_TOPMOST; NOSIZE, NOMOVE, NOACTIVATE, SHOWWINDOW
}

// onScreen is the visible bounds of a top-level window that draws something.
func onScreen(h uintptr) (winRect, bool) {
	if v, _, _ := procIsWindowVisible.Call(h); v == 0 {
		return winRect{}, false
	}
	if v, _, _ := procIsIconic.Call(h); v != 0 {
		return winRect{}, false
	}
	var cloaked uint32
	procDwmGetWindowAttribute.Call(h, dwmCloaked, uintptr(unsafe.Pointer(&cloaked)), 4)
	r, ok := frame(windows.HWND(h))
	return r, ok && cloaked == 0 && r.w() > 0 && r.h() > 0
}

func (r winRect) overlaps(o winRect) bool {
	return r.Left < o.Right && o.Left < r.Right && r.Top < o.Bottom && o.Top < r.Bottom
}

// winCovered reports whether any window lies over part of target. The
// taskbar and overlays that let the mouse through do not count.
func winCovered(target uintptr) bool {
	r, ok := onScreen(target)
	if !ok {
		return false
	}
	h := target
	for range 500 {
		if h, _, _ = procGetWindow.Call(h, gwHwndPrev); h == 0 {
			return false
		}
		o, ok := onScreen(h)
		if !ok || !o.overlaps(r) || o.w() < 24 || o.h() < 24 {
			continue
		}
		if ex, _, _ := procGetWindowLongPtrW.Call(h, gwlExStyle); ex&wsExTransparent != 0 {
			continue
		}
		switch winClassName(windows.HWND(h)) {
		case winPointerClsName, "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
			continue
		}
		return true
	}
	return false
}

// winPeek is what is shown while the pointer is held down: the monitor's work
// area from the pointer's window down to the desktop, as thumbnails the
// desktop's compositor keeps live.
type winPeek struct {
	hwnd   uintptr
	shown  bool
	area   winRect
	stack  []thumbWindow
	thumbs []uintptr
	at     time.Time
}

type thumbWindow struct {
	hwnd uintptr
	rect winRect
}

// below lists the windows on area from target down, the lowest first.
func (p *winPeek) below(target uintptr) (area winRect, out []thumbWindow) {
	mon, _, _ := procMonitorFromWindow.Call(target, monitorNearest)
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return winRect{}, nil
	}
	if _, ok := onScreen(target); !ok {
		return winRect{}, nil
	}
	for h, n := target, 0; h != 0 && n < 500; n++ {
		if r, ok := onScreen(h); ok && r.overlaps(mi.Work) {
			out = append([]thumbWindow{{h, r}}, out...)
		}
		h, _, _ = procGetWindow.Call(h, gwHwndNext)
	}
	return mi.Work, out
}

func (p *winPeek) show(target uintptr) bool {
	if p.shown && time.Since(p.at) < peekRecheck {
		return true
	}
	p.at = time.Now()
	area, stack := p.below(target)
	if len(stack) == 0 {
		return p.shown
	}
	if p.shown && area == p.area && slices.Equal(stack, p.stack) {
		return true
	}
	old := p.thumbs
	p.thumbs = nil
	ok := false
	for _, w := range stack {
		var t uintptr
		if hr, _, _ := procDwmRegisterThumbnail.Call(p.hwnd, w.hwnd, uintptr(unsafe.Pointer(&t))); hr != 0 {
			continue
		}
		p.thumbs = append(p.thumbs, t)
		// The picture is of the visible frame or, with a window that draws its
		// own, of the whole window rectangle.
		r := w.rect
		var size [2]int32
		procDwmQueryThumbnailSourceSize.Call(t, uintptr(unsafe.Pointer(&size)))
		var full winRect
		procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&full)))
		if size != [2]int32{r.w(), r.h()} && size == [2]int32{full.w(), full.h()} {
			r = full
		}
		props := thumbnailProps(winRect{r.Left - area.Left, r.Top - area.Top, r.Right - area.Left, r.Bottom - area.Top})
		hr, _, _ := procDwmUpdateThumbnailProperties.Call(t, uintptr(unsafe.Pointer(&props)))
		ok = hr == 0 && w.hwnd == target
	}
	for _, t := range old {
		procDwmUnregisterThumbnail.Call(t)
	}
	if !ok {
		p.hide()
		return false
	}
	p.area, p.stack = area, stack
	procSetWindowPos.Call(p.hwnd, ^uintptr(0), uintptr(area.Left), uintptr(area.Top), uintptr(area.w()), uintptr(area.h()), 0x0010|0x0040) // HWND_TOPMOST; NOACTIVATE, SHOWWINDOW
	p.shown = true
	return true
}

func (p *winPeek) hide() {
	procShowWindow.Call(p.hwnd, 0)
	for _, t := range p.thumbs {
		procDwmUnregisterThumbnail.Call(t)
	}
	p.thumbs, p.stack, p.shown = nil, nil, false
}

// winPatch is the picture around the pointer's tip while the mouse is on it.
// The compositor's thumbnails have no soft edge, so it is drawn from pictures
// of the window, taken by a thread of its own: a busy app answers late.
type winPatch struct {
	hwnd uintptr
	n    int32 // its side
	bmp  uintptr
	bits []byte
	mask *image.Alpha

	shoot  chan uintptr
	shots  chan winShot
	busy   bool
	shotAt time.Time

	target  uintptr
	at      [2]int32
	drawn   bool // bits hold target's picture at at
	shown   bool
	opacity fader
}

type winShot struct {
	target uintptr
	img    *image.RGBA // nil: none could be taken
	at     winRect
}

func newWinPatch(class *uint16, scale float64) *winPatch {
	n := int(math.Round(2 * patchRadiusPt * scale))
	p := &winPatch{n: int32(n), mask: patchMask(n), shoot: make(chan uintptr, 1), shots: make(chan winShot, 1)}
	if p.bmp, p.bits = newDIB(n); p.bmp == 0 {
		return nil
	}
	if p.hwnd = newOverlayWindow(class, n, n); p.hwnd == 0 {
		return nil
	}
	go func() {
		runtime.LockOSThread()
		if procSetThreadDpiAwarenessContext.Find() == nil {
			procSetThreadDpiAwarenessContext.Call(dpiPerMonitorAware)
		}
		for h := range p.shoot {
			s := winShot{target: h}
			if _, ok := onScreen(h); ok {
				if img, at, err := captureHWNDPrintWindow(windows.HWND(h)); err == nil {
					s.img, s.at = img, at
				}
			}
			p.shots <- s
		}
	}()
	return p
}

// step shows target's picture around tip while on, and fades it out where it
// was when not. It reports whether the patch has just come up.
func (p *winPatch) step(on bool, target uintptr, tip [2]int32, now time.Time, screen, mem uintptr) (up bool) {
	if at := [2]int32{tip[0] - p.n/2, tip[1] - p.n/2}; on && (target != p.target || at != p.at) {
		p.hide()
		p.target, p.at, p.drawn, p.shotAt = target, at, false, time.Time{}
	}
	fresh := false
	select {
	case s := <-p.shots:
		p.busy = false
		if on && s.target == p.target && s.img != nil {
			p.draw(s)
			p.drawn, fresh = true, true
		}
	default:
	}
	if on && !p.busy && now.Sub(p.shotAt) >= 2*peekRefresh {
		p.busy, p.shotAt = true, now
		p.shoot <- target
	}
	was := p.opacity.v
	if p.opacity.step(on && p.drawn, now) == 0 {
		p.hide()
		return false
	}
	if !fresh && p.opacity.v == was {
		return false
	}
	paintLayered(p.hwnd, screen, mem, p.bmp, p.at, p.n, byte(255*p.opacity.v))
	if up = !p.shown; up {
		raiseOverlay(p.hwnd)
		p.shown = true
	}
	return up
}

// draw puts the picture, thinned out by the mask, into the patch.
func (p *winPatch) draw(s winShot) {
	clear(p.bits)
	n := int(p.n)
	off := image.Pt(int(s.at.Left-p.at[0]), int(s.at.Top-p.at[1]))
	r := s.img.Rect.Sub(s.img.Rect.Min).Add(off).Intersect(p.mask.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		from := s.img.Pix[(y-off.Y)*s.img.Stride+(r.Min.X-off.X)*4:]
		to := p.bits[(y*n+r.Min.X)*4:]
		for x, a := range p.mask.Pix[y*n+r.Min.X : y*n+r.Max.X] {
			a := uint32(a)
			px, d := from[4*x:4*x+4], to[4*x:4*x+4]
			d[0], d[1], d[2], d[3] = byte(uint32(px[2])*a/255), byte(uint32(px[1])*a/255), byte(uint32(px[0])*a/255), byte(uint32(px[3])*a/255)
		}
	}
}

func (p *winPatch) hide() {
	if p.shown {
		procShowWindow.Call(p.hwnd, 0)
	}
	p.shown, p.opacity.v = false, 0
}

// paintLayered puts an n x n premultiplied bitmap at at on the screen.
func paintLayered(hwnd, screen, mem, bmp uintptr, at [2]int32, n int32, alpha byte) {
	old, _, _ := procSelectObject.Call(mem, bmp)
	size := [2]int32{n, n}
	src := [2]int32{}
	blend := uint32(0) | uint32(alpha)<<16 | 1<<24 // AC_SRC_OVER, alpha, AC_SRC_ALPHA
	procUpdateLayeredWindow.Call(hwnd, screen, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)), mem, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	procSelectObject.Call(mem, old)
}

// newDIB is an n x n 32-bit top-down bitmap and its pixels.
func newDIB(n int) (uintptr, []byte) {
	bmi := bitmapInfo{Size: 40, Width: int32(n), Height: -int32(n), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return 0, nil
	}
	return bmp, unsafe.Slice((*byte)(bits), n*n*4)
}

// thumbnailProps is a DWM_THUMBNAIL_PROPERTIES, a packed struct, placing an
// opaque visible thumbnail at dst.
func thumbnailProps(dst winRect) (b [45]byte) {
	binary.LittleEndian.PutUint32(b[0:], 0x1|0x4|0x8) // RECTDESTINATION, OPACITY, VISIBLE
	for i, v := range []int32{dst.Left, dst.Top, dst.Right, dst.Bottom} {
		binary.LittleEndian.PutUint32(b[4+4*i:], uint32(v))
	}
	b[36] = 255
	binary.LittleEndian.PutUint32(b[37:], 1)
	return b
}

// runPointerWindow owns one layered window above every other window: it takes
// no focus, no taskbar button, stays out of screenshots, and lets the mouse
// through except where the person points at it (pointer_peek.go).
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
	n := int(math.Round(pointerSizePt * scale))
	normal, pressed := pointerBitmap(n, 1), pointerBitmap(n, pointerPressed)
	if normal == 0 || pressed == 0 {
		return
	}

	var (
		hwnd   uintptr
		target uintptr
		held   bool
		peek   winPeek
	)
	release := func() {
		if held {
			held = false
			peek.hide()
		}
	}
	class, _ := windows.UTF16PtrFromString(winPointerClsName)
	wc := struct {
		Size, Style                uint32
		WndProc                    uintptr
		ClsExtra, WndExtra         int32
		Instance, Icon, Cursor, Bg uintptr
		MenuName, ClassName        *uint16
		IconSm                     uintptr
	}{WndProc: windows.NewCallback(func(h, msg, w, l uintptr) uintptr {
		if h == hwnd {
			switch msg {
			case wmMouseActivate:
				return 3 // MA_NOACTIVATE
			case wmLButtonDown:
				if !held && peek.show(target) {
					held = true
					procSetCapture.Call(h)
					raiseOverlay(h)
				}
				return 0
			case wmLButtonUp:
				release()
				procReleaseCapture.Call()
				return 0
			case wmCaptureChanged:
				release()
				return 0
			}
		}
		r, _, _ := procDefWindowProcW.Call(h, msg, w, l)
		return r
	}), ClassName: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	peek.hwnd = newOverlayWindow(class, 64, 64)
	patch := newWinPatch(class, scale)
	hwnd = newOverlayWindow(class, n, n)
	if hwnd == 0 || peek.hwnd == 0 || patch == nil {
		return
	}
	procSetLayeredWindowAttributes.Call(peek.hwnd, 0, 255, 2) // LWA_ALPHA
	pointerWin.mu.Lock()
	pointerWin.hwnd = hwnd
	pointerWin.mu.Unlock()
	screen, _, _ := procGetDC.Call(0)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	hotX, hotY := int32(math.Round(pointerHotX*scale)), int32(math.Round(pointerHotY*scale))
	var (
		at, tip       [2]int32
		visible, down bool
		downAt, last  time.Time
		covered       bool // the pointed-at pointer's window is, as of checked
		checked       time.Time
	)
	alpha := byte(255)
	paint := func() {
		bmp := normal
		if down || time.Since(downAt) < pointerPressMin {
			bmp = pressed
		}
		paintLayered(hwnd, screen, mem, bmp, at, int32(n), alpha)
	}
	keyDown := func(vk uintptr) bool {
		s, _, _ := procGetAsyncKeyState.Call(vk)
		return s&0x8000 != 0
	}
	var msg [48]byte
	tick := time.NewTicker(16 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case m := <-moves:
			tip = [2]int32{int32(math.Round(m.p.X)), int32(math.Round(m.p.Y))}
			at = [2]int32{tip[0] - hotX, tip[1] - hotY}
			if m.target != target {
				covered, checked = false, time.Time{}
			}
			target = m.target
			if m.pressed && !down {
				downAt = time.Now()
			}
			down, alpha, last = m.pressed, 255, time.Now()
			paint()
			if !visible {
				raiseOverlay(hwnd)
				visible = true
			}
		case <-tick.C:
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
			if held {
				last = time.Now()
				// The press can end without a message to this window (a secure desktop).
				if !keyDown(1) && !keyDown(2) {
					procReleaseCapture.Call()
					release()
				} else {
					peek.show(target)
				}
			}
			if !held {
				var c [2]int32
				ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&c)))
				over := ok != 0 && target != 0 && onPointer(float64(c[0]-tip[0])/scale, float64(c[1]-tip[1])/scale)
				if !over {
					covered, checked = false, time.Time{}
				} else if time.Since(checked) >= peekRecheck {
					covered, checked = winCovered(target), time.Now()
				}
				pointerTakesMouse(over && covered)
				if over && covered {
					last = time.Now()
				}
				if patch.step(over && covered, target, tip, time.Now(), screen, mem) {
					raiseOverlay(hwnd)
				}
			}
			age := time.Since(last)
			switch {
			case age >= pointerStay+pointerFade:
				pointerTakesMouse(false)
				patch.hide()
				procShowWindow.Call(hwnd, 0)
				visible = false
			case age > pointerStay:
				alpha = byte(255 * (1 - float64(age-pointerStay)/float64(pointerFade)))
				paint()
			case !down && time.Since(downAt) < pointerPressMin+20*time.Millisecond:
				paint()
			}
		}
	}
}

// pointerBitmap is the pointer art at k of n x n pixels, its tip kept in
// place, as a premultiplied 32-bit DIB for UpdateLayeredWindow.
func pointerBitmap(n int, k float64) uintptr {
	art := renderPointerImage(int(math.Round(float64(n) * k)))
	ox := int(math.Round(pointerHotX * float64(n) / pointerSizePt * (1 - k)))
	oy := int(math.Round(pointerHotY * float64(n) / pointerSizePt * (1 - k)))
	bmp, dst := newDIB(n)
	if bmp == 0 {
		return 0
	}
	b := art.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dx, dy := x+ox, y+oy
			if dx < 0 || dy < 0 || dx >= n || dy >= n {
				continue
			}
			// The art keeps straight color; the window wants it premultiplied.
			c := art.RGBAAt(x, y)
			i := (dy*n + dx) * 4
			a := uint32(c.A)
			dst[i], dst[i+1], dst[i+2], dst[i+3] = byte(uint32(c.B)*a/255), byte(uint32(c.G)*a/255), byte(uint32(c.R)*a/255), c.A
		}
	}
	return bmp
}
