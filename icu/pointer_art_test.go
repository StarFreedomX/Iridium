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
	hx := int(math.Round(pointerHotX * float64(size.X) / pointerSizePt))
	hy := int(math.Round(pointerHotY * float64(size.Y) / pointerSizePt))
	_, _, _, ha := img.At(hx, hy).RGBA()
	if ha < 0x8000 {
		t.Fatalf("hotspot (%d,%d) alpha=%#x, want opaque tip", hx, hy, ha)
	}
}

// Every pixel of the gem is one even square of its own color, on Retina too.
func TestPointerIsTheGem(t *testing.T) {
	for _, n := range []int{pointerArtPx, pointerArtPx / 2} {
		img := renderPointerImage(n)
		k := float64(n) / pointerSizePt
		for y := range n {
			for x := range n {
				cx, cy := int(math.Floor((float64(x)/k-gemX)/gemCell)), int(math.Floor((float64(y)/k-gemY)/gemCell))
				var want color.RGBA
				if cy >= 0 && cy < len(gem) && cx >= 0 && cx < len(gem[0]) {
					if c, ok := gemColors[gem[cy][cx]]; ok {
						want = color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255}
					}
				}
				if got := img.RGBAAt(x, y); got != want {
					t.Fatalf("%d px: (%d,%d) is %v, want %v", n, x, y, got, want)
				}
			}
		}
	}
	for _, row := range gem {
		if len(row) != len(gem[0]) {
			t.Errorf("row %q is not %d wide", row, len(gem[0]))
		}
		for i := range row {
			if _, ok := gemColors[row[i]]; !ok && row[i] != '.' {
				t.Errorf("no color for %q", row[i])
			}
		}
	}
}
