package icu

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func TestPointerHotspot(t *testing.T) {
	raw, err := renderPointerPNG()
	if err != nil {
		t.Fatalf("renderPointerPNG failed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	size := img.Bounds().Size()

	// Corners must stay completely transparent so the panel silhouette never clips.
	for _, pt := range [][2]int{{0, 0}, {size.X - 1, 0}, {0, size.Y - 1}, {size.X - 1, size.Y - 1}} {
		_, _, _, a := img.At(pt[0], pt[1]).RGBA()
		if a != 0 {
			t.Fatalf("corner (%d,%d) alpha=%d, want 0", pt[0], pt[1], a)
		}
	}

	// Hotspot tip should land on an opaque part of the cursor tip.
	hx := int(math.Round((pointerHotX + 0.4) * float64(size.X) / pointerSizePt))
	hy := int(math.Round((pointerHotY + 0.6) * float64(size.Y) / pointerSizePt))
	_, _, _, ha := img.At(hx, hy).RGBA()
	if ha < 0x8000 {
		t.Fatalf("hotspot (%d,%d) alpha=%#x, want opaque tip", hx, hy, ha)
	}
}

// The gem lies whole on the canvas, turned about the hotspot, every color in its place.
func TestPointerIsTheGem(t *testing.T) {
	img := renderPointerImage(pointerArtPx)
	k := pointerArtPx / pointerSizePt
	sin, cos := math.Sincos(gemTilt)
	for row, line := range gem {
		if len(line) != len(gem[0]) {
			t.Fatalf("row %q is not %d wide", line, len(gem[0]))
		}
		for col := range line {
			if line[col] == '.' {
				continue
			}
			c, ok := gemColors[line[col]]
			if !ok {
				t.Fatalf("no color for %q", line[col])
			}
			x, y := (float64(col)+0.5-float64(len(line))/2)*gemCell, (float64(row)+0.5)*gemCell
			px, py := int((pointerHotX+x*cos+y*sin)*k), int((pointerHotY-x*sin+y*cos)*k)
			if got, want := img.RGBAAt(px, py), (color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255}); got != want {
				t.Errorf("row %d, column %d at (%d, %d): %v, want %v", row, col, px, py, got, want)
			}
		}
	}
	for i := range pointerArtPx {
		for _, p := range [][2]int{{i, 0}, {0, i}, {i, pointerArtPx - 1}, {pointerArtPx - 1, i}} {
			if img.RGBAAt(p[0], p[1]).A != 0 {
				t.Fatalf("cut off at %v", p)
			}
		}
	}
}
