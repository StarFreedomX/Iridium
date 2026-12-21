package icu

import "testing"

func TestPiPLayoutAndPresets(t *testing.T) {
	const sw, sh = 1710.0, 1112.0
	aspect := pipAspect(sw, sh)

	x, y, w, h := pipInitialFrame(0, 0, sw, sh, aspect, nil)
	if w != 420 || h != 273 {
		t.Fatalf("initial size = %.0fx%.0f, want 420x273", w, h)
	}
	if x != sw-420-20 || y != 48 {
		t.Fatalf("initial origin = (%.0f,%.0f), want (%.0f,48)", x, y, sw-440)
	}

	// Bottom-right anchored resize keeps right and bottom edges pinned.
	rightEdge := x + w
	nx, ny, nw, nh := pipResizeAnchored(x, y, w, h, 640, 0, 0, sw, sh, aspect)
	if nw != 640 || nh != 416 {
		t.Fatalf("resized = %.0fx%.0f, want 640x416", nw, nh)
	}
	if nx+nw != rightEdge || ny != y {
		t.Fatalf("bottom-right anchor drifted: got (%.0f,%.0f,%.0f), want right=%.0f y=%.0f", nx, ny, nw, rightEdge, y)
	}

	// Preset cycling: 420 -> 560 -> 840 -> 360 -> 560.
	p1 := pipNextPresetWidth(420, sw, sh, aspect)
	p2 := pipNextPresetWidth(p1, sw, sh, aspect)
	p3 := pipNextPresetWidth(p2, sw, sh, aspect)
	if p1 != 560 || p2 != 840 || p3 != 360 {
		t.Fatalf("preset cycle = (%.0f, %.0f, %.0f), want (560, 840, 360)", p1, p2, p3)
	}

	if pct := pipZoomPercent(427, 1710); pct != 25 {
		t.Fatalf("pipZoomPercent(427, 1710) = %d, want 25", pct)
	}

	dir := t.TempDir()
	sess := dir + "/sess1"
	savePiPFrame(sess, 100, 120, 580)
	saved := loadSavedPiPFrame(sess)
	if saved == nil || saved.X != 100 || saved.Y != 120 || saved.W != 580 {
		t.Fatalf("saved frame roundtrip = %+v", saved)
	}
}
