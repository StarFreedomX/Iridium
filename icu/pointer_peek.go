package icu

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"time"
)

// Where the virtual pointer's window is covered, the person's mouse on the
// pointer shows a patch of that window around its tip, fading out toward the
// edge. Pressing and holding shows it over the whole screen, as if every window
// in front of it were gone; letting go goes back at once. What is shown is a
// live picture: no window is raised, no focus moves, and nothing in it takes
// input. The pointer takes the mouse only where the person points right at it,
// only while its window is covered (else there is nothing to show), and, where
// the backend's own input is hit-tested on screen, never while an action is
// under way.
const (
	peekRefresh = 25 * time.Millisecond
	peekRecheck = 150 * time.Millisecond // how often a pointed-at pointer looks again whether its window is covered

	// The patch keeps one size, whatever the mouse does: solid up to the core,
	// then thinning out to nothing at the radius.
	patchRadiusPt = 170.0
	patchCorePt   = 60.0
	patchFade     = 160 * time.Millisecond
)

// onPointer reports whether the mouse at (dx, dy) from the pointer's tip, in
// points, is on the pointer.
func onPointer(dx, dy float64) bool {
	return dx >= -pointerHotX && dy >= -pointerHotY && dx < pointerSizePt-pointerHotX && dy < pointerSizePt-pointerHotY
}

// patchMask is how solid the patch is at each pixel of an n x n square around the tip.
func patchMask(n int) *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, n, n))
	c := float64(n) / 2
	for y := range n {
		for x := range n {
			d := math.Hypot(float64(x)+0.5-c, float64(y)+0.5-c) / c * patchRadiusPt
			m.SetAlpha(x, y, color.Alpha{A: uint8(math.Round(255 * (1 - artSmoothstep(patchCorePt, patchRadiusPt, d))))})
		}
	}
	return m
}

// patchMaskPNG is patchMask as the alpha of a PNG.
func patchMaskPNG(n int) ([]byte, error) {
	m := patchMask(n)
	img := image.NewNRGBA(m.Rect)
	for i, a := range m.Pix {
		img.Pix[4*i+3] = a
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}

// fader is an opacity on its way to 0 or 1.
type fader struct {
	v  float64
	at time.Time
}

func (f *fader) step(on bool, now time.Time) float64 {
	d := min(now.Sub(f.at), 2*peekRefresh).Seconds() / patchFade.Seconds()
	f.at = now
	if !on {
		d = -d
	}
	f.v = artClamp(f.v+d, 0, 1)
	return f.v
}
