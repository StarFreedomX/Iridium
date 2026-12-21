//go:build darwin

package icu

import (
	"bufio"
	"fmt"
	"io"
	"math"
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
// cross the pipe so approaching the cursor with the real mouse smoothly opens
// an X-Ray peephole revealing the occluded target window underneath.
var pointerPanel struct {
	sync.Mutex
	pipe io.WriteCloser
}

func showPointer(p FloatPoint, pressed bool, targetWID uint32) {
	c := &pointerPanel
	c.Lock()
	defer c.Unlock()
	if c.pipe == nil {
		exe, err := os.Executable()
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

type pointerPanelUI struct {
	panel     objc.ID
	rootView  objc.ID
	holeView  objc.ID
	holeLayer objc.ID
	arrowView objc.ID
}

func pointerArrowFrame(k float64) cgRect {
	return cgRect{
		X: peepholeCanvasHalfPt - pointerHotX*k,
		Y: peepholeCanvasHalfPt - (pointerSizePt-pointerHotY)*k,
		W: pointerSizePt * k,
		H: pointerSizePt * k,
	}
}

func buildPointerPanel(arrow objc.ID) (pointerPanelUI, bool) {
	sel := objc.RegisterName
	class := func(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

	pCls := nonKeyPanelClass()
	if pCls == 0 || arrow == 0 {
		return pointerPanelUI{}, false
	}
	r := cgRect{W: peepholeCanvasSizePt, H: peepholeCanvasSizePt}
	// Borderless non-key NSPanel with NSWindowStyleMaskNonactivatingPanel so it never becomes a WindowServer keyThief.
	panel := objc.Send[objc.ID](objc.ID(pCls).Send(sel("alloc")), sel("initWithContentRect:styleMask:backing:defer:"), r, uint64(128), uint64(2), false)
	if panel == 0 {
		return pointerPanelUI{}, false
	}
	objc.Send[uintptr](panel, sel("setBecomesKeyOnlyIfNeeded:"), true)
	panel.Send(sel("setOpaque:"), false)
	panel.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("clearColor")))
	panel.Send(sel("setIgnoresMouseEvents:"), true)
	panel.Send(sel("setHidesOnDeactivate:"), false)
	panel.Send(sel("setHasShadow:"), false)
	panel.Send(sel("setReleasedWhenClosed:"), false)
	panel.Send(sel("setSharingType:"), uint64(0)) // NSWindowSharingNone: visible on screen, excluded from captures/ROI diffs.
	panel.Send(sel("setLevel:"), int64(1000))     // NSScreenSaverWindowLevel: above menus and full-screen apps.
	// All spaces, stationary, out of window cycling, beside full-screen apps.
	panel.Send(sel("setCollectionBehavior:"), uint64(1|16|64|256))

	rootView := class("NSView").Send(sel("alloc")).Send(sel("initWithFrame:"), r)
	if rootView == 0 {
		panel.Send(sel("release"))
		return pointerPanelUI{}, false
	}
	objc.Send[uintptr](rootView, sel("setWantsLayer:"), true)

	holeView := class("NSView").Send(sel("alloc")).Send(sel("initWithFrame:"), r)
	objc.Send[uintptr](holeView, sel("setWantsLayer:"), true)
	objc.Send[uintptr](holeView, sel("setHidden:"), true)
	holeLayer := objc.Send[objc.ID](holeView, sel("layer"))
	if holeLayer != 0 {
		cGrav := class("NSString").Send(sel("stringWithUTF8String:"), "resize")
		objc.Send[uintptr](holeLayer, sel("setContentsGravity:"), cGrav)
	}
	rootView.Send(sel("addSubview:"), holeView)
	holeView.Send(sel("release"))

	arrowView := class("NSImageView").Send(sel("alloc")).Send(sel("initWithFrame:"), pointerArrowFrame(1.0))
	objc.Send[uintptr](arrowView, sel("setWantsLayer:"), true)
	arrowView.Send(sel("setImage:"), arrow)
	arrowView.Send(sel("setImageScaling:"), uint64(3))
	if aLayer := objc.Send[objc.ID](arrowView, sel("layer")); aLayer != 0 {
		objc.Send[uintptr](aLayer, sel("setShadowOpacity:"), float32(0.30))
		objc.Send[uintptr](aLayer, sel("setShadowRadius:"), float64(2.5))
		objc.Send[uintptr](aLayer, sel("setShadowOffset:"), cgSize{W: 0, H: -1.5})
	}
	rootView.Send(sel("addSubview:"), arrowView)
	arrowView.Send(sel("release"))

	panel.Send(sel("setContentView:"), rootView)
	rootView.Send(sel("release"))
	return pointerPanelUI{
		panel:     panel,
		rootView:  rootView,
		holeView:  holeView,
		holeLayer: holeLayer,
		arrowView: arrowView,
	}, true
}

// isDarwinWindowOccludedAt reports whether targetWID is onscreen, contains pt,
// and has at least one visible application/floating window stacked above it at pt.
func isDarwinWindowOccludedAt(cg *darwinCG, wapi *darwinWinAPI, helper *darwinBackend, targetWID uint32, pt cgPoint) (occluded bool, targetBounds cgRect) {
	if targetWID == 0 || wapi == nil {
		return false, cgRect{}
	}
	arr := wapi.windowListCopyInfo(cgWindowListOptionOnScreenOnly|cgWindowListExcludeDesktopElements, 0)
	if arr == 0 {
		return false, cgRect{}
	}
	defer cg.cfRelease(arr)

	kNumber := helper.cfStr(wapi, "kCGWindowNumber")
	kOwner := helper.cfStr(wapi, "kCGWindowOwnerName")
	kName := helper.cfStr(wapi, "kCGWindowName")
	kLayer := helper.cfStr(wapi, "kCGWindowLayer")
	kBounds := helper.cfStr(wapi, "kCGWindowBounds")
	kAlpha := helper.cfStr(wapi, "kCGWindowAlpha")
	defer func() {
		for _, k := range []uintptr{kNumber, kOwner, kName, kLayer, kBounds, kAlpha} {
			if k != 0 {
				cg.cfRelease(k)
			}
		}
	}()

	coveredAbove := false
	n := wapi.cfArrayGetCount(arr)
	for i := int64(0); i < n; i++ {
		dict := wapi.cfArrayGetValueAtIndex(arr, i)
		if dict == 0 {
			continue
		}
		layer, _ := helper.cfInt64(wapi, wapi.cfDictGetValue(dict, kLayer))
		if layer < 0 || layer >= 500 {
			continue
		}
		if alpha, ok := helper.cfFloat64(wapi, wapi.cfDictGetValue(dict, kAlpha)); ok && alpha <= 0.01 {
			continue
		}
		id, ok := helper.cfInt64(wapi, wapi.cfDictGetValue(dict, kNumber))
		if !ok || id <= 0 {
			continue
		}
		var r cgRect
		if bDict := wapi.cfDictGetValue(dict, kBounds); bDict == 0 || !wapi.rectMakeWithDict(bDict, &r) {
			continue
		}
		if r.W < 24 || r.H < 24 {
			continue
		}
		contains := pt.X >= r.X && pt.Y >= r.Y && pt.X < r.X+r.W && pt.Y < r.Y+r.H
		if uint32(id) == targetWID {
			if !contains {
				return false, cgRect{}
			}
			return coveredAbove, r
		}
		if !contains {
			continue
		}
		app := helper.goStr(wapi, wapi.cfDictGetValue(dict, kOwner))
		title := helper.goStr(wapi, wapi.cfDictGetValue(dict, kName))
		if isOverlayHelperWindow(app, title) {
			continue
		}
		coveredAbove = true
	}
	return false, cgRect{}
}

type darwinPeepholeRenderer struct {
	cg         *darwinCG
	rgb        uintptr
	pxN        int
	scale      float64
	srcBuf     []byte
	dstBuf     []byte
	dirty      [4]int
	hasCrop    bool
	lastCapAt  time.Time
	lastTarget uint32
	lastCropX  float64
	lastCropY  float64
}

func (r *darwinPeepholeRenderer) close() {
	if r.rgb != 0 && r.cg != nil {
		r.cg.colorSpaceRelease(r.rgb)
		r.rgb = 0
	}
}

func (r *darwinPeepholeRenderer) resetCrop() {
	r.hasCrop = false
}

func (r *darwinPeepholeRenderer) captureCrop(targetWID uint32, cropX, cropY float64, winBounds cgRect) bool {
	if r.cg == nil || r.cg.windowImage == nil || r.cg.bitmapContextCreateImage == nil || targetWID == 0 {
		return false
	}
	if r.rgb == 0 {
		r.rgb = r.cg.createRGB()
		if r.rgb == 0 {
			return false
		}
	}
	// Pass imageOption 0 (kCGWindowImageDefault) so CoreGraphics honors cropRect
	// verbatim (kCGWindowImageBoundsIgnoreFraming ignores screenBounds), then clip
	// out any outer window drop shadow beyond winBounds.
	cropRect := cgRect{X: cropX, Y: cropY, W: peepholeCanvasSizePt, H: peepholeCanvasSizePt}
	img := r.cg.windowImage(cropRect, cgWindowListOptionIncludingWindow, targetWID, 0)
	if img == 0 {
		return false
	}
	defer r.cg.imageRelease(img)

	iw, ih := int(r.cg.imageWidth(img)), int(r.cg.imageHeight(img))
	if iw < 64 || ih < 64 {
		return false
	}
	pxN := min(720, max(iw, ih))
	if pxN != r.pxN {
		r.pxN = pxN
		r.scale = float64(pxN) / peepholeCanvasSizePt
		r.srcBuf = make([]byte, pxN*pxN*4)
		r.dstBuf = make([]byte, pxN*pxN*4)
		r.dirty = [4]int{}
	} else {
		clear(r.srcBuf)
	}

	const bgraPremul = 2<<12 | 2 // kCGBitmapByteOrder32Little | kCGImageAlphaPremultipliedFirst
	var pin runtime.Pinner
	pin.Pin(&r.srcBuf[0])
	ctx := r.cg.bitmapContext(&r.srcBuf[0], uintptr(pxN), uintptr(pxN), 8, uintptr(pxN*4), r.rgb, bgraPremul)
	if ctx == 0 {
		pin.Unpin()
		return false
	}
	r.cg.drawImage(ctx, cgRect{W: float64(pxN), H: float64(pxN)}, img)
	r.cg.contextRelease(ctx)
	pin.Unpin()

	if winBounds.W > 0 && winBounds.H > 0 {
		rx0 := int(math.Round((winBounds.X - cropX) * r.scale))
		ry0 := int(math.Round((winBounds.Y - cropY) * r.scale))
		rx1 := int(math.Round((winBounds.X + winBounds.W - cropX) * r.scale))
		ry1 := int(math.Round((winBounds.Y + winBounds.H - cropY) * r.scale))
		clipBGRAToRect(r.srcBuf, pxN, rx0, ry0, rx1, ry1)
	}

	r.hasCrop = true
	r.lastCapAt = time.Now()
	r.lastTarget = targetWID
	r.lastCropX = cropX
	r.lastCropY = cropY
	return true
}

func (r *darwinPeepholeRenderer) renderImage(radiusPt float64) uintptr {
	if !r.hasCrop || r.pxN <= 0 || r.rgb == 0 || radiusPt < 1.0 {
		return 0
	}
	clearBGRABox(r.dstBuf, r.pxN, r.dirty[0], r.dirty[1], r.dirty[2], r.dirty[3])
	center := float64(r.pxN) * 0.5
	x0, y0, x1, y1 := compositePeepholeBGRA(r.dstBuf, r.srcBuf, r.pxN, center, center, radiusPt*r.scale, r.scale, 1.0)
	r.dirty = [4]int{x0, y0, x1, y1}

	const bgraPremul = 2<<12 | 2
	var pin runtime.Pinner
	pin.Pin(&r.dstBuf[0])
	defer pin.Unpin()
	ctx := r.cg.bitmapContext(&r.dstBuf[0], uintptr(r.pxN), uintptr(r.pxN), 8, uintptr(r.pxN*4), r.rgb, bgraPremul)
	if ctx == 0 {
		return 0
	}
	defer r.cg.contextRelease(ctx)
	return r.cg.bitmapContextCreateImage(ctx)
}

// RunPointer draws feedback on the initial thread, above every window, so the
// person sees each move and press even in a covered window, and expands an
// inside-out X-Ray peephole revealing the covered target window whenever the
// real mouse cursor approaches it. It never posts input or takes focus.
func RunPointer() {
	if _, err := loadVDispAPI(); err != nil {
		return
	}
	cg, err := loadCG()
	if err != nil {
		return
	}
	wapi, _ := loadWinAPI()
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
	if err != nil || len(raw) == 0 {
		return
	}
	data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&raw[0]), uint64(len(raw)))
	runtime.KeepAlive(raw)
	if data == 0 {
		return
	}
	arrow := class("NSImage").Send(sel("alloc")).Send(sel("initWithData:"), data)
	if arrow == 0 {
		return
	}
	defer arrow.Send(sel("release"))
	arrow.Send(sel("setSize:"), cgSize{W: pointerSizePt, H: pointerSizePt})

	ui, ok := buildPointerPanel(arrow)
	if !ok {
		return
	}
	panel := ui.panel
	selSetContents := sel("setContents:")
	selSetHidden := sel("setHidden:")
	selMouseLoc := sel("mouseLocation")
	clsEvent := class("NSEvent")
	defer func() {
		if ui.holeLayer != 0 {
			objc.Send[uintptr](ui.holeLayer, selSetContents, uintptr(0))
		}
		panel.Send(sel("close"))
		panel.Send(sel("release"))
	}()

	peep := &darwinPeepholeRenderer{cg: cg}
	defer peep.close()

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
		ui.arrowView.Send(sel("setFrame:"), pointerArrowFrame(k))
	}

	var (
		visible       bool
		down          bool
		holeVisible   bool
		curPt         cgPoint
		curTargetWID  uint32
		occluded      bool
		targetBounds  cgRect
		lastOccCheck  time.Time
		curRadiusPt   float64
		shownRadiusPt float64
		downAt        time.Time
		prevTick      = time.Now()
		last          = time.Now()
	)

	hideHole := func() {
		if holeVisible {
			objc.Send[uintptr](ui.holeView, selSetHidden, true)
			if ui.holeLayer != 0 {
				objc.Send[uintptr](ui.holeLayer, selSetContents, uintptr(0))
			}
			holeVisible = false
		}
		curRadiusPt = 0
		shownRadiusPt = 0
		peep.resetCrop()
	}

	for {
		moved := false
		for drained := false; !drained; {
			select {
			case u, ok := <-moves:
				if !ok {
					moves = nil
					drained = true
					break
				}
				h := cg.displayBounds(cg.mainDisplayID()).H
				if u.targetWID != curTargetWID || math.Hypot(u.p.X-curPt.X, u.p.Y-curPt.Y) > 0.5 {
					moved = true
					lastOccCheck = time.Time{}
				}
				curPt = u.p
				curTargetWID = u.targetWID
				panel.Send(sel("setFrameTopLeftPoint:"), cgPoint{X: u.p.X - peepholeCanvasHalfPt, Y: h - u.p.Y + peepholeCanvasHalfPt})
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
		dt := now.Sub(prevTick).Seconds()
		prevTick = now

		if !down && now.Sub(downAt) > pointerPressMin {
			press(false)
		}

		if visible && curTargetWID != 0 && clsEvent != 0 && ui.holeLayer != 0 {
			h := cg.displayBounds(cg.mainDisplayID()).H
			mLoc := objc.Send[cgPoint](clsEvent, selMouseLoc)
			mx, my := mLoc.X, h-mLoc.Y
			distPt := math.Hypot(mx-curPt.X, my-curPt.Y)

			if distPt < peepholeOuterDistPt+24 || curRadiusPt > 0 {
				if now.Sub(lastOccCheck) >= 150*time.Millisecond {
					occluded, targetBounds = isDarwinWindowOccludedAt(cg, wapi, helper, curTargetWID, curPt)
					lastOccCheck = now
				}
				targetR := peepholeTargetRadius(distPt, occluded)
				curRadiusPt = peepholeStepRadius(curRadiusPt, targetR, dt)
			}

			if curRadiusPt >= 1.0 {
				cropX := curPt.X - peepholeCanvasHalfPt
				cropY := curPt.Y - peepholeCanvasHalfPt
				needCap := !peep.hasCrop || moved || peep.lastTarget != curTargetWID ||
					math.Abs(cropX-peep.lastCropX) > 0.5 || math.Abs(cropY-peep.lastCropY) > 0.5 ||
					now.Sub(peep.lastCapAt) >= 33*time.Millisecond
				captured := false
				if needCap {
					captured = peep.captureCrop(curTargetWID, cropX, cropY, targetBounds)
				}
				if (captured || math.Abs(curRadiusPt-shownRadiusPt) >= 0.25) && peep.hasCrop {
					if outImg := peep.renderImage(curRadiusPt); outImg != 0 {
						objc.Send[uintptr](ui.holeLayer, selSetContents, outImg)
						cg.imageRelease(outImg)
						if !holeVisible {
							objc.Send[uintptr](ui.holeView, selSetHidden, false)
							holeVisible = true
						}
						shownRadiusPt = curRadiusPt
					}
				}
			} else if holeVisible {
				hideHole()
			}
		} else if holeVisible {
			hideHole()
		}

		stay := pointerStay
		if moves == nil {
			stay = pointerLeftStay
		}
		age := now.Sub(last)
		if visible && age >= stay+pointerFade {
			hideHole()
			panel.Send(sel("orderOut:"), objc.ID(0))
			visible = false
		} else if visible && age > stay {
			panel.Send(sel("setAlphaValue:"), 1-float64(age-stay)/float64(pointerFade))
		}
		if !visible && (moves == nil || age >= stay+pointerFade) {
			return
		}

		sleepSec := 0.016
		if curRadiusPt > 0 && math.Abs(curRadiusPt-shownRadiusPt) > 0.2 {
			sleepSec = 0.012
		}
		tick := class("NSAutoreleasePool").Send(sel("new"))
		until := class("NSDate").Send(sel("dateWithTimeIntervalSinceNow:"), sleepSec)
		ev := app.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), ^uint64(0), until, mode, true)
		if ev != 0 {
			app.Send(sel("sendEvent:"), ev)
		}
		app.Send(sel("updateWindows"))
		tick.Send(sel("drain"))
	}
}
