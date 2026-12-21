//go:build darwin

package icu

import (
	"math"
	"os"
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
)

var darwinMainQueue = make(chan func())

func init() {
	runtime.LockOSThread()
}

func TestMain(m *testing.M) {
	done := make(chan int, 1)
	go func() {
		done <- m.Run()
	}()
	for {
		select {
		case fn := <-darwinMainQueue:
			fn()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func runOnDarwinMain(fn func()) {
	done := make(chan struct{})
	darwinMainQueue <- func() {
		defer close(done)
		fn()
	}
	<-done
}

func TestBuildPiPWindowOffscreen(t *testing.T) {
	var skipMsg, failMsg string
	runOnDarwinMain(func() {
		if _, err := loadVDispAPI(); err != nil {
			skipMsg = "AppKit unavailable: " + err.Error()
			return
		}
		app := ensureAccessoryApp()
		if app == 0 {
			skipMsg = "NSApplication unavailable"
			return
		}
		sel := objc.RegisterName
		aspect := pipAspect(1710, 1112)
		minW, maxW := pipWidthBounds(1710, 1112, aspect)
		ui, ok := buildPiPWindow(cgRect{X: 1270, Y: 48, W: 420, H: 273}, 1710, 1112, minW, maxW, aspect)
		if !ok || ui.panel == 0 || ui.vLayer == 0 || ui.trPill == 0 || ui.badgeLbl == 0 {
			failMsg = "buildPiPWindow failed"
			return
		}
		defer func() {
			ui.panel.Send(sel("close"))
			ui.panel.Send(sel("release"))
		}()

		if objc.Send[bool](ui.panel, sel("isVisible")) {
			failMsg = "offscreen test window should not be visible"
			return
		}
		if objc.Send[bool](ui.panel, sel("canBecomeKeyWindow")) {
			failMsg = "PiP panel must not become key window (prevents WindowServer keyThief focus theft)"
			return
		}
		if objc.Send[bool](ui.panel, sel("canBecomeMainWindow")) {
			failMsg = "PiP panel must not become main window"
			return
		}
		if !objc.Send[bool](ui.panel, sel("becomesKeyOnlyIfNeeded")) {
			failMsg = "PiP panel should set becomesKeyOnlyIfNeeded=true"
			return
		}

		fr := objc.Send[cgRect](ui.panel, sel("frame"))
		if math.Abs(fr.W-420) > 1.5 || math.Abs(fr.H-273) > 1.5 {
			failMsg = "unexpected panel frame (want 420x273 exact aspect)"
			return
		}
		rvFr := objc.Send[cgRect](ui.rootView, sel("frame"))
		if math.Abs(rvFr.W-420) > 1.5 || math.Abs(rvFr.H-273) > 1.5 {
			failMsg = "unexpected rootView frame (want 420x273)"
			return
		}

		objc.Send[uintptr](ui.panel, sel("setFrame:display:"), cgRect{X: 1130, Y: 48, W: 560, H: 364}, false)
		fr2 := objc.Send[cgRect](ui.panel, sel("frame"))
		if math.Abs(fr2.W-560) > 1.5 || math.Abs(fr2.H-364) > 1.5 {
			failMsg = "resized panel frame mismatch, want 560x364"
			return
		}
		if ui.btnZoom != 0 {
			zb := objc.Send[cgRect](ui.btnZoom, sel("bounds"))
			zr := objc.Send[cgRect](ui.btnZoom, sel("convertRect:toView:"), zb, objc.ID(0))
			if zr.W <= 0 || zr.H <= 0 {
				failMsg = "unexpected zoom button window rect"
				return
			}
		}
		_ = objc.Send[cgPoint](objc.ID(objc.GetClass("NSEvent")), sel("mouseLocation"))
	})
	if skipMsg != "" {
		t.Skip(skipMsg)
	}
	if failMsg != "" {
		t.Fatal(failMsg)
	}
}

func TestBackgroundContextMenuSkipsModalAXShowMenu(t *testing.T) {
	var skipMsg, failMsg string
	runOnDarwinMain(func() {
		if _, err := loadVDispAPI(); err != nil {
			skipMsg = "AppKit unavailable: " + err.Error()
			return
		}
		before := frontPID()
		// Bound PID (-999) differs from frontPID(), modeling a background app such as Zen.
		in := &darwinInput{
			darwinBackend: &darwinBackend{},
			window:        Window{ID: 1, PID: -999, LogicalW: 1200, LogicalH: 800},
			origFront:     before,
		}
		method, ok, err := in.ContextMenu(FloatPoint{X: 300, Y: 300})
		if err != nil || ok || method != "" {
			failMsg = "background ContextMenu must skip modal AXShowMenu to prevent focus theft"
			return
		}
		if after := frontPID(); before > 0 && after != before {
			failMsg = "frontPID changed during background ContextMenu check"
			return
		}
	})
	if skipMsg != "" {
		t.Skip(skipMsg)
	}
	if failMsg != "" {
		t.Fatal(failMsg)
	}
}
