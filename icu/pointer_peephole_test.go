package icu

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestPeepholeRadiusCurveAndDamping(t *testing.T) {
	if got := peepholeTargetRadius(80, false); got != 0 {
		t.Fatalf("unoccluded window must stay closed, got radius %.2f", got)
	}
	if got := peepholeTargetRadius(peepholeOuterDistPt, true); got != 0 {
		t.Fatalf("at outer threshold %.0fpt radius = %.2f, want 0", peepholeOuterDistPt, got)
	}
	if got := peepholeTargetRadius(350, true); got != 0 {
		t.Fatalf("beyond outer threshold radius = %.2f, want 0", got)
	}
	if got := peepholeTargetRadius(peepholeInnerDistPt, true); math.Abs(got-peepholeMaxRadiusPt) > 1e-6 {
		t.Fatalf("at inner threshold radius = %.2f, want %.2f", got, peepholeMaxRadiusPt)
	}
	if got := peepholeTargetRadius(10, true); math.Abs(got-peepholeMaxRadiusPt) > 1e-6 {
		t.Fatalf("inside inner threshold radius = %.2f, want %.2f", got, peepholeMaxRadiusPt)
	}

	// Verify monotonic inside-out opening as distance shrinks from 220pt -> 44pt.
	prev := 0.0
	for d := 215.0; d >= 44.0; d -= 15.0 {
		r := peepholeTargetRadius(d, true)
		if r <= prev {
			t.Fatalf("non-monotonic target radius at dist %.1f: got %.2f <= prev %.2f", d, r, prev)
		}
		prev = r
	}

	// Critically-damped step should monotonically approach target without overshoot
	// and retract cleanly back to exact 0.
	cur := 0.0
	for range 60 {
		next := peepholeStepRadius(cur, peepholeMaxRadiusPt, 0.016)
		if next < cur || next > peepholeMaxRadiusPt+1e-6 {
			t.Fatalf("invalid damped opening step: cur=%.2f next=%.2f", cur, next)
		}
		cur = next
	}
	if math.Abs(cur-peepholeMaxRadiusPt) > 0.2 {
		t.Fatalf("damped radius did not converge to %.1f after ~1s: got %.2f", peepholeMaxRadiusPt, cur)
	}
	for range 80 {
		cur = peepholeStepRadius(cur, 0, 0.016)
	}
	if cur != 0 {
		t.Fatalf("damped radius did not snap cleanly back to 0: got %.4f", cur)
	}
}

func TestCompositePeepholeBGRAAndWindowSilhouetteClip(t *testing.T) {
	const n = 200
	// Target window occupies only the right half [80..200) x [0..200) with bright teal pixels.
	winImg := image.NewRGBA(image.Rect(0, 0, 120, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 120; x++ {
			winImg.SetRGBA(x, y, color.RGBA{R: 30, G: 180, B: 220, A: 255})
		}
	}
	src := make([]byte, n*n*4)
	dst := make([]byte, n*n*4)
	rgbaToPremulBGRA(src, n, winImg, 80, 0)

	minX, minY, maxX, maxY := compositePeepholeBGRA(dst, src, n, 100, 100, 60, 1.0, 1.0)
	if minX >= maxX || minY >= maxY {
		t.Fatalf("expected non-empty dirty box, got [%d,%d,%d,%d)", minX, minY, maxX, maxY)
	}

	// Center pixel (100, 100) is inside the window and inside rCore: exact target BGRA.
	ci := (100*n + 100) * 4
	if dst[ci] != 220 || dst[ci+1] != 180 || dst[ci+2] != 30 || dst[ci+3] != 255 {
		t.Fatalf("center BGRA = [%d,%d,%d,%d], want [220,180,30,255]", dst[ci], dst[ci+1], dst[ci+2], dst[ci+3])
	}

	// Pixel at (60, 100) is inside circle radius 60 (dx = -40), but outside target window (x < 80):
	// must remain completely transparent so foreground app is untouched outside target window bounds!
	oi := (100*n + 60) * 4
	if dst[oi+3] != 0 {
		t.Fatalf("outside-window pixel inside aperture must stay transparent, got alpha=%d", dst[oi+3])
	}

	// Pixel inside feathered rim (152, 100 -> dist = 52, between rFeatherIn=44 and rOuter=60):
	// must have intermediate feathered alpha (0 < A < 255).
	fi := (100*n + 152) * 4
	if dst[fi+3] == 0 || dst[fi+3] == 255 {
		t.Fatalf("expected feathered intermediate alpha at dist=52, got %d", dst[fi+3])
	}

	// Pixel outside outer radius (175, 100 -> dist = 75 > 60): completely transparent.
	far := (100*n + 175) * 4
	if dst[far+3] != 0 {
		t.Fatalf("pixel outside radius must have alpha=0, got %d", dst[far+3])
	}

	// Overlay cursor art on top and confirm opaque composite near pointer body.
	art := renderPointerImage(32)
	overlayRGBAOntoBGRA(dst, n, art, 100-4, 100-3, 1.0)
	bi := ((100+10)*n + (100 + 8)) * 4
	if dst[bi+3] != 255 {
		t.Fatalf("expected opaque pointer body pixel after overlay, got alpha=%d", dst[bi+3])
	}

	clearBGRABox(dst, n, minX, minY, maxX, maxY)
	if dst[ci+3] != 0 {
		t.Fatalf("clearBGRABox did not clear center pixel, alpha=%d", dst[ci+3])
	}
}
