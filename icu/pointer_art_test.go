package icu

import (
	"bytes"
	"image/png"
	"math"
	"testing"
)

// The pointer drawn points where it clicks: its tip is at the hotspot.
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

	hx := int(math.Round((pointerHotX + 0.4) * float64(size.X) / pointerSizePt))
	hy := int(math.Round((pointerHotY + 0.6) * float64(size.Y) / pointerSizePt))
	_, _, _, ha := img.At(hx, hy).RGBA()
	if ha < 0x8000 {
		t.Fatalf("hotspot (%d,%d) alpha=%#x, want opaque tip", hx, hy, ha)
	}
}
