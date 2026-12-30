package icu

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	rulerPadX = 34 // Left/right outer strip width at scale 1 (fits "1000" + gap + tick).
	rulerPadY = 18 // Top/bottom outer strip height at scale 1 (fits 13px font + tick).
)

var (
	rulerBg     = color.RGBA{18, 24, 38, 255}
	rulerBorder = color.RGBA{56, 72, 98, 255}
	rulerTick   = color.RGBA{148, 163, 184, 255}
	rulerMid    = color.RGBA{56, 189, 248, 255}
	rulerText   = color.RGBA{226, 232, 240, 255}
)

func rulerSideX(scale int) int { return rulerPadX * max(1, scale) }
func rulerSideY(scale int) int { return rulerPadY * max(1, scale) }

// FrameRuler wraps src in an outer 0..1000 normalized coordinate ruler matching %x,y targets.
// Nothing inside src is covered: tick 0 aligns to pixel 0 and tick 1000 aligns to W-1 / H-1.
func FrameRuler(src *image.RGBA) *image.RGBA {
	if src == nil {
		return nil
	}
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	scale := markScale(sb)
	padX, padY := rulerSideX(scale), rulerSideY(scale)
	dst := image.NewRGBA(image.Rect(0, 0, w+2*padX, h+2*padY))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(rulerBg), image.Point{}, draw.Src)

	content := image.Rect(padX, padY, padX+w, padY+h)
	draw.Draw(dst, content, src, sb.Min, draw.Src)

	// 1px hairline border framing the screenshot content.
	border := image.NewUniform(rulerBorder)
	draw.Draw(dst, image.Rect(padX-scale, padY-scale, padX+w+scale, padY), border, image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(padX-scale, padY+h, padX+w+scale, padY+h+scale), border, image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(padX-scale, padY, padX, padY+h), border, image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(padX+w, padY, padX+w+scale, padY+h), border, image.Point{}, draw.Src)

	// Top-left corner "%" cue so any reader sees immediately that the scale is %x,y (0..1000).
	drawRulerText(dst, (padX-7*scale)/2, (padY-11*scale)/2, "%", rulerMid, scale)

	// Horizontal ticks & labels (top and bottom strips).
	dstW, dstH := w+2*padX, h+2*padY
	xLabelStep, xTickStep := rulerSteps(w, 46*scale)
	xStep := xTickStep
	if xLabelStep == 100 && w >= 640*scale {
		xStep = 25
	}
	for v := 0; v <= 1000; v += xStep {
		px := padX + rulerCoord(v, w)
		major := v%xLabelStep == 0
		tickLen := 2 * scale
		col := rulerTick
		if major {
			tickLen = 5 * scale
		} else if v%xTickStep == 0 {
			tickLen = 3 * scale
		}
		if v == 500 {
			col = rulerMid
		}
		c := image.NewUniform(col)
		// Top tick (pointing down into content edge) and bottom tick (pointing up).
		draw.Draw(dst, image.Rect(px, padY-tickLen, px+scale, padY), c, image.Point{}, draw.Src)
		draw.Draw(dst, image.Rect(px, padY+h, px+scale, padY+h+tickLen), c, image.Point{}, draw.Src)

		if major {
			lbl := fmt.Sprintf("%d", v)
			lw := len(lbl) * 7 * scale
			tx := max(scale, min(dstW-lw-scale, px-lw/2))
			tc := rulerText
			if v == 500 {
				tc = rulerMid
			}
			drawRulerText(dst, tx, 2*scale, lbl, tc, scale)
			drawRulerText(dst, tx, padY+h+tickLen+scale, lbl, tc, scale)
		}
	}

	// Vertical ticks & labels (left and right strips).
	yLabelStep, yTickStep := rulerSteps(h, 28*scale)
	yStep := yTickStep
	if yLabelStep == 100 && h >= 640*scale {
		yStep = 25
	}
	for v := 0; v <= 1000; v += yStep {
		py := padY + rulerCoord(v, h)
		major := v%yLabelStep == 0
		tickLen := 2 * scale
		col := rulerTick
		if major {
			tickLen = 5 * scale
		} else if v%yTickStep == 0 {
			tickLen = 3 * scale
		}
		if v == 500 {
			col = rulerMid
		}
		c := image.NewUniform(col)
		// Left tick (pointing right) and right tick (pointing left).
		draw.Draw(dst, image.Rect(padX-tickLen, py, padX, py+scale), c, image.Point{}, draw.Src)
		draw.Draw(dst, image.Rect(padX+w, py, padX+w+tickLen, py+scale), c, image.Point{}, draw.Src)

		if major {
			lbl := fmt.Sprintf("%d", v)
			lw := len(lbl) * 7 * scale
			lh := 11 * scale
			ty := max(scale, min(dstH-lh-scale, py-lh/2))
			tc := rulerText
			if v == 500 {
				tc = rulerMid
			}
			drawRulerText(dst, max(scale, padX-tickLen-lw-scale), ty, lbl, tc, scale)
			drawRulerText(dst, padX+w+tickLen+scale, ty, lbl, tc, scale)
		}
	}

	return dst
}

// rulerCoord maps a 0..1000 value onto pixel index 0..dim-1, matching ResolveTarget's %x,y math.
func rulerCoord(v, dim int) int {
	if dim <= 1 {
		return 0
	}
	return int(math.Round(float64(v) / 1000.0 * float64(dim-1)))
}

// rulerSteps picks label and tick intervals in 0..1000 units so labels never collide.
func rulerSteps(dim, minLabelGap int) (labelStep, tickStep int) {
	switch {
	case dim >= minLabelGap*10:
		return 100, 50
	case dim >= minLabelGap*5:
		return 200, 100
	default:
		return 500, 100
	}
}

func drawRulerText(dst *image.RGBA, x, y int, text string, col color.RGBA, scale int) {
	if text == "" {
		return
	}
	tw := len(text) * 7
	th := 13
	tile := image.NewRGBA(image.Rect(0, 0, tw, th))
	d := font.Drawer{Dst: tile, Src: image.NewUniform(col), Face: basicfont.Face7x13, Dot: fixed.P(0, 10)}
	d.DrawString(text)
	ob := dst.Bounds()
	for sy := 0; sy < th; sy++ {
		for sx := 0; sx < tw; sx++ {
			c := tile.RGBAAt(sx, sy)
			if c.A == 0 {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					px, py := x+sx*scale+dx, y+sy*scale+dy
					if px >= ob.Min.X && px < ob.Max.X && py >= ob.Min.Y && py < ob.Max.Y {
						dst.SetRGBA(px, py, c)
					}
				}
			}
		}
	}
}
