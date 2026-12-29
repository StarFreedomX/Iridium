package icu

import (
	"context"
	"fmt"
	"math"
	"time"
)

// DrawStyle controls how a continuous canvas stroke connects its control points.
type DrawStyle struct {
	Press  Press
	Smooth bool // Centripetal Catmull-Rom spline passing through every control point.
	Close  bool // Connect the last point back to the first.
}

const (
	drawFrame      = 6 * time.Millisecond // Smooth high-frequency pointer sampling for drawing apps.
	drawStepPt     = 5.0                  // Target spacing between consecutive pointer samples in screen points.
	drawMaxSamples = 260                  // Cap samples per stroke so very long paths stay responsive.
)

// Draw strokes a continuous path through targets without waypoint dwells or drag-threshold jumps.
// Use Smooth for a curved spline through the points and Close to close a polygon or loop.
func (e *Engine) Draw(ctx context.Context, targets []string, style DrawStyle) (StepResult, error) {
	if len(targets) < 2 {
		return StepResult{}, fmt.Errorf("draw needs at least two points")
	}
	if style.Close && style.Smooth && len(targets) < 3 {
		return StepResult{}, fmt.Errorf("draw --smooth --close needs at least three points")
	}
	if err := style.Press.normalize(); err != nil {
		return StepResult{}, err
	}
	if style.Press.Count != 1 {
		return StepResult{}, fmt.Errorf("draw presses once")
	}
	if e.held != nil {
		return StepResult{}, fmt.Errorf("a button is down; up first")
	}

	st, first, disp, win, in, baseThumb, _, track, intercepted, err := e.approach(ctx, targets[0], true, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	defer in.Done()

	ctrl := make([]FloatPoint, 0, len(targets))
	ctrl = append(ctrl, first.Screen)
	lastRes := first
	for _, t := range targets[1:] {
		r, err := e.resolve(st, t, &lastRes.Screen)
		if err != nil {
			return StepResult{}, err
		}
		ctrl = append(ctrl, r.Screen)
		lastRes = r
	}

	var pts []FloatPoint
	if style.Smooth {
		pts = strokeSpline(ctrl, style.Close)
	} else {
		pts = strokePolyline(ctrl, style.Close)
	}
	endTarget := targets[len(targets)-1]
	if style.Close {
		endTarget = targets[0]
		lastRes = first
	}
	return e.runStroke(ctx, disp, win, st, in, baseThumb, track, targets[0], endTarget, lastRes, pts, style.Press)
}

// DrawRect strokes a closed axis-aligned rectangle whose opposite corners are a and b.
func (e *Engine) DrawRect(ctx context.Context, a, b string, p Press) (StepResult, error) {
	if err := p.normalize(); err != nil {
		return StepResult{}, err
	}
	if p.Count != 1 {
		return StepResult{}, fmt.Errorf("draw presses once")
	}
	if e.held != nil {
		return StepResult{}, fmt.Errorf("a button is down; up first")
	}
	st, rA, disp, win, in, baseThumb, _, track, intercepted, err := e.approach(ctx, a, true, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	defer in.Done()

	rB, err := e.resolve(st, b, &rA.Screen)
	if err != nil {
		return StepResult{}, err
	}
	corners := []FloatPoint{
		rA.Screen,
		{X: rB.Screen.X, Y: rA.Screen.Y},
		rB.Screen,
		{X: rA.Screen.X, Y: rB.Screen.Y},
	}
	pts := strokePolyline(corners, true)
	return e.runStroke(ctx, disp, win, st, in, baseThumb, track, a, b, rA, pts, p)
}

// DrawOval strokes a closed ellipse inscribed in the box defined by opposite corners a and b.
func (e *Engine) DrawOval(ctx context.Context, a, b string, p Press) (StepResult, error) {
	if err := p.normalize(); err != nil {
		return StepResult{}, err
	}
	if p.Count != 1 {
		return StepResult{}, fmt.Errorf("draw presses once")
	}
	if e.held != nil {
		return StepResult{}, fmt.Errorf("a button is down; up first")
	}
	st, rA, disp, win, in, baseThumb, _, track, intercepted, err := e.approach(ctx, a, true, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	defer in.Done()

	rB, err := e.resolve(st, b, &rA.Screen)
	if err != nil {
		return StepResult{}, err
	}
	cx := (rA.Screen.X + rB.Screen.X) / 2
	cy := (rA.Screen.Y + rB.Screen.Y) / 2
	rx := math.Abs(rB.Screen.X-rA.Screen.X) / 2
	ry := math.Abs(rB.Screen.Y-rA.Screen.Y) / 2
	if rx < 1 && ry < 1 {
		return StepResult{}, fmt.Errorf("draw oval: corners are identical")
	}
	pts := strokeOval(cx, cy, rx, ry)
	endOut, endPx := screenToPoints(st, pts[len(pts)-1])
	endRes := ResolvedTarget{OutPt: endOut, PixelPt: endPx, Screen: pts[len(pts)-1]}
	return e.runStroke(ctx, disp, win, st, in, baseThumb, track, a, b, endRes, pts, p)
}

// DrawCircle strokes a closed circle centered at center passing through edge.
func (e *Engine) DrawCircle(ctx context.Context, center, edge string, p Press) (StepResult, error) {
	if err := p.normalize(); err != nil {
		return StepResult{}, err
	}
	if p.Count != 1 {
		return StepResult{}, fmt.Errorf("draw presses once")
	}
	if e.held != nil {
		return StepResult{}, fmt.Errorf("a button is down; up first")
	}
	st, rC, disp, win, in, baseThumb, _, track, intercepted, err := e.approach(ctx, center, true, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	defer in.Done()

	rE, err := e.resolve(st, edge, &rC.Screen)
	if err != nil {
		return StepResult{}, err
	}
	rad := math.Hypot(rE.Screen.X-rC.Screen.X, rE.Screen.Y-rC.Screen.Y)
	if rad < 1 {
		return StepResult{}, fmt.Errorf("draw circle: radius is zero")
	}
	startAngle := math.Atan2(rE.Screen.Y-rC.Screen.Y, rE.Screen.X-rC.Screen.X)
	pts := strokeCircle(rC.Screen.X, rC.Screen.Y, rad, startAngle)
	endOut, endPx := screenToPoints(st, pts[len(pts)-1])
	endRes := ResolvedTarget{OutPt: endOut, PixelPt: endPx, Screen: pts[len(pts)-1]}
	return e.runStroke(ctx, disp, win, st, in, baseThumb, track, center, edge, endRes, pts, p)
}

func (e *Engine) runStroke(
	ctx context.Context,
	disp Display,
	win *Window,
	st *FrameState,
	in Input,
	baseThumb []byte,
	track *TrackResult,
	fromTarget, toTarget string,
	endRes ResolvedTarget,
	pts []FloatPoint,
	p Press,
) (StepResult, error) {
	if len(pts) < 2 {
		return StepResult{}, fmt.Errorf("draw: path too short")
	}
	in.Hold(p.Mods)
	defer in.Hold(nil)

	frame := drawFrame
	settle := 16 * time.Millisecond
	if e.now {
		frame, settle = 0, 0
	}
	if len(p.Mods) > 0 && settle > 0 {
		if err := sleepCtx(ctx, 25*time.Millisecond); err != nil {
			return StepResult{}, err
		}
	}
	if err := in.MouseButton(pts[0], p.Button, true, 1); err != nil {
		return StepResult{}, err
	}
	e.showPointer(pts[0], true)
	last := pts[0]
	release := func() { _ = in.MouseButton(last, p.Button, false, 1) }

	if hold := max(p.Hold, settle); hold > 0 {
		if err := sleepCtx(ctx, hold); err != nil {
			release()
			return StepResult{}, err
		}
	}
	for _, pt := range pts[1:] {
		if frame > 0 {
			if err := sleepCtx(ctx, frame); err != nil {
				release()
				return StepResult{}, err
			}
		}
		if err := in.DragMove(pt, p.Button); err != nil {
			release()
			return StepResult{}, err
		}
		last = pt
		e.showPointer(pt, true)
	}
	if err := in.MouseButton(last, p.Button, false, 1); err != nil {
		return StepResult{}, err
	}
	e.showPointer(last, false)

	method := inputMethodOf(in, "mouse")
	act := buildTargetAction("draw", fromTarget, endRes, track)
	act.Target2 = toTarget
	return e.waitAndCommit(ctx, disp, win, win != nil, st, before{thumb: baseThumb}, act, method)
}

// strokePolyline samples a continuous polyline at near-uniform spacing, preserving vertices.
func strokePolyline(ctrl []FloatPoint, closed bool) []FloatPoint {
	if len(ctrl) == 0 {
		return nil
	}
	segs := len(ctrl) - 1
	if closed && len(ctrl) >= 2 {
		segs = len(ctrl)
	}
	totalLen := 0.0
	for i := 0; i < segs; i++ {
		a, b := ctrl[i], ctrl[(i+1)%len(ctrl)]
		totalLen += math.Hypot(b.X-a.X, b.Y-a.Y)
	}
	spacing := drawStepPt
	if totalLen/spacing > drawMaxSamples {
		spacing = totalLen / drawMaxSamples
	}
	out := make([]FloatPoint, 0, min(drawMaxSamples+len(ctrl), int(totalLen/spacing)+len(ctrl)+2))
	out = append(out, ctrl[0])
	for i := 0; i < segs; i++ {
		a, b := ctrl[i], ctrl[(i+1)%len(ctrl)]
		d := math.Hypot(b.X-a.X, b.Y-a.Y)
		if d < 0.5 {
			continue
		}
		n := max(1, int(math.Ceil(d/spacing)))
		for k := 1; k <= n; k++ {
			t := float64(k) / float64(n)
			out = append(out, FloatPoint{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t})
		}
	}
	return out
}

// strokeSpline samples a centripetal Catmull-Rom spline (alpha=0.5) passing through every control point.
func strokeSpline(ctrl []FloatPoint, closed bool) []FloatPoint {
	n := len(ctrl)
	if n <= 2 {
		return strokePolyline(ctrl, closed)
	}
	segs := n - 1
	if closed {
		segs = n
	}
	totalLen := 0.0
	for i := 0; i < segs; i++ {
		a, b := ctrl[i], ctrl[(i+1)%n]
		totalLen += math.Hypot(b.X-a.X, b.Y-a.Y)
	}
	spacing := drawStepPt
	if totalLen/spacing > drawMaxSamples {
		spacing = totalLen / drawMaxSamples
	}

	pt := func(idx int) FloatPoint {
		if closed {
			return ctrl[((idx%n)+n)%n]
		}
		if idx < 0 {
			return FloatPoint{X: 2*ctrl[0].X - ctrl[1].X, Y: 2*ctrl[0].Y - ctrl[1].Y}
		}
		if idx >= n {
			return FloatPoint{X: 2*ctrl[n-1].X - ctrl[n-2].X, Y: 2*ctrl[n-1].Y - ctrl[n-2].Y}
		}
		return ctrl[idx]
	}

	out := make([]FloatPoint, 0, min(drawMaxSamples+n, int(totalLen/spacing)+n+2))
	out = append(out, ctrl[0])
	for i := 0; i < segs; i++ {
		p0, p1, p2, p3 := pt(i-1), pt(i), pt(i+1), pt(i+2)
		d := math.Hypot(p2.X-p1.X, p2.Y-p1.Y)
		if d < 0.5 {
			continue
		}
		steps := max(4, int(math.Ceil(d/spacing)))
		t0 := 0.0
		t1 := t0 + centripetalKnot(p0, p1)
		t2 := t1 + centripetalKnot(p1, p2)
		t3 := t2 + centripetalKnot(p2, p3)
		for k := 1; k <= steps; k++ {
			if k == steps {
				out = append(out, p2)
				continue
			}
			t := t1 + (t2-t1)*float64(k)/float64(steps)
			out = append(out, catmullRomEval(p0, p1, p2, p3, t0, t1, t2, t3, t))
		}
	}
	return out
}

func centripetalKnot(a, b FloatPoint) float64 {
	d := math.Hypot(b.X-a.X, b.Y-a.Y)
	if d < 1e-4 {
		return 1e-2
	}
	return math.Sqrt(d)
}

func catmullRomEval(p0, p1, p2, p3 FloatPoint, t0, t1, t2, t3, t float64) FloatPoint {
	lerp := func(a, b FloatPoint, ta, tb float64) FloatPoint {
		if math.Abs(tb-ta) < 1e-9 {
			return a
		}
		u := (t - ta) / (tb - ta)
		return FloatPoint{X: a.X + (b.X-a.X)*u, Y: a.Y + (b.Y-a.Y)*u}
	}
	a1 := lerp(p0, p1, t0, t1)
	a2 := lerp(p1, p2, t1, t2)
	a3 := lerp(p2, p3, t2, t3)
	b1 := lerp(a1, a2, t0, t2)
	b2 := lerp(a2, a3, t1, t3)
	return lerp(b1, b2, t1, t2)
}

func strokeOval(cx, cy, rx, ry float64) []FloatPoint {
	// Ramanujan perimeter approximation.
	c := math.Pi * (3*(rx+ry) - math.Sqrt((3*rx+ry)*(rx+3*ry)))
	n := max(24, min(180, int(math.Ceil(c/drawStepPt))))
	out := make([]FloatPoint, 0, n+1)
	for i := 0; i <= n; i++ {
		ang := 2 * math.Pi * float64(i) / float64(n)
		out = append(out, FloatPoint{X: cx + rx*math.Cos(ang), Y: cy + ry*math.Sin(ang)})
	}
	return out
}

func strokeCircle(cx, cy, r, startAngle float64) []FloatPoint {
	c := 2 * math.Pi * r
	n := max(24, min(180, int(math.Ceil(c/drawStepPt))))
	out := make([]FloatPoint, 0, n+1)
	for i := 0; i <= n; i++ {
		ang := startAngle + 2*math.Pi*float64(i)/float64(n)
		out = append(out, FloatPoint{X: cx + r*math.Cos(ang), Y: cy + r*math.Sin(ang)})
	}
	return out
}
