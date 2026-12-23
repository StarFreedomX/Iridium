//go:build darwin

package icu

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// The server need not have an AppKit event loop. Share a short-lived panel
// process across gestures. Coordinates, press state, and target window ID
// cross the pipe; the panel shows that window to a mouse on the pointer
// (pointer_peek.go).
var pointerPanel struct {
	sync.Mutex
	pipe io.WriteCloser
}

func showPointer(p FloatPoint, pressed bool, targetWID uint32) {
	c := &pointerPanel
	c.Lock()
	defer c.Unlock()
	if c.pipe == nil {
		exe, err := helperExe()
		if err != nil {
			return
		}
		args := []string{"_pointer"}
		if base := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe"); base == "iridium" || base == "ir" {
			args = append([]string{"cu"}, args...)
		}
		cmd := exec.Command(exe, args...)
		in, err := cmd.StdinPipe()
		if err != nil {
			return
		}
		if cmd.Start() != nil {
			in.Close()
			return
		}
		c.pipe = in
		go func() {
			_ = cmd.Wait()
			c.Lock()
			defer c.Unlock()
			if c.pipe == in {
				c.pipe = nil
			}
		}()
	}
	state := 0
	if pressed {
		state = 1
	}
	if _, err := fmt.Fprintf(c.pipe, "%.2f %.2f %d %d\n", p.X, p.Y, state, targetWID); err != nil {
		_ = c.pipe.Close()
		c.pipe = nil
	}
}

// How long the pointer stays after its last move: through the pause while a
// model looks at the result, or briefly once its owner has exited.
const (
	pointerStay     = 15 * time.Second
	pointerLeftStay = 1200 * time.Millisecond
	pointerFade     = 250 * time.Millisecond
	pointerPressMin = 140 * time.Millisecond
	pointerPressed  = 0.82
)

// The panel leaves this much around the arrow for its shadow.
const pointerPadPt = 8.0

func pointerArrowFrame(k float64) cgRect {
	return cgRect{
		X: pointerPadPt + pointerHotX*(1-k),
		Y: pointerPadPt + (pointerSizePt-pointerHotY)*(1-k),
		W: pointerSizePt * k,
		H: pointerSizePt * k,
	}
}

// overlayPanel is a borderless panel that never takes focus, is left out of
// captures, comes and goes without an animation, and lets the mouse through.
func overlayPanel(r cgRect, level int64) objc.ID {
	sel := objc.RegisterName
	cls := nonKeyPanelClass()
	if cls == 0 {
		return 0
	}
	// NSWindowStyleMaskNonactivatingPanel, so it never becomes a WindowServer keyThief.
	panel := objc.Send[objc.ID](objc.ID(cls).Send(sel("alloc")), sel("initWithContentRect:styleMask:backing:defer:"), r, uint64(128), uint64(2), false)
	if panel == 0 {
		return 0
	}
	objc.Send[uintptr](panel, sel("setBecomesKeyOnlyIfNeeded:"), true)
	panel.Send(sel("setOpaque:"), false)
	panel.Send(sel("setBackgroundColor:"), objc.ID(objc.GetClass("NSColor")).Send(sel("clearColor")))
	panel.Send(sel("setIgnoresMouseEvents:"), true)
	panel.Send(sel("setHidesOnDeactivate:"), false)
	panel.Send(sel("setHasShadow:"), false)
	panel.Send(sel("setReleasedWhenClosed:"), false)
	panel.Send(sel("setAnimationBehavior:"), int64(2)) // NSWindowAnimationBehaviorNone
	panel.Send(sel("setSharingType:"), uint64(0))      // NSWindowSharingNone: visible on screen, excluded from captures/ROI diffs.
	panel.Send(sel("setLevel:"), level)
	// All spaces, stationary, out of window cycling, beside full-screen apps.
	panel.Send(sel("setCollectionBehavior:"), uint64(1|16|64|256))
	return panel
}

func buildPointerPanel(arrow objc.ID) (panel, arrowView objc.ID) {
	sel := objc.RegisterName
	class := func(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
	r := cgRect{W: pointerSizePt + 2*pointerPadPt, H: pointerSizePt + 2*pointerPadPt}
	panel = overlayPanel(r, 1000) // NSScreenSaverWindowLevel: above menus and full-screen apps.
	if panel == 0 {
		return 0, 0
	}
	root := class("NSView").Send(sel("alloc")).Send(sel("initWithFrame:"), r)
	objc.Send[uintptr](root, sel("setWantsLayer:"), true)
	arrowView = class("NSImageView").Send(sel("alloc")).Send(sel("initWithFrame:"), pointerArrowFrame(1))
	objc.Send[uintptr](arrowView, sel("setWantsLayer:"), true)
	arrowView.Send(sel("setImage:"), arrow)
	arrowView.Send(sel("setImageScaling:"), uint64(3))
	if l := objc.Send[objc.ID](arrowView, sel("layer")); l != 0 {
		objc.Send[uintptr](l, sel("setShadowOpacity:"), float32(0.30))
		objc.Send[uintptr](l, sel("setShadowRadius:"), float64(2.5))
		objc.Send[uintptr](l, sel("setShadowOffset:"), cgSize{W: 0, H: -1.5})
	}
	root.Send(sel("addSubview:"), arrowView)
	arrowView.Send(sel("release"))
	panel.Send(sel("setContentView:"), root)
	root.Send(sel("release"))
	return panel, arrowView
}

const (
	cgWindowListOptionOnScreenBelowWindow = 1 << 2

	// The pictures of the pointer's window go right below the Dock (20) and the menu bar
	// (24), which stay as they are, and above the apps' windows.
	peekLevel = 19
)

// windowCovered reports whether any app's window lies over part of the window.
func windowCovered(cg *darwinCG, wapi *darwinWinAPI, helper *darwinBackend, id uint32) bool {
	arr := wapi.windowListCopyInfo(cgWindowListOptionOnScreenOnly|cgWindowListExcludeDesktopElements, 0)
	if arr == 0 {
		return false
	}
	defer cg.cfRelease(arr)
	key := map[string]uintptr{}
	for _, name := range []string{"kCGWindowNumber", "kCGWindowOwnerName", "kCGWindowName", "kCGWindowLayer", "kCGWindowBounds", "kCGWindowAlpha"} {
		key[name] = helper.cfStr(wapi, name)
		defer cg.cfRelease(key[name])
	}
	var above []cgRect
	for i := range wapi.cfArrayGetCount(arr) {
		dict := wapi.cfArrayGetValueAtIndex(arr, i)
		if dict == 0 {
			continue
		}
		var r cgRect
		if b := wapi.cfDictGetValue(dict, key["kCGWindowBounds"]); b == 0 || !wapi.rectMakeWithDict(b, &r) {
			continue
		}
		if n, _ := helper.cfInt64(wapi, wapi.cfDictGetValue(dict, key["kCGWindowNumber"])); uint32(n) == id {
			for _, a := range above {
				if a.X < r.X+r.W && r.X < a.X+a.W && a.Y < r.Y+r.H && r.Y < a.Y+a.H {
					return true
				}
			}
			return false
		}
		if layer, _ := helper.cfInt64(wapi, wapi.cfDictGetValue(dict, key["kCGWindowLayer"])); layer < 0 || layer >= peekLevel {
			continue
		}
		if alpha, ok := helper.cfFloat64(wapi, wapi.cfDictGetValue(dict, key["kCGWindowAlpha"])); ok && alpha <= 0.01 || r.W < 24 || r.H < 24 {
			continue
		}
		if isOverlayHelperWindow(helper.goStr(wapi, wapi.cfDictGetValue(dict, key["kCGWindowOwnerName"])), helper.goStr(wapi, wapi.cfDictGetValue(dict, key["kCGWindowName"]))) {
			continue
		}
		above = append(above, r)
	}
	return false
}

// darwinPeek is a picture of an area of the screen from the pointer's window
// down to the desktop: the whole display while the pointer is held down, or,
// with a mask, the patch around its tip.
type darwinPeek struct {
	cg    *darwinCG
	panel objc.ID // covers the display: AppKit moves a smaller one out from under the menu bar
	layer objc.ID // holds the picture
	area  cgRect  // what is shown, in global top-left coordinates
	shown bool
	at    time.Time
}

func buildPeek(cg *darwinCG) *darwinPeek {
	sel := objc.RegisterName
	p := &darwinPeek{cg: cg, panel: overlayPanel(cgRect{W: 64, H: 64}, peekLevel)}
	if p.panel == 0 {
		return nil
	}
	view := objc.ID(objc.GetClass("NSView")).Send(sel("alloc")).Send(sel("initWithFrame:"), cgRect{W: 64, H: 64})
	objc.Send[uintptr](view, sel("setWantsLayer:"), true)
	p.layer = objc.Send[objc.ID](view, sel("layer"))
	p.panel.Send(sel("setContentView:"), view)
	view.Send(sel("release"))
	return p
}

// buildPatch is a peek for patchArea, thinning out toward its edge.
func buildPatch(cg *darwinCG) *darwinPeek {
	raw, err := patchMaskPNG(int(2 * patchRadiusPt))
	if err != nil {
		return nil
	}
	img := newNSImage(raw)
	if img == 0 {
		return nil
	}
	sel := objc.RegisterName
	defer img.Send(sel("release"))
	p := buildPeek(cg)
	if p == nil {
		return nil
	}
	class := objc.ID(objc.GetClass("CALayer"))
	mask, layer := class.Send(sel("layer")), class.Send(sel("layer"))
	mask.Send(sel("setFrame:"), cgRect{W: 2 * patchRadiusPt, H: 2 * patchRadiusPt})
	mask.Send(sel("setContents:"), img)
	layer.Send(sel("setMask:"), mask)
	p.layer.Send(sel("addSublayer:"), layer)
	p.layer = layer
	p.panel.Send(sel("setAlphaValue:"), float64(0))
	return p
}

func patchArea(tip cgPoint) cgRect {
	return cgRect{X: tip.X - patchRadiusPt, Y: tip.Y - patchRadiusPt, W: 2 * patchRadiusPt, H: 2 * patchRadiusPt}
}

// displayAt is the bounds of the display pt is on.
func displayAt(cg *darwinCG, pt cgPoint) cgRect {
	var ids [16]uint32
	var n uint32
	if cg.getActiveDisplayList(uint32(len(ids)), &ids[0], &n) == 0 {
		for _, d := range ids[:n] {
			if b := cg.displayBounds(d); pt.X >= b.X && pt.Y >= b.Y && pt.X < b.X+b.W && pt.Y < b.Y+b.H {
				return b
			}
		}
	}
	return cg.displayBounds(cg.mainDisplayID())
}

// captureBelow is area as it would look with nothing above the window.
func captureBelow(cg *darwinCG, id uint32, area cgRect) uintptr {
	if cg.windowImage == nil {
		return 0
	}
	return cg.windowImage(area, cgWindowListOptionOnScreenBelowWindow|cgWindowListOptionIncludingWindow, id, 0)
}

// show draws the area's current picture, bringing the panel up the first time.
func (p *darwinPeek) show(id uint32, area cgRect) bool {
	if p.shown && area == p.area && time.Since(p.at) < peekRefresh {
		return true
	}
	img := captureBelow(p.cg, id, area)
	if img == 0 {
		return p.shown
	}
	sel := objc.RegisterName
	d := displayAt(p.cg, cgPoint{X: area.X + area.W/2, Y: area.Y + area.H/2})
	mainH := p.cg.displayBounds(p.cg.mainDisplayID()).H
	p.panel.Send(sel("setFrame:display:"), cgRect{X: d.X, Y: mainH - d.Y - d.H, W: d.W, H: d.H}, true)
	p.setLayer(cgRect{X: area.X - d.X, Y: d.Y + d.H - area.Y - area.H, W: area.W, H: area.H}, objc.ID(img))
	p.cg.imageRelease(img)
	p.area, p.at = area, time.Now()
	if !p.shown {
		p.panel.Send(sel("orderFrontRegardless"))
		p.shown = true
	}
	return true
}

func (p *darwinPeek) hide() {
	if !p.shown {
		return
	}
	sel := objc.RegisterName
	p.panel.Send(sel("orderOut:"), objc.ID(0))
	p.setLayer(cgRect{}, 0)
	p.shown = false
}

// setLayer places the picture at once: left to itself, a layer glides to a new
// frame and fades from the old picture to the new.
func (p *darwinPeek) setLayer(frame cgRect, img objc.ID) {
	sel := objc.RegisterName
	tx := objc.ID(objc.GetClass("CATransaction"))
	tx.Send(sel("begin"))
	tx.Send(sel("setDisableActions:"), true)
	p.layer.Send(sel("setFrame:"), frame)
	p.layer.Send(sel("setContents:"), img)
	tx.Send(sel("commit"))
}

// newNSImage is an image the caller releases, or 0.
func newNSImage(raw []byte) objc.ID {
	if len(raw) == 0 {
		return 0
	}
	sel := objc.RegisterName
	data := objc.ID(objc.GetClass("NSData")).Send(sel("dataWithBytes:length:"), unsafe.Pointer(&raw[0]), uint64(len(raw)))
	runtime.KeepAlive(raw)
	if data == 0 {
		return 0
	}
	return objc.ID(objc.GetClass("NSImage")).Send(sel("alloc")).Send(sel("initWithData:"), data)
}

// RunPointer draws feedback on the initial thread, above every window, so the
// person sees each move and press even in a covered window, and shows them that
// window as they point at the pointer or hold it down. It never posts input or takes focus.
func RunPointer() {
	if _, err := loadVDispAPI(); err != nil {
		return
	}
	cg, err := loadCG()
	if err != nil {
		return
	}
	wapi, err := loadWinAPI()
	if err != nil {
		return
	}
	helper := &darwinBackend{cg: cg}

	sel := objc.RegisterName
	class := func(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	app := ensureAccessoryApp()
	if app == 0 {
		return
	}
	app.Send(sel("finishLaunching"))

	raw, err := renderPointerPNG()
	if err != nil {
		return
	}
	arrow := newNSImage(raw)
	if arrow == 0 {
		return
	}
	defer arrow.Send(sel("release"))
	arrow.Send(sel("setSize:"), cgSize{W: pointerSizePt, H: pointerSizePt})

	panel, arrowView := buildPointerPanel(arrow)
	peek, patch := buildPeek(cg), buildPatch(cg)
	if panel == 0 || peek == nil || patch == nil {
		return
	}
	defer func() {
		peek.hide()
		patch.hide()
		for _, p := range []objc.ID{panel, peek.panel, patch.panel} {
			p.Send(sel("close"))
			p.Send(sel("release"))
		}
	}()

	type update struct {
		p         cgPoint
		pressed   int
		targetWID uint32
	}
	moves := make(chan update, 64)
	go func() {
		defer close(moves)
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var u update
			n, _ := fmt.Sscanf(line, "%f %f %d %d", &u.p.X, &u.p.Y, &u.pressed, &u.targetWID)
			if n < 3 {
				continue
			}
			moves <- u
		}
	}()

	mode := class("NSString").Send(sel("stringWithUTF8String:"), "kCFRunLoopDefaultMode")
	press := func(down bool) {
		k := 1.0
		if down {
			k = pointerPressed
		}
		arrowView.Send(sel("setFrame:"), pointerArrowFrame(k))
	}

	var (
		visible, down bool
		cur           update
		downAt        time.Time
		last          = time.Now()

		covered bool // the pointed-at pointer's window is, as of checked
		checked time.Time
		held    bool
		takes   bool  // the panel takes the mouse
		opacity fader // the patch's
	)

	for {
		for drained := false; !drained; {
			select {
			case u, ok := <-moves:
				if !ok {
					moves = nil
					drained = true
					break
				}
				h := cg.displayBounds(cg.mainDisplayID()).H
				if u.targetWID != cur.targetWID {
					covered, checked = false, time.Time{}
				}
				cur = u
				panel.Send(sel("setFrameTopLeftPoint:"), cgPoint{X: u.p.X - pointerHotX - pointerPadPt, Y: h - u.p.Y + pointerHotY + pointerPadPt})
				panel.Send(sel("setAlphaValue:"), float64(1))
				if !visible {
					panel.Send(sel("orderFrontRegardless"))
				}
				if u.pressed == 1 && !down {
					down, downAt = true, time.Now()
					press(true)
				} else if u.pressed == 0 {
					down = false
				}
				visible = true
				last = time.Now()
			default:
				drained = true
			}
		}

		now := time.Now()
		// A click shorter than the eye can see still shows its press.
		if !down && now.Sub(downAt) > pointerPressMin {
			press(false)
		}

		if held {
			last = now
			if objc.Send[uint64](class("NSEvent"), sel("pressedMouseButtons"))&1 == 0 {
				held = false
				peek.hide()
			} else {
				peek.show(cur.targetWID, displayAt(cg, cur.p))
			}
		}
		if !held {
			m := objc.Send[cgPoint](class("NSEvent"), sel("mouseLocation"))
			h := cg.displayBounds(cg.mainDisplayID()).H
			over := visible && cur.targetWID != 0 && onPointer(m.X-cur.p.X, h-m.Y-cur.p.Y)
			if over && now.Sub(checked) >= peekRecheck {
				was := covered
				covered, checked = windowCovered(cg, wapi, helper, cur.targetWID), now
				if covered && !was {
					// The first picture takes several times longer than the next ones: before the press.
					if img := captureBelow(cg, cur.targetWID, displayAt(cg, cur.p)); img != 0 {
						cg.imageRelease(img)
					}
				}
			} else if !over {
				covered, checked = false, time.Time{}
			}
			if take := over && covered; take != takes {
				takes = take
				panel.Send(sel("setIgnoresMouseEvents:"), !take)
			}
			// It fades out where it was, with its last picture.
			on := takes && patch.show(cur.targetWID, patchArea(cur.p))
			if on {
				last = now
			}
			if was := opacity.v; opacity.step(on, now) != was {
				patch.panel.Send(sel("setAlphaValue:"), opacity.v)
			}
			if !on && opacity.v == 0 {
				patch.hide()
			}
		}

		stay := pointerStay
		if moves == nil {
			stay = pointerLeftStay
		}
		age := now.Sub(last)
		if visible && age >= stay+pointerFade {
			panel.Send(sel("orderOut:"), objc.ID(0))
			visible = false
		} else if visible && age > stay {
			panel.Send(sel("setAlphaValue:"), 1-float64(age-stay)/float64(pointerFade))
		}
		if !visible && (moves == nil || age >= stay+pointerFade) {
			return
		}

		tick := class("NSAutoreleasePool").Send(sel("new"))
		until := class("NSDate").Send(sel("dateWithTimeIntervalSinceNow:"), 0.016)
		ev := app.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), ^uint64(0), until, mode, true)
		if ev != 0 {
			if takes && !held && objc.Send[uint64](ev, sel("type")) == 1 && ev.Send(sel("window")) == panel { // NSEventTypeLeftMouseDown
				held = peek.show(cur.targetWID, displayAt(cg, cur.p))
			}
			app.Send(sel("sendEvent:"), ev)
		}
		app.Send(sel("updateWindows"))
		tick.Send(sel("drain"))
	}
}
