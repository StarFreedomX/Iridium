// Package imgutil provides pure-stdlib RGBA helpers shared by ipo and ipo-helper.
package imgutil

import (
	"bytes"
	"image"
)

// ShrinkRGBA downscales src using box averaging when width > 0 and width < src.Dx().
func ShrinkRGBA(src *image.RGBA, width int) *image.RGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if width <= 0 || width >= sw {
		return src
	}
	h := max(1, sh*width/sw)
	dst := image.NewRGBA(image.Rect(0, 0, width, h))
	for y := 0; y < h; y++ {
		y0 := y * sh / h
		y1 := max((y+1)*sh/h, y0+1)
		for x := 0; x < width; x++ {
			x0 := x * sw / width
			x1 := max((x+1)*sw/width, x0+1)
			var r, g, b, n int
			for yy := y0; yy < y1; yy++ {
				row := src.Pix[yy*src.Stride+x0*4 : yy*src.Stride+x1*4]
				for i := 0; i < len(row); i += 4 {
					r += int(row[i])
					g += int(row[i+1])
					b += int(row[i+2])
					n++
				}
			}
			o := dst.Pix[y*dst.Stride+x*4:]
			o[0], o[1], o[2], o[3] = byte(r/n), byte(g/n), byte(b/n), 255
		}
	}
	return dst
}

// ScaleRects maps rectangles from (origW, origH) coordinates into (outW, outH) coordinates.
func ScaleRects(rects []image.Rectangle, origW, origH, outW, outH int) []image.Rectangle {
	if len(rects) == 0 {
		return nil
	}
	out := make([]image.Rectangle, 0, len(rects))
	ow := max(1, origW)
	oh := max(1, origH)
	for _, r := range rects {
		x0 := r.Min.X * outW / ow
		y0 := r.Min.Y * outH / oh
		x1 := (r.Max.X*outW + ow - 1) / ow
		y1 := (r.Max.Y*outH + oh - 1) / oh
		x0 = max(0, min(x0, outW))
		y0 = max(0, min(y0, outH))
		x1 = max(x0, min(x1, outW))
		y1 = max(y0, min(y1, outH))
		if x1 > x0 && y1 > y0 {
			out = append(out, image.Rect(x0, y0, x1, y1))
		}
	}
	return out
}

// FramesAlike treats two screenshots as settled when at most 0.15% of sampled
// grid points differ by more than 10 levels on any RGB channel.
func FramesAlike(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	w, h := a.Rect.Dx(), a.Rect.Dy()
	if w <= 0 || h <= 0 || bytes.Equal(a.Pix, b.Pix) {
		return true
	}
	step := max(1, max(w, h)/240)
	total, changed := 0, 0
	for y := 0; y < h; y += step {
		ar := a.Pix[y*a.Stride:]
		br := b.Pix[y*b.Stride:]
		for x := 0; x < w; x += step {
			i := x * 4
			dr := int(ar[i]) - int(br[i])
			dg := int(ar[i+1]) - int(br[i+1])
			db := int(ar[i+2]) - int(br[i+2])
			if dr < 0 {
				dr = -dr
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			total++
			if dr > 10 || dg > 10 || db > 10 {
				changed++
			}
		}
	}
	return total == 0 || changed*10000 <= total*15
}

func clampedBand(bounds image.Rectangle, x0, x1, cy int) image.Rectangle {
	y0 := cy - 44
	if cy >= 64 && y0 < 64 {
		y0 = 64
	}
	return image.Rect(x0, y0, x1, cy+44).Intersect(bounds)
}

// TargetPatchRect returns a wide horizontal band around center (avoiding top status bar clock).
func TargetPatchRect(bounds image.Rectangle, center image.Point) image.Rectangle {
	return clampedBand(bounds, center.X-260, center.X+260, center.Y)
}

// TargetPatchRectForBox returns a wide band spanning the text side of a UI control box
// so full-row controls do not fall solely on blank center padding when a list scrolls.
func TargetPatchRectForBox(bounds, box image.Rectangle) image.Rectangle {
	return clampedBand(bounds, box.Min.X, min(box.Max.X, box.Min.X+560), (box.Min.Y+box.Max.Y)/2)
}

// TargetPatchAt computes a 16x16 box-averaged luma grid over rect inside img.
func TargetPatchAt(img *image.RGBA, rect image.Rectangle) (grid [256]byte, ok bool) {
	rect = rect.Intersect(img.Bounds())
	if rect.Empty() {
		return grid, false
	}
	rw, rh := rect.Dx(), rect.Dy()
	for gy := 0; gy < 16; gy++ {
		y0 := rect.Min.Y + gy*rh/16
		y1 := rect.Min.Y + max((gy+1)*rh/16, gy*rh/16+1)
		if y1 > rect.Max.Y {
			y1 = rect.Max.Y
		}
		for gx := 0; gx < 16; gx++ {
			x0 := rect.Min.X + gx*rw/16
			x1 := rect.Min.X + max((gx+1)*rw/16, gx*rw/16+1)
			if x1 > rect.Max.X {
				x1 = rect.Max.X
			}
			var sum, n int
			for y := y0; y < y1; y++ {
				row := img.Pix[(y-img.Rect.Min.Y)*img.Stride:]
				for x := x0; x < x1; x++ {
					i := (x - img.Rect.Min.X) * 4
					sum += (77*int(row[i]) + 150*int(row[i+1]) + 29*int(row[i+2])) >> 8
					n++
				}
			}
			if n > 0 {
				grid[gy*16+gx] = byte(sum / n)
			}
		}
	}
	return grid, true
}

// PatchChanged returns true when row text/icons shift across columns while tolerating
// a narrow 1-2 column blinking text cursor.
func PatchChanged(a, b [256]byte) bool {
	var bad18, bad26, sum int
	var cols [16]bool
	for i := 0; i < 256; i++ {
		d := int(a[i]) - int(b[i])
		if d < 0 {
			d = -d
		}
		sum += d
		if d > 18 {
			bad18++
			cols[i%16] = true
		}
		if d > 26 {
			bad26++
		}
	}
	activeCols := 0
	for _, c := range cols {
		if c {
			activeCols++
		}
	}
	return (bad18 > 14 && activeCols >= 3) || bad26 > 24 || sum > 16*256
}
