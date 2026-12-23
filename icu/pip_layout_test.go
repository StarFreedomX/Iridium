package icu

import (
	"math"
	"testing"
)

// The small window stands whole on its screen in the display's shape, keeps the corner it is at as it is
// resized, comes round through its sizes, and is where it was left at the next start.
func TestPiPLayout(t *testing.T) {
	const sw, sh = 1710.0, 1112.0
	aspect := pipAspect(sw, sh)
	fits := func(what string, x, y, w, h float64) {
		t.Helper()
		if x < 0 || y < 0 || x+w > sw || y+h > sh || math.Abs(w/h-aspect) > 0.02 {
			t.Fatalf("%s: %.0fx%.0f at (%.0f, %.0f)", what, w, h, x, y)
		}
	}
	x, y, w, h := pipInitialFrame(0, 0, sw, sh, aspect, nil)
	fits("at first", x, y, w, h)

	nx, ny, nw, nh := pipResizeAnchored(x, y, w, h, w*1.5, 0, 0, sw, sh, aspect)
	fits("larger", nx, ny, nw, nh)
	if nw <= w || nx+nw != x+w || ny != y {
		t.Fatalf("larger: %.0f wide at (%.0f, %.0f), not from its corner", nw, nx, ny)
	}

	first := pipNextPresetWidth(w, sw, sh, aspect)
	sizes := []float64{first}
	for next := pipNextPresetWidth(first, sw, sh, aspect); next != first && len(sizes) < 10; next = pipNextPresetWidth(next, sw, sh, aspect) {
		sizes = append(sizes, next)
	}
	if len(sizes) < 2 || len(sizes) == 10 {
		t.Fatalf("sizes %v", sizes)
	}

	sess := t.TempDir() + "/sess1"
	savePiPFrame(sess, 100, 120, 580)
	x, y, w, h = pipInitialFrame(0, 0, sw, sh, aspect, loadSavedPiPFrame(sess))
	fits("started again", x, y, w, h)
	if x != 100 || y != 120 || w != 580 {
		t.Fatalf("started again: %.0f wide at (%.0f, %.0f)", w, x, y)
	}
}
