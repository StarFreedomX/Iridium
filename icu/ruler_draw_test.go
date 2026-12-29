package icu

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"math"
	"testing"
)

func TestFrameRulerGeometryAndAlignment(t *testing.T) {
	src := makeUIImage(800, 500, color.RGBA{240, 244, 248, 255}, []image.Rectangle{
		image.Rect(100, 100, 220, 140),
	})
	framed := FrameRuler(src)
	padX, padY := rulerSideX(1), rulerSideY(1)
	if got := framed.Bounds().Size(); got != image.Pt(800+2*padX, 500+2*padY) {
		t.Fatalf("framed size = %v, want (%d,%d)", got, 800+2*padX, 500+2*padY)
	}
	// Content pixels inside the ruler border must be untouched.
	for _, pt := range []image.Point{{0, 0}, {150, 120}, {799, 499}} {
		if framed.RGBAAt(padX+pt.X, padY+pt.Y) != src.RGBAAt(pt.X, pt.Y) {
			t.Fatalf("content pixel %v altered by ruler", pt)
		}
	}
	// Midpoint tick (500) must sit at exact %500,500 pixel aligned with ResolveTarget.
	st := &FrameState{
		Display: Display{LogicalW: 800, LogicalH: 500, PixelW: 800, PixelH: 500, Scale: 1},
		CropPx:  Rect{X2: 800, Y2: 500},
		OutSize: Size{W: 800, H: 500},
	}
	mid, err := ResolveTarget(st, "%500,500", nil)
	if err != nil {
		t.Fatal(err)
	}
	if mid.OutPt.X != rulerCoord(500, 800) || mid.OutPt.Y != rulerCoord(500, 500) {
		t.Fatalf("midpoint mismatch: resolve=%v ruler=(%d,%d)", mid.OutPt, rulerCoord(500, 800), rulerCoord(500, 500))
	}
	if got := framed.RGBAAt(padX+mid.OutPt.X, padY-1); got != rulerMid {
		t.Fatalf("top 500 tick color = %v, want %v", got, rulerMid)
	}
	if got := framed.RGBAAt(padX-1, padY+mid.OutPt.Y); got != rulerMid {
		t.Fatalf("left 500 tick color = %v, want %v", got, rulerMid)
	}
}

func TestCleanModePersistsAndResets(t *testing.T) {
	frame := makeUIImage(2000, 1125, color.RGBA{245, 245, 245, 255}, []image.Rectangle{
		image.Rect(120, 120, 320, 180),
		image.Rect(500, 360, 700, 420),
	})
	fb := &fakeWindowBackend{
		fakeBackend: fakeBackend{
			frames:  []image.Image{frame},
			display: Display{Main: true, LogicalW: 1000, LogicalH: 562.5, PixelW: 2000, PixelH: 1125, Scale: 2},
		},
		wins: []Window{{ID: 11, PID: 110, App: "Canvas", LogicalW: 1000, LogicalH: 562.5}},
	}
	mem := &MemorySession{}
	eng, err := NewEngine(fb, Options{Memory: mem, Format: "png", MaxWidth: 1600})
	if err != nil {
		t.Fatal(err)
	}
	eng.now = true
	ctx := context.Background()

	// Clean shot omits marks and keeps framed width <= MaxWidth so CompressForTurn avoids rescaling.
	eng.SetClean(true)
	res, err := eng.ShotWindow(ctx, "Canvas")
	eng.ClearClean()
	if err != nil {
		t.Fatal(err)
	}
	if res.MarksCount != 0 {
		t.Fatalf("clean shot marks = %d, want 0", res.MarksCount)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(eng.Frame().Marked))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width > 1600 {
		t.Fatalf("framed width %d exceeds MaxWidth 1600", cfg.Width)
	}
	if cfg.Width != res.Out.W+2*rulerSideX(1) {
		t.Fatalf("framed width %d != content %d + ruler %d", cfg.Width, res.Out.W, 2*rulerSideX(1))
	}

	// Subsequent draw inherits clean mode on the same window.
	dres, err := eng.Draw(ctx, []string{"%200,200", "%500,500"}, DrawStyle{})
	if err != nil {
		t.Fatal(err)
	}
	if dres.MarksCount != 0 {
		t.Fatalf("draw after clean shot should stay clean, got marks=%d", dres.MarksCount)
	}

	// Normal shot restores marks.
	eng.SetClean(false)
	mres, err := eng.ShotWindow(ctx, "Canvas")
	eng.ClearClean()
	if err != nil {
		t.Fatal(err)
	}
	if mres.MarksCount < 2 {
		t.Fatalf("normal shot marks = %d, want >= 2", mres.MarksCount)
	}
}

func TestStrokeMathSplineAndShapes(t *testing.T) {
	ctrl := []FloatPoint{{100, 100}, {250, 40}, {400, 160}, {550, 80}}
	open := strokeSpline(ctrl, false)
	if len(open) < 20 {
		t.Fatalf("expected dense spline samples, got %d", len(open))
	}
	// Centripetal Catmull-Rom must pass through every control point.
	for _, cp := range ctrl {
		minDist := math.Inf(1)
		for _, p := range open {
			if d := math.Hypot(p.X-cp.X, p.Y-cp.Y); d < minDist {
				minDist = d
			}
		}
		if minDist > 1e-6 {
			t.Fatalf("spline missed control point %v (minDist=%g)", cp, minDist)
		}
	}

	closed := strokeSpline(ctrl, true)
	if first, last := closed[0], closed[len(closed)-1]; math.Hypot(first.X-last.X, first.Y-last.Y) > 1e-6 {
		t.Fatalf("closed spline did not return to start: first=%v last=%v", first, last)
	}

	oval := strokeOval(300, 200, 120, 60)
	if len(oval) < 25 {
		t.Fatalf("oval samples = %d, want >= 25", len(oval))
	}
	for _, p := range oval {
		v := math.Pow((p.X-300)/120, 2) + math.Pow((p.Y-200)/60, 2)
		if math.Abs(v-1) > 1e-6 {
			t.Fatalf("oval point %v off ellipse (eq=%g)", p, v)
		}
	}
	if math.Hypot(oval[0].X-oval[len(oval)-1].X, oval[0].Y-oval[len(oval)-1].Y) > 1e-6 {
		t.Fatalf("oval not closed: %v vs %v", oval[0], oval[len(oval)-1])
	}
}

func TestDrawCommandsDispatchMouseEvents(t *testing.T) {
	frame := makeUIImage(800, 600, color.RGBA{255, 255, 255, 255}, nil)
	fb := &fakeWindowBackend{
		fakeBackend: fakeBackend{
			frames:  []image.Image{frame},
			display: Display{Main: true, LogicalW: 800, LogicalH: 600, PixelW: 800, PixelH: 600, Scale: 1},
		},
		wins: []Window{{ID: 5, PID: 50, App: "DrawApp", LogicalW: 800, LogicalH: 600}},
	}
	eng, err := NewEngine(fb, Options{Memory: &MemorySession{}, Format: "png", MaxWidth: 800})
	if err != nil {
		t.Fatal(err)
	}
	eng.now = true
	ctx := context.Background()
	if _, err := eng.ShotWindow(ctx, "DrawApp"); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		fn   func() (StepResult, error)
	}{
		{"smooth", func() (StepResult, error) {
			return eng.Draw(ctx, []string{"%200,200", "%500,300", "%800,200"}, DrawStyle{Smooth: true})
		}},
		{"rect", func() (StepResult, error) { return eng.DrawRect(ctx, "%200,200", "%600,500", Press{}) }},
		{"oval", func() (StepResult, error) { return eng.DrawOval(ctx, "%200,200", "%600,500", Press{}) }},
		{"circle", func() (StepResult, error) { return eng.DrawCircle(ctx, "%500,500", "%650,500", Press{}) }},
	} {
		fb.events = nil
		if _, err := tc.fn(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(fb.events) < 10 {
			t.Fatalf("%s: expected continuous drag events, got %d", tc.name, len(fb.events))
		}
		// approach moves to the start point, then press ("left"), continuous "drag" events, release ("left").
		drags := 0
		for _, ev := range fb.events {
			if ev == "drag" {
				drags++
			}
		}
		if drags < 10 || fb.events[len(fb.events)-1] != "left" {
			t.Fatalf("%s: unexpected event sequence: drags=%d first=%q last=%q", tc.name, drags, fb.events[0], fb.events[len(fb.events)-1])
		}
	}
}
