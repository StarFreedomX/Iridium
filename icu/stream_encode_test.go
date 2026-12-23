package icu

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"
)

func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	return img
}

func TestEncodeDeltaFrameLifecycle(t *testing.T) {
	base := solidRGBA(320, 192, color.RGBA{240, 240, 240, 255})

	// 1. First frame (prev == nil) must be a full keyframe.
	f1, err := EncodeDeltaFrame(nil, base, 65, false)
	if err != nil {
		t.Fatal(err)
	}
	if !f1.Changed || !f1.Full || len(f1.Patches) == 0 {
		t.Fatalf("first frame: %+v", f1)
	}

	// 2. An identical frame carries nothing.
	same := solidRGBA(320, 192, color.RGBA{240, 240, 240, 255})
	f2, err := EncodeDeltaFrame(base, same, 65, false)
	if err != nil {
		t.Fatal(err)
	}
	if f2.Changed || len(f2.Patches) != 0 {
		t.Fatalf("unchanged frame should be skipped: %+v", f2)
	}

	// 3. A local change is a patch over it, less than the frame, decodable as JPEG.
	small := solidRGBA(320, 192, color.RGBA{240, 240, 240, 255})
	draw.Draw(small, image.Rect(64, 64, 128, 96), &image.Uniform{C: color.RGBA{20, 80, 220, 255}}, image.Point{}, draw.Src)
	f3, err := EncodeDeltaFrame(base, small, 65, false)
	if err != nil {
		t.Fatal(err)
	}
	if !f3.Changed || f3.Full || len(f3.Patches) != 1 {
		t.Fatalf("expected single dirty patch, got %+v", f3)
	}
	p := f3.Patches[0]
	if at := image.Rect(p.X, p.Y, p.X+p.W, p.Y+p.H); !image.Rect(64, 64, 128, 96).In(at) || at == base.Bounds() {
		t.Fatalf("unexpected patch rect: %+v", p)
	}
	dec, err := jpeg.Decode(bytes.NewReader(p.Data))
	if err != nil || dec.Bounds().Dx() != p.W || dec.Bounds().Dy() != p.H {
		t.Fatalf("decoded patch mismatch: err=%v bounds=%v", err, dec.Bounds())
	}

	// 4. A frame all new is full.
	large := solidRGBA(320, 192, color.RGBA{30, 30, 30, 255})
	f4, err := EncodeDeltaFrame(base, large, 65, false)
	if err != nil {
		t.Fatal(err)
	}
	if !f4.Changed || !f4.Full {
		t.Fatalf("all new: %+v", f4)
	}
}
