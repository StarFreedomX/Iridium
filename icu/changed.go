package icu

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"
)

// What changed since the picture the script's author saw is framed in the new one, unlike any
// mark: thick corners a little outside of it, so that nothing is covered. A page changed all
// over gets no frame, it would point at nothing.

const (
	maxFrames   = 3
	frameShare  = 0.4 // of the picture; more than that is another page
	frameCell   = 8
	frameNear   = 4 // cells
	frameMargin = 6
)

var frameColor = color.RGBA{255, 0, 51, 255}

// changedAreas are the parts of b that differ from a, near ones as one; none when they are too
// many or too much to point at.
func changedAreas(a, b *image.RGBA, but image.Rectangle) []image.Rectangle {
	if a.Rect != b.Rect {
		return nil
	}
	out, area := diffAreas(a, b, but), 0
	for _, r := range out {
		area += rectArea(r)
	}
	if len(out) > maxFrames || float64(area) > frameShare*float64(rectArea(b.Rect)) {
		return nil
	}
	return out
}

// diffAreas are all of them. The two are of one size.
func diffAreas(a, b *image.RGBA, but image.Rectangle) []image.Rectangle {
	w, h := b.Rect.Dx(), b.Rect.Dy()
	cw, ch := (w+frameCell-1)/frameCell, (h+frameCell-1)/frameCell
	hits := make([]uint8, cw*ch)
	for y := range h {
		p, q := a.Pix[y*a.Stride:][:w*4], b.Pix[y*b.Stride:][:w*4]
		for x := range w {
			i := x * 4
			if absInt(int(p[i])-int(q[i])) > pixelDeltaThresh || absInt(int(p[i+1])-int(q[i+1])) > pixelDeltaThresh || absInt(int(p[i+2])-int(q[i+2])) > pixelDeltaThresh {
				if c := y/frameCell*cw + x/frameCell; hits[c] < 255 {
					hits[c]++
				}
			}
		}
	}
	var out []image.Rectangle
	for i := range hits {
		if hits[i] == 0 {
			continue
		}
		box, n := image.Rectangle{}, 0
		stack := []int{i}
		n += int(hits[i])
		hits[i] = 0
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cx, cy := c%cw, c/cw
			box = box.Union(image.Rect(cx, cy, cx+1, cy+1))
			for ny := max(0, cy-frameNear); ny <= min(ch-1, cy+frameNear); ny++ {
				for nx := max(0, cx-frameNear); nx <= min(cw-1, cx+frameNear); nx++ {
					if k := ny*cw + nx; hits[k] > 0 {
						n += int(hits[k])
						hits[k] = 0
						stack = append(stack, k)
					}
				}
			}
		}
		r := image.Rect(box.Min.X*frameCell, box.Min.Y*frameCell, box.Max.X*frameCell, box.Max.Y*frameCell).Intersect(b.Rect)
		bar := r.Dx() <= 2*frameCell && r.Dy() > 4*r.Dx() || r.Dy() <= 2*frameCell && r.Dx() > 12*r.Dy() && r.Max.Y > b.Rect.Max.Y-3*frameCell
		if n < 12 || bar || r.In(but) { // a caret, a scroll bar, or what moves all the time
			continue
		}
		out = append(out, r)
	}
	return out
}

func drawFrames(dst *image.RGBA, areas []image.Rectangle) {
	halo, red := image.NewUniform(color.RGBA{255, 255, 255, 255}), image.NewUniform(frameColor)
	for _, r := range areas {
		r = r.Inset(-frameMargin).Intersect(dst.Rect)
		arm := min(28, r.Dx()/3, r.Dy()/2)
		arm = max(arm, 8)
		for pass, c := range []*image.Uniform{halo, red} {
			t := 5 - 2*pass // the halo shows a pixel on both sides
			o := pass
			bar := func(x0, y0, x1, y1 int) {
				draw.Draw(dst, image.Rect(x0, y0, x1, y1).Intersect(dst.Rect), c, image.Point{}, draw.Src)
			}
			l, u, rr, d := r.Min.X+o, r.Min.Y+o, r.Max.X-o, r.Max.Y-o
			bar(l, u, l+arm, u+t)
			bar(l, u, l+t, u+arm)
			bar(rr-arm, u, rr, u+t)
			bar(rr-t, u, rr, u+arm)
			bar(l, d-t, l+arm, d)
			bar(l, d-arm, l+t, d)
			bar(rr-arm, d-t, rr, d)
			bar(rr-t, d-arm, rr, d)
		}
	}
}

// frameChanges marks what is new in out since the picture last shown to the script's author,
// and says which marks are in it.
func (e *Engine) frameChanges(st *FrameState, out, dst *image.RGBA) string {
	if !e.script || e.shown == nil || e.shownImg == nil || st.ZoomZone != "" {
		return ""
	}
	if a, b := e.shown.Window, st.Window; (a == nil) != (b == nil) || a != nil && a.ID != b.ID {
		return ""
	}
	but := restlessOut(st, out.Rect.Dx())
	if but.Empty() {
		but = restlessOut(e.shown, out.Rect.Dx())
	}
	areas := changedAreas(ResizeMaxWidth(e.shownImg, e.opts.MaxWidth), out, but)
	if len(areas) == 0 {
		return ""
	}
	drawFrames(dst, areas)
	var in []string
	for _, m := range st.Marks {
		c := image.Pt(m.Center.X, m.Center.Y)
		for _, a := range areas {
			if c.In(a) {
				in = append(in, m.Label)
				break
			}
		}
	}
	s := "changed since your last picture: in the red corners"
	if n := len(in); n > 0 && n <= 8 {
		s += ", " + strings.Join(in, " ")
	} else if n > 8 {
		s += fmt.Sprintf(", %s and %d more marks", strings.Join(in[:5], " "), n-5)
	}
	return s
}

// restlessOut is the part of the window that never rests, in a picture of it w wide.
func restlessOut(st *FrameState, w int) image.Rectangle {
	r := st.Restless.toImage()
	fw := max(1, st.CropPx.width())
	if r.Empty() {
		return image.Rectangle{}
	}
	return image.Rect(r.Min.X*w/fw-frameCell, r.Min.Y*w/fw-frameCell, r.Max.X*w/fw+frameCell, r.Max.Y*w/fw+frameCell)
}
