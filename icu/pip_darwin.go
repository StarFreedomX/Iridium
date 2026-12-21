//go:build darwin

package icu

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	nsEventLeftMouseDown = 1
	nsEventLeftMouseUp   = 2
	nsEventScrollWheel   = 22
	nsEventMagnify       = 30
)

func nsTextAlignmentCenter() int64 {
	if runtime.GOARCH == "arm64" {
		return 1
	}
	return 2
}

type pipUI struct {
	panel     objc.ID
	rootView  objc.ID
	videoView objc.ID
	vLayer    objc.ID
	tlPill    objc.ID
	trPill    objc.ID
	badgeLbl  objc.ID
	btnClose  objc.ID
	btnZoom   objc.ID
}

func buildPiPWindow(initRect cgRect, dispW, dispH, minW, maxW, aspect float64) (pipUI, bool) {
	_, _ = purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_LAZY|purego.RTLD_GLOBAL)

	clsPanel := nonKeyPanelClass()
	clsView := objc.GetClass("NSView")
	clsVFX := objc.GetClass("NSVisualEffectView")
	clsText := objc.GetClass("NSTextField")
	clsFont := objc.GetClass("NSFont")
	clsColor := objc.GetClass("NSColor")
	clsStr := objc.GetClass("NSString")
	if clsPanel == 0 || clsView == 0 || clsText == 0 || clsColor == 0 || clsStr == 0 {
		return pipUI{}, false
	}

	sel := objc.RegisterName
	str := func(s string) objc.ID {
		return objc.Send[objc.ID](objc.ID(clsStr), sel("stringWithUTF8String:"), s)
	}

	// Titled (1) | Closable (2) | Resizable (8) | NonactivatingPanel (128) | FullSizeContentView (1<<15).
	// Drops UtilityWindow (16) so there is no thick grey utility titlebar, while keeping native
	// edge/corner resize handles and rounded window shadow.
	const styleMask uint64 = 1 | 2 | 8 | 128 | (1 << 15)
	const backingBuffered uint64 = 2
	panel := objc.Send[objc.ID](
		objc.Send[objc.ID](objc.ID(clsPanel), sel("alloc")),
		sel("initWithContentRect:styleMask:backing:defer:"),
		initRect,
		styleMask,
		backingBuffered,
		false,
	)
	if panel == 0 {
		return pipUI{}, false
	}

	objc.Send[uintptr](panel, sel("setBecomesKeyOnlyIfNeeded:"), true)
	objc.Send[uintptr](panel, sel("setTitle:"), str("虚拟屏"))
	objc.Send[uintptr](panel, sel("setTitleVisibility:"), int64(1)) // NSWindowTitleHidden
	objc.Send[uintptr](panel, sel("setTitlebarAppearsTransparent:"), true)
	if clsAppearance := objc.GetClass("NSAppearance"); clsAppearance != 0 {
		if dark := objc.Send[objc.ID](objc.ID(clsAppearance), sel("appearanceNamed:"), str("NSAppearanceNameDarkAqua")); dark != 0 {
			objc.Send[uintptr](panel, sel("setAppearance:"), dark)
		}
	}
	objc.Send[uintptr](panel, sel("setOpaque:"), false)
	objc.Send[uintptr](panel, sel("setBackgroundColor:"), objc.Send[objc.ID](objc.ID(clsColor), sel("clearColor")))
	objc.Send[uintptr](panel, sel("setHasShadow:"), true)
	objc.Send[uintptr](panel, sel("setMovableByWindowBackground:"), true)
	objc.Send[uintptr](panel, sel("setLevel:"), int64(3)) // NSFloatingWindowLevel
	objc.Send[uintptr](panel, sel("setHidesOnDeactivate:"), false)
	objc.Send[uintptr](panel, sel("setReleasedWhenClosed:"), false)
	// CanJoinAllSpaces (1) | IgnoresCycle (64) | FullScreenAuxiliary (256) | FullScreenDisallowsTiling (512).
	objc.Send[uintptr](panel, sel("setCollectionBehavior:"), uint64(1|64|256|512))
	objc.Send[uintptr](panel, sel("setAspectRatio:"), cgSize{W: dispW, H: dispH})
	objc.Send[uintptr](panel, sel("setMinSize:"), cgSize{W: minW, H: math.Round(minW / aspect)})
	objc.Send[uintptr](panel, sel("setMaxSize:"), cgSize{W: maxW, H: math.Round(maxW / aspect)})

	btnClose := objc.Send[objc.ID](panel, sel("standardWindowButton:"), uint64(0))
	if btnMini := objc.Send[objc.ID](panel, sel("standardWindowButton:"), uint64(1)); btnMini != 0 {
		objc.Send[uintptr](btnMini, sel("setHidden:"), true)
	}
	btnZoom := objc.Send[objc.ID](panel, sel("standardWindowButton:"), uint64(2))

	w, h := initRect.W, initRect.H
	rootView := objc.Send[objc.ID](
		objc.Send[objc.ID](objc.ID(clsView), sel("alloc")),
		sel("initWithFrame:"),
		cgRect{X: 0, Y: 0, W: w, H: h},
	)
	objc.Send[uintptr](rootView, sel("setWantsLayer:"), true)
	objc.Send[uintptr](rootView, sel("setAutoresizingMask:"), uint64(2|16)) // WidthSizable | HeightSizable

	videoView := objc.Send[objc.ID](
		objc.Send[objc.ID](objc.ID(clsView), sel("alloc")),
		sel("initWithFrame:"),
		cgRect{X: 0, Y: 0, W: w, H: h},
	)
	objc.Send[uintptr](videoView, sel("setWantsLayer:"), true)
	objc.Send[uintptr](videoView, sel("setAutoresizingMask:"), uint64(2|16))
	vLayer := objc.Send[objc.ID](videoView, sel("layer"))
	rimCol := objc.Send[objc.ID](objc.ID(clsColor), sel("colorWithCalibratedWhite:alpha:"), float64(1.0), float64(0.18))
	rimCG := objc.Send[uintptr](rimCol, sel("CGColor"))
	if vLayer != 0 {
		objc.Send[uintptr](vLayer, sel("setCornerRadius:"), float64(11.0))
		objc.Send[uintptr](vLayer, sel("setMasksToBounds:"), true)
		bgCol := objc.Send[objc.ID](objc.ID(clsColor), sel("colorWithCalibratedRed:green:blue:alpha:"), float64(0.07), float64(0.075), float64(0.09), float64(1.0))
		objc.Send[uintptr](vLayer, sel("setBackgroundColor:"), objc.Send[uintptr](bgCol, sel("CGColor")))
		objc.Send[uintptr](vLayer, sel("setContentsGravity:"), str("resize"))
		// GPU mipmapped trilinear downscaling keeps Retina UI & text crisp at compact PiP sizes.
		objc.Send[uintptr](vLayer, sel("setMinificationFilter:"), str("trilinear"))
		objc.Send[uintptr](vLayer, sel("setMagnificationFilter:"), str("linear"))
		objc.Send[uintptr](vLayer, sel("setBorderWidth:"), float64(1.0))
		objc.Send[uintptr](vLayer, sel("setBorderColor:"), rimCG)
	}
	objc.Send[uintptr](rootView, sel("addSubview:"), videoView)
	videoView.Send(sel("release"))

	makePill := func(r cgRect, mask uint64) objc.ID {
		cls := clsVFX
		if cls == 0 {
			cls = clsView
		}
		pill := objc.Send[objc.ID](objc.Send[objc.ID](objc.ID(cls), sel("alloc")), sel("initWithFrame:"), r)
		if pill == 0 {
			return 0
		}
		objc.Send[uintptr](pill, sel("setAutoresizingMask:"), mask)
		if clsVFX != 0 {
			objc.Send[uintptr](pill, sel("setMaterial:"), int64(13))    // NSVisualEffectMaterialHUDWindow
			objc.Send[uintptr](pill, sel("setBlendingMode:"), int64(1)) // WithinWindow: blurs live screen beneath
			objc.Send[uintptr](pill, sel("setState:"), int64(1))        // Active
		}
		objc.Send[uintptr](pill, sel("setWantsLayer:"), true)
		if pl := objc.Send[objc.ID](pill, sel("layer")); pl != 0 {
			objc.Send[uintptr](pl, sel("setCornerRadius:"), r.H/2)
			objc.Send[uintptr](pl, sel("setMasksToBounds:"), true)
			objc.Send[uintptr](pl, sel("setBorderWidth:"), float64(0.5))
			objc.Send[uintptr](pl, sel("setBorderColor:"), rimCG)
			if clsVFX == 0 {
				scrim := objc.Send[objc.ID](objc.ID(clsColor), sel("colorWithCalibratedWhite:alpha:"), float64(0.08), float64(0.78))
				objc.Send[uintptr](pl, sel("setBackgroundColor:"), objc.Send[uintptr](scrim, sel("CGColor")))
			}
		}
		return pill
	}

	objc.Send[uintptr](panel, sel("setContentView:"), rootView)
	rootView.Send(sel("release"))
	// Force exact frame after Titled+FullSizeContentView init so AppKit does not add +28pt titlebar height.
	objc.Send[uintptr](panel, sel("setFrame:display:"), initRect, false)

	// Measure actual traffic-light button rects in rootView so the frosted capsule wraps them on macOS 14-27.
	tlRect := cgRect{X: 7, Y: h - 28, W: 66, H: 22}
	if btnClose != 0 && btnZoom != 0 {
		bc := objc.Send[cgRect](btnClose, sel("bounds"))
		bz := objc.Send[cgRect](btnZoom, sel("bounds"))
		rc := objc.Send[cgRect](btnClose, sel("convertRect:toView:"), bc, rootView)
		rz := objc.Send[cgRect](btnZoom, sel("convertRect:toView:"), bz, rootView)
		if rc.W > 0 && rz.W > 0 && rc.H > 0 && rz.H > 0 {
			minX := math.Max(4, math.Min(rc.X, rz.X)-6)
			maxX := math.Max(rc.X+rc.W, rz.X+rz.W) + 6
			minY := math.Min(rc.Y, rz.Y) - 4
			pH := math.Max(22, math.Max(rc.Y+rc.H, rz.Y+rz.H)+4-minY)
			if maxX > minX && minY >= 0 && minY+pH <= h+2 {
				tlRect = cgRect{X: math.Round(minX), Y: math.Round(minY), W: math.Round(maxX - minX), H: math.Round(pH)}
			}
		}
	}

	tlPill := makePill(tlRect, 4|8) // MaxXMargin | MinYMargin (top-left)
	if tlPill != 0 {
		objc.Send[uintptr](rootView, sel("addSubview:"), tlPill)
		tlPill.Send(sel("release"))
	}

	const pillW = 96.0
	pillH := tlRect.H
	trPill := makePill(cgRect{X: w - pillW - 8, Y: tlRect.Y, W: pillW, H: pillH}, 1|8) // MinXMargin | MinYMargin (top-right)
	var badgeLbl objc.ID
	if trPill != 0 {
		badgeText := fmt.Sprintf("虚拟屏 · %d%%", pipZoomPercent(w, dispW))
		badgeLbl = objc.Send[objc.ID](objc.ID(clsText), sel("labelWithString:"), str(badgeText))
		if badgeLbl != 0 {
			objc.Send[uintptr](badgeLbl, sel("setFrame:"), cgRect{X: 0, Y: math.Round((pillH - 16) / 2), W: pillW, H: 16})
			objc.Send[uintptr](badgeLbl, sel("setAlignment:"), nsTextAlignmentCenter())
			txtCol := objc.Send[objc.ID](objc.ID(clsColor), sel("colorWithCalibratedWhite:alpha:"), float64(1.0), float64(0.92))
			objc.Send[uintptr](badgeLbl, sel("setTextColor:"), txtCol)
			if clsFont != 0 {
				if font := objc.Send[objc.ID](objc.ID(clsFont), sel("monospacedDigitSystemFontOfSize:weight:"), float64(11.0), float64(0.23)); font != 0 {
					objc.Send[uintptr](badgeLbl, sel("setFont:"), font)
				}
			}
			objc.Send[uintptr](trPill, sel("addSubview:"), badgeLbl)
		}
		objc.Send[uintptr](rootView, sel("addSubview:"), trPill)
		trPill.Send(sel("release"))
	}

	return pipUI{
		panel:     panel,
		rootView:  rootView,
		videoView: videoView,
		vLayer:    vLayer,
		tlPill:    tlPill,
		trPill:    trPill,
		badgeLbl:  badgeLbl,
		btnClose:  btnClose,
		btnZoom:   btnZoom,
	}, true
}

// runPiPLoop opens a borderless-style, resizable, non-activating floating NSPanel in the
// corner of the main display showing the live virtual display via direct CoreGraphics memory
// capture. Supports edge/corner drag resizing, scroll-wheel/pinch scaling, double-click or
// green-zoom preset cycling, hover auto-hiding controls, and remembered placement.
func runPiPLoop(ctx context.Context, sessionDir string, dispID uint32, mainBounds cgRect) {
	cg, err := loadCG()
	if err != nil {
		<-ctx.Done()
		return
	}
	clsApp := objc.GetClass("NSApplication")
	clsEvent := objc.GetClass("NSEvent")
	clsImg := objc.GetClass("NSImage")
	clsStr := objc.GetClass("NSString")
	clsDate := objc.GetClass("NSDate")
	clsPool := objc.GetClass("NSAutoreleasePool")
	if clsApp == 0 || clsEvent == 0 || clsImg == 0 || clsStr == 0 || clsDate == 0 || clsPool == 0 {
		<-ctx.Done()
		return
	}

	sel := objc.RegisterName
	selAlloc := sel("alloc")
	selInit := sel("init")
	selRelease := sel("release")
	selDrain := sel("drain")
	selStrUTF8 := sel("stringWithUTF8String:")
	selDateAfter := sel("dateWithTimeIntervalSinceNow:")
	selNextEvent := sel("nextEventMatchingMask:untilDate:inMode:dequeue:")
	selSendEvent := sel("sendEvent:")
	selUpdateWins := sel("updateWindows")
	selIsVisible := sel("isVisible")
	selFrame := sel("frame")
	selBounds := sel("bounds")
	selConvertRect := sel("convertRect:toView:")
	selSetFrame := sel("setFrame:display:")
	selSetFrameAnim := sel("setFrame:display:animate:")
	selSetAlpha := sel("setAlphaValue:")
	selSetString := sel("setStringValue:")
	selSetContents := sel("setContents:")
	selInitFile := sel("initWithContentsOfFile:")
	selCGImage := sel("CGImageForProposedRect:context:hints:")
	selMouseLoc := sel("mouseLocation")
	selEvType := sel("type")
	selEvWin := sel("window")
	selEvLoc := sel("locationInWindow")
	selEvClicks := sel("clickCount")
	selEvScrollDY := sel("scrollingDeltaY")
	selEvPrecise := sel("hasPreciseScrollingDeltas")
	selEvMag := sel("magnification")

	pool0 := objc.Send[objc.ID](objc.Send[objc.ID](objc.ID(clsPool), selAlloc), selInit)
	app := ensureAccessoryApp()
	if app == 0 {
		if pool0 != 0 {
			pool0.Send(selDrain)
		}
		<-ctx.Done()
		return
	}
	app.Send(sel("finishLaunching"))

	vdBounds := cg.displayBounds(dispID)
	dispW, dispH := vdBounds.W, vdBounds.H
	if dispW <= 0 || dispH <= 0 {
		dispW, dispH = mainBounds.W, mainBounds.H
	}
	if dispW <= 0 || dispH <= 0 {
		dispW, dispH = defaultVirtualDisplayWidth, defaultVirtualDisplayHeight
	}
	screenW, screenH := mainBounds.W, mainBounds.H
	if screenW <= 0 || screenH <= 0 {
		mb := cg.displayBounds(cg.mainDisplayID())
		screenW, screenH = mb.W, mb.H
	}
	aspect := pipAspect(dispW, dispH)
	minW, maxW := pipWidthBounds(screenW, screenH, aspect)
	ix, iy, iw, ih := pipInitialFrame(0, 0, screenW, screenH, aspect, loadSavedPiPFrame(sessionDir))

	ui, ok := buildPiPWindow(cgRect{X: ix, Y: iy, W: iw, H: ih}, dispW, dispH, minW, maxW, aspect)
	if !ok {
		if pool0 != 0 {
			pool0.Send(selDrain)
		}
		<-ctx.Done()
		return
	}
	panel := ui.panel
	defer func() {
		if ui.vLayer != 0 {
			objc.Send[uintptr](ui.vLayer, selSetContents, uintptr(0))
		}
		panel.Send(sel("close"))
		panel.Send(selRelease)
	}()

	panel.Send(sel("orderFrontRegardless"))
	if pool0 != 0 {
		pool0.Send(selDrain)
	}

	modeStr := objc.Send[objc.ID](
		objc.Send[objc.ID](objc.ID(clsStr), selAlloc),
		sel("initWithUTF8String:"),
		"kCFRunLoopDefaultMode",
	)
	defer modeStr.Send(selRelease)

	// Asynchronous direct CGImage capture channel (at most 1 frame buffered; older unread frames released).
	frames := make(chan uintptr, 1)
	defer func() {
		for {
			select {
			case img := <-frames:
				if img != 0 {
					cg.imageRelease(img)
				}
			default:
				return
			}
		}
	}()

	fallbackPath := filepath.Join(sessionDir, "pip-live.jpg")
	defer os.Remove(fallbackPath)

	var capturing atomic.Bool
	lastCapture := time.Time{}
	var lastFallbackMod time.Time

	setChromeAlpha := func(a float64) {
		for _, id := range []objc.ID{ui.tlPill, ui.trPill, ui.btnClose, ui.btnZoom} {
			if id != 0 {
				objc.Send[uintptr](id, selSetAlpha, a)
			}
		}
	}

	updateBadge := func(curW float64) {
		if ui.badgeLbl == 0 {
			return
		}
		txt := fmt.Sprintf("虚拟屏 · %d%%", pipZoomPercent(curW, dispW))
		if s := objc.Send[objc.ID](objc.ID(clsStr), selStrUTF8, txt); s != 0 {
			objc.Send[uintptr](ui.badgeLbl, selSetString, s)
		}
	}

	chromeAlpha := 1.0
	revealUntil := time.Now().Add(1500 * time.Millisecond)
	lastRect := cgRect{X: ix, Y: iy, W: iw, H: ih}
	lastPct := pipZoomPercent(iw, dispW)
	dirtyFrame := false
	dirtyAt := time.Time{}

	applyResize := func(reqW float64, animate bool) {
		cur := objc.Send[cgRect](panel, selFrame)
		nx, ny, nw, nh := pipResizeAnchored(cur.X, cur.Y, cur.W, cur.H, reqW, 0, 0, screenW, screenH, aspect)
		target := cgRect{X: nx, Y: ny, W: nw, H: nh}
		if animate {
			objc.Send[uintptr](panel, selSetFrameAnim, target, true, true)
		} else {
			objc.Send[uintptr](panel, selSetFrame, target, true)
		}
		updateBadge(nw)
		revealUntil = time.Now().Add(1100 * time.Millisecond)
		dirtyFrame = true
		dirtyAt = time.Now()
	}

	hitButton := func(btn objc.ID, loc cgPoint) bool {
		if btn == 0 {
			return false
		}
		b := objc.Send[cgRect](btn, selBounds)
		r := objc.Send[cgRect](btn, selConvertRect, b, objc.ID(0))
		return loc.X >= r.X-2 && loc.X <= r.X+r.W+2 && loc.Y >= r.Y-2 && loc.Y <= r.Y+r.H+2
	}

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		pool := objc.Send[objc.ID](objc.Send[objc.ID](objc.ID(clsPool), selAlloc), selInit)

		// Drain all pending input events promptly for smooth resize/drag/scroll responsiveness.
		waitSec := 0.035
		for {
			until := objc.Send[objc.ID](objc.ID(clsDate), selDateAfter, waitSec)
			ev := objc.Send[objc.ID](app, selNextEvent, ^uint64(0), until, modeStr, true)
			if ev == 0 {
				break
			}
			waitSec = 0
			handled := false
			if objc.Send[objc.ID](ev, selEvWin) == panel {
				switch objc.Send[uint64](ev, selEvType) {
				case nsEventMagnify:
					mag := objc.Send[float64](ev, selEvMag)
					cur := objc.Send[cgRect](panel, selFrame)
					applyResize(cur.W*(1.0+mag), false)
					handled = true
				case nsEventScrollWheel:
					dy := objc.Send[float64](ev, selEvScrollDY)
					step := dy * 18.0
					if objc.Send[bool](ev, selEvPrecise) {
						step = dy * 1.4
					}
					if math.Abs(step) >= 0.5 {
						cur := objc.Send[cgRect](panel, selFrame)
						applyResize(cur.W+step, false)
					}
					handled = true
				case nsEventLeftMouseDown:
					loc := objc.Send[cgPoint](ev, selEvLoc)
					if hitButton(ui.btnZoom, loc) {
						cur := objc.Send[cgRect](panel, selFrame)
						applyResize(pipNextPresetWidth(cur.W, screenW, screenH, aspect), true)
						handled = true
					}
				case nsEventLeftMouseUp:
					if objc.Send[int64](ev, selEvClicks) == 2 {
						loc := objc.Send[cgPoint](ev, selEvLoc)
						if !hitButton(ui.btnClose, loc) && !hitButton(ui.btnZoom, loc) {
							cur := objc.Send[cgRect](panel, selFrame)
							applyResize(pipNextPresetWidth(cur.W, screenW, screenH, aspect), true)
							handled = true
						}
					}
				}
			}
			if !handled {
				objc.Send[uintptr](app, selSendEvent, ev)
			}
		}
		app.Send(selUpdateWins)

		if !objc.Send[bool](panel, selIsVisible) {
			if pool != 0 {
				pool.Send(selDrain)
			}
			return
		}

		now := time.Now()
		cur := objc.Send[cgRect](panel, selFrame)
		if math.Abs(cur.W-lastRect.W) >= 0.5 || math.Abs(cur.X-lastRect.X) >= 0.5 || math.Abs(cur.Y-lastRect.Y) >= 0.5 {
			if pct := pipZoomPercent(cur.W, dispW); pct != lastPct {
				lastPct = pct
				updateBadge(cur.W)
			}
			if math.Abs(cur.W-lastRect.W) >= 0.5 {
				revealUntil = now.Add(900 * time.Millisecond)
			}
			lastRect = cur
			dirtyFrame = true
			dirtyAt = now
		}
		if dirtyFrame && now.Sub(dirtyAt) >= 400*time.Millisecond {
			dirtyFrame = false
			savePiPFrame(sessionDir, cur.X, cur.Y, cur.W)
		}

		// Hover auto-hide for traffic lights and frosted badges.
		mouse := objc.Send[cgPoint](objc.ID(clsEvent), selMouseLoc)
		hovered := mouse.X >= cur.X-4 && mouse.X <= cur.X+cur.W+4 && mouse.Y >= cur.Y-4 && mouse.Y <= cur.Y+cur.H+4
		targetAlpha := 0.0
		if hovered || now.Before(revealUntil) {
			targetAlpha = 1.0
		}
		if math.Abs(chromeAlpha-targetAlpha) > 0.01 {
			if chromeAlpha < targetAlpha {
				chromeAlpha = math.Min(1.0, chromeAlpha+0.25)
			} else {
				chromeAlpha = math.Max(0.0, chromeAlpha-0.12)
			}
			setChromeAlpha(chromeAlpha)
		}

		// Live direct-memory virtual display capture (~9 FPS, zero disk I/O).
		if ui.vLayer != 0 {
			select {
			case img := <-frames:
				if img != 0 {
					objc.Send[uintptr](ui.vLayer, selSetContents, img)
					cg.imageRelease(img)
				}
			default:
			}
		}

		if now.Sub(lastCapture) >= 110*time.Millisecond && capturing.CompareAndSwap(false, true) {
			lastCapture = now
			if cg.windowImage != nil {
				b := cg.displayBounds(dispID)
				if b.W > 0 && b.H > 0 {
					if math.Abs(b.W-dispW) > 1 || math.Abs(b.H-dispH) > 1 {
						dispW, dispH = b.W, b.H
						aspect = pipAspect(dispW, dispH)
						minW, maxW = pipWidthBounds(screenW, screenH, aspect)
						objc.Send[uintptr](panel, sel("setContentAspectRatio:"), cgSize{W: dispW, H: dispH})
						objc.Send[uintptr](panel, sel("setContentMinSize:"), cgSize{W: minW, H: math.Round(minW / aspect)})
						objc.Send[uintptr](panel, sel("setContentMaxSize:"), cgSize{W: maxW, H: math.Round(maxW / aspect)})
					}
					go func(rect cgRect) {
						defer capturing.Store(false)
						img := cg.windowImage(rect, cgWindowListOptionOnScreenOnly, 0, 0)
						if img == 0 {
							return
						}
						select {
						case old := <-frames:
							if old != 0 {
								cg.imageRelease(old)
							}
						default:
						}
						frames <- img
					}(b)
				} else {
					capturing.Store(false)
				}
			} else {
				go func() {
					defer capturing.Store(false)
					captureVDispPreviewFallback(dispID, fallbackPath)
				}()
			}
		}

		if cg.windowImage == nil && ui.vLayer != 0 {
			if fi, err := os.Stat(fallbackPath); err == nil && fi.ModTime().After(lastFallbackMod) {
				lastFallbackMod = fi.ModTime()
				if nsPath := objc.Send[objc.ID](objc.ID(clsStr), selStrUTF8, fallbackPath); nsPath != 0 {
					nsImg := objc.Send[objc.ID](objc.Send[objc.ID](objc.ID(clsImg), selAlloc), selInitFile, nsPath)
					if nsImg != 0 {
						if cgImg := objc.Send[uintptr](nsImg, selCGImage, uintptr(0), uintptr(0), uintptr(0)); cgImg != 0 {
							objc.Send[uintptr](ui.vLayer, selSetContents, cgImg)
						}
						nsImg.Send(selRelease)
					}
				}
			}
		}

		if pool != 0 {
			pool.Send(selDrain)
		}
	}
}

func captureVDispPreviewFallback(dispID uint32, dstPath string) {
	b, err := NewNativeBackend()
	if err != nil {
		return
	}
	displays, err := b.Displays()
	if err != nil {
		return
	}
	idx := -1
	for _, d := range displays {
		if d.ID == dispID {
			idx = d.Index
			break
		}
	}
	if idx < 0 {
		return
	}
	tmp := dstPath + ".tmp.jpg"
	cmd := exec.Command("/usr/sbin/screencapture", "-x", "-t", "jpg", "-D", fmt.Sprintf("%d", idx+1), tmp)
	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmp)
		return
	}
	_ = os.Rename(tmp, dstPath)
}
