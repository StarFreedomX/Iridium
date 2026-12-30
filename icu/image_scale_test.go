package icu

import (
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/draw"
)

func TestResizeMaxWidthFastIntoRGBAAccuracyAndReuse(t *testing.T) {
	src := image.NewRGBA(image.Rect(10, 20, 10+1872, 20+1170))
	for y := 20; y < 20+1170; y++ {
		for x := 10; x < 10+1872; x++ {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8((x*7 + y*3) & 0xff),
				G: uint8((x*11 + y*5) & 0xff),
				B: uint8((x*13 + y*17) & 0xff),
				A: uint8(128 + ((x + y) & 0x7f)),
			})
		}
	}
	got := ResizeMaxWidthFastInto(nil, src, 1280)
	if got.Rect.Dx() != 1280 || got.Rect.Dy() != 800 {
		t.Fatalf("unexpected size: %v", got.Rect)
	}
	want := image.NewRGBA(got.Rect)
	draw.ApproxBiLinear.Scale(want, want.Bounds(), src, src.Bounds(), draw.Src, nil)
	maxDiff := 0
	for i := range got.Pix {
		d := int(got.Pix[i]) - int(want.Pix[i])
		if d < 0 {
			d = -d
		}
		if d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff > 2 {
		t.Fatalf("RGBA fixed-point bilinear max diff %d > 2", maxDiff)
	}
	reused := ResizeMaxWidthFastInto(got, src, 1280)
	if reused != got {
		t.Fatal("expected destination buffer reuse")
	}
}

func TestResizeMaxWidthRGBAMatchesCatmullRom(t *testing.T) {
	src := image.NewRGBA(image.Rect(10, 20, 10+1872, 20+1170))
	for y := 20; y < 20+1170; y++ {
		for x := 10; x < 10+1872; x++ {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8((x*7 + y*3) & 0xff),
				G: uint8((x*11 + y*5) & 0xff),
				B: uint8((x*13 + y*17) & 0xff),
				A: uint8(128 + ((x + y) & 0x7f)),
			})
		}
	}
	got := ResizeMaxWidth(src, 1280)
	want := image.NewRGBA(got.Rect)
	draw.CatmullRom.Scale(want, want.Bounds(), src, src.Bounds(), draw.Src, nil)
	for i := range got.Pix {
		if got.Pix[i] != want.Pix[i] {
			t.Fatalf("ResizeMaxWidth RGBA byte %d mismatch: got %d want %d", i, got.Pix[i], want.Pix[i])
		}
	}
}
