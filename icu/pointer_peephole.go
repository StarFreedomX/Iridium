package icu

import (
	"image"
	"math"
)

const (
	// peepholeOuterDistPt is the real-mouse distance (in logical points) within
	// which the X-Ray peephole begins opening around the virtual pointer tip.
	peepholeOuterDistPt = 220.0
	// peepholeInnerDistPt is the real-mouse distance at which the peephole
	// reaches its full aperture.
	peepholeInnerDistPt = 44.0
	// peepholeMaxRadiusPt is the maximum outer radius of the peephole in points.
	peepholeMaxRadiusPt = 170.0
	// peepholeFeatherPt is the soft feathered edge width of the peephole in points.
	peepholeFeatherPt = 16.0
	// peepholeCanvasHalfPt is half the side of the square click-through overlay
	// canvas centered on the virtual pointer tip.
	peepholeCanvasHalfPt = 180.0
	peepholeCanvasSizePt = peepholeCanvasHalfPt * 2.0
)

// peepholeTargetRadius computes the steady-state peephole outer radius (in points)
// for a given real-mouse distance from the virtual pointer tip. When the target
// window is not covered at the pointer tip (occluded == false), it stays closed.
func peepholeTargetRadius(distPt float64, occluded bool) float64 {
	if !occluded || math.IsNaN(distPt) || math.IsInf(distPt, 0) || distPt >= peepholeOuterDistPt {
		return 0
	}
	open := 1.0 - artSmoothstep(peepholeInnerDistPt, peepholeOuterDistPt, distPt)
	return open * peepholeMaxRadiusPt
}

// peepholeStepRadius advances current toward target using critically-damped
// exponential smoothing so the aperture blooms from the pointer tip outward
// and retracts smoothly without overshoot.
func peepholeStepRadius(current, target, dtSec float64) float64 {
	if dtSec <= 0 {
		dtSec = 0.016
	} else if dtSec > 0.1 {
		dtSec = 0.1
	}
	rate := 14.0
	if target > current {
		rate = 18.0
	}
	next := current + (target-current)*(1.0-math.Exp(-rate*dtSec))
	if target == 0 && next < 0.35 {
		return 0
	}
	if math.Abs(target-next) < 0.15 {
		return target
	}
	return next
}

// clearBGRABox zeroes pixels inside [minX..maxX) x [minY..maxY) of a square
// canvasPx x canvasPx 4-byte-per-pixel buffer.
func clearBGRABox(dst []byte, canvasPx, minX, minY, maxX, maxY int) {
	if canvasPx <= 0 || len(dst) < canvasPx*canvasPx*4 {
		return
	}
	minX = max(0, minX)
	minY = max(0, minY)
	maxX = min(canvasPx, maxX)
	maxY = min(canvasPx, maxY)
	if minX >= maxX || minY >= maxY {
		return
	}
	stride := canvasPx * 4
	for y := minY; y < maxY; y++ {
		clear(dst[y*stride+minX*4 : y*stride+maxX*4])
	}
}

// clipBGRAToRect zeroes pixels in buf (canvasPx x canvasPx) that lie outside
// the inclusive-exclusive pixel rectangle [rx0, ry0, rx1, ry1). Used to prevent
// macOS window shadow framing outside kCGWindowBounds from bleeding into the hole.
func clipBGRAToRect(buf []byte, canvasPx, rx0, ry0, rx1, ry1 int) {
	if canvasPx <= 0 || len(buf) < canvasPx*canvasPx*4 {
		return
	}
	cx0 := max(0, min(canvasPx, rx0))
	cy0 := max(0, min(canvasPx, ry0))
	cx1 := max(cx0, min(canvasPx, rx1))
	cy1 := max(cy0, min(canvasPx, ry1))
	if cx0 == 0 && cy0 == 0 && cx1 == canvasPx && cy1 == canvasPx {
		return
	}
	if cx0 >= cx1 || cy0 >= cy1 {
		clear(buf[:canvasPx*canvasPx*4])
		return
	}
	stride := canvasPx * 4
	if cy0 > 0 {
		clear(buf[:cy0*stride])
	}
	if cy1 < canvasPx {
		clear(buf[cy1*stride : canvasPx*stride])
	}
	for y := cy0; y < cy1; y++ {
		row := buf[y*stride : (y+1)*stride]
		if cx0 > 0 {
			clear(row[:cx0*4])
		}
		if cx1 < canvasPx {
			clear(row[cx1*4:])
		}
	}
}

// compositePeepholeBGRA writes a radially feathered X-Ray peephole centered at
// (cx, cy) into dstBGRA from srcBGRA (both canvasPx x canvasPx premultiplied
// little-endian BGRA). Assumes dstBGRA has already been cleared over any prior
// dirty box. Returns the newly painted dirty bounding box [minX, minY, maxX, maxY).
func compositePeepholeBGRA(dstBGRA, srcBGRA []byte, canvasPx int, cx, cy, radiusPx, scale, globalAlpha float64) (minX, minY, maxX, maxY int) {
	nBytes := canvasPx * canvasPx * 4
	if canvasPx <= 0 || len(dstBGRA) < nBytes || len(srcBGRA) < nBytes || radiusPx < 1.0 || globalAlpha <= 0.002 {
		return 0, 0, 0, 0
	}
	if scale <= 0 {
		scale = 1.0
	}
	globalAlpha = artClamp(globalAlpha, 0, 1)

	rOuter := radiusPx
	feather := math.Min(peepholeFeatherPt*scale, rOuter*0.42)
	if feather < 1.5*scale {
		feather = math.Min(rOuter, 1.5*scale)
	}
	rFeatherIn := math.Max(0, rOuter-feather)
	shadowBand := math.Min(11.0*scale, math.Max(2.0*scale, rFeatherIn*0.38))
	rCore := math.Max(0, rFeatherIn-shadowBand)

	rOuter2 := rOuter * rOuter
	rCore2 := rCore * rCore
	crestHalf := 1.8 * scale

	minX = max(0, int(math.Floor(cx-rOuter-1)))
	minY = max(0, int(math.Floor(cy-rOuter-1)))
	maxX = min(canvasPx, int(math.Ceil(cx+rOuter+1)))
	maxY = min(canvasPx, int(math.Ceil(cy+rOuter+1)))

	fullAlpha := globalAlpha >= 0.999
	ga255 := uint32(math.Round(globalAlpha * 255.0))
	stride := canvasPx * 4

	for y := minY; y < maxY; y++ {
		dy := (float64(y) + 0.5) - cy
		dy2 := dy * dy
		rowOff := y * stride
		for x := minX; x < maxX; x++ {
			dx := (float64(x) + 0.5) - cx
			d2 := dx*dx + dy2
			if d2 >= rOuter2 {
				continue
			}
			i := rowOff + x*4
			sa := srcBGRA[i+3]
			if sa == 0 {
				continue
			}
			sb, sg, sr := srcBGRA[i], srcBGRA[i+1], srcBGRA[i+2]

			// Fast interior path (~78% of circle pixels): zero Sqrt, direct copy.
			if d2 <= rCore2 {
				if fullAlpha {
					dstBGRA[i], dstBGRA[i+1], dstBGRA[i+2], dstBGRA[i+3] = sb, sg, sr, sa
				} else {
					dstBGRA[i] = byte((uint32(sb)*ga255 + 127) / 255)
					dstBGRA[i+1] = byte((uint32(sg)*ga255 + 127) / 255)
					dstBGRA[i+2] = byte((uint32(sr)*ga255 + 127) / 255)
					dstBGRA[i+3] = byte((uint32(sa)*ga255 + 127) / 255)
				}
				continue
			}

			dist := math.Sqrt(d2)
			maskA := 1.0
			if dist > rFeatherIn {
				maskA = artSmoothstep(rOuter, rFeatherIn, dist)
			}
			maskA *= globalAlpha
			if maskA <= 0.002 {
				continue
			}

			// Recessed portal inner shadow + subtle sakura-pearl rim highlight so the
			// aperture boundary reads clearly against both dark and light foreground apps.
			shade := 1.0
			if shadowBand > 0 {
				prox := 1.0 - math.Abs(dist-rFeatherIn)/shadowBand
				if prox > 0 {
					shade = 1.0 - 0.22*prox*prox
				}
			}
			crest := 1.0 - math.Abs(dist-rFeatherIn)/crestHalf
			rimGlow := 0.0
			if crest > 0 {
				rimGlow = 0.26 * crest * crest
			}

			af := float64(sa) / 255.0
			// Un-premultiply only on the narrow rim band, apply shade & rim highlight, then re-premultiply.
			invA := 1.0 / af
			rf := artClamp((float64(sr)*invA)*shade*(1.0-rimGlow)+255.0*rimGlow, 0, 255)
			gf := artClamp((float64(sg)*invA)*shade*(1.0-rimGlow)+186.0*rimGlow, 0, 255)
			bf := artClamp((float64(sb)*invA)*shade*(1.0-rimGlow)+216.0*rimGlow, 0, 255)

			outA := af * maskA
			dstBGRA[i] = byte(math.Round(bf * outA))
			dstBGRA[i+1] = byte(math.Round(gf * outA))
			dstBGRA[i+2] = byte(math.Round(rf * outA))
			dstBGRA[i+3] = byte(math.Round(outA * 255.0))
		}
	}
	return minX, minY, maxX, maxY
}

// rgbaToPremulBGRA copies an *image.RGBA into a square canvasPx x canvasPx
// premultiplied BGRA buffer at destination offset (dstOffX, dstOffY), clearing
// any pixels outside src's bounds.
func rgbaToPremulBGRA(dst []byte, canvasPx int, src *image.RGBA, dstOffX, dstOffY int) {
	nBytes := canvasPx * canvasPx * 4
	if canvasPx <= 0 || len(dst) < nBytes {
		return
	}
	clear(dst[:nBytes])
	if src == nil {
		return
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	x0 := max(0, dstOffX)
	y0 := max(0, dstOffY)
	x1 := min(canvasPx, dstOffX+w)
	y1 := min(canvasPx, dstOffY+h)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	dstStride := canvasPx * 4
	for dy := y0; dy < y1; dy++ {
		sy := b.Min.Y + (dy - dstOffY)
		sRow := src.Pix[(sy-src.Rect.Min.Y)*src.Stride:]
		dRow := dst[dy*dstStride:]
		for dx := x0; dx < x1; dx++ {
			sx := b.Min.X + (dx - dstOffX)
			si := (sx - src.Rect.Min.X) * 4
			di := dx * 4
			sr, sg, sb, sa := sRow[si], sRow[si+1], sRow[si+2], sRow[si+3]
			if sa == 255 {
				dRow[di], dRow[di+1], dRow[di+2], dRow[di+3] = sb, sg, sr, 255
			} else if sa > 0 {
				// image.RGBA in Go standard library is already premultiplied; keep channel swap exact.
				dRow[di], dRow[di+1], dRow[di+2], dRow[di+3] = sb, sg, sr, sa
			}
		}
	}
}

// overlayRGBAOntoBGRA alpha-blends straight-alpha cursor art (from renderPointerImage)
// over a premultiplied BGRA canvas at (ox, oy).
func overlayRGBAOntoBGRA(dst []byte, canvasPx int, art *image.RGBA, ox, oy int, globalAlpha float64) {
	if canvasPx <= 0 || art == nil || len(dst) < canvasPx*canvasPx*4 || globalAlpha <= 0.002 {
		return
	}
	globalAlpha = artClamp(globalAlpha, 0, 1)
	b := art.Bounds()
	stride := canvasPx * 4
	for sy := b.Min.Y; sy < b.Max.Y; sy++ {
		dy := oy + (sy - b.Min.Y)
		if dy < 0 || dy >= canvasPx {
			continue
		}
		dRow := dst[dy*stride:]
		for sx := b.Min.X; sx < b.Max.X; sx++ {
			dx := ox + (sx - b.Min.X)
			if dx < 0 || dx >= canvasPx {
				continue
			}
			c := art.RGBAAt(sx, sy)
			if c.A == 0 {
				continue
			}
			sa := (float64(c.A) / 255.0) * globalAlpha
			if sa <= 0.001 {
				continue
			}
			sr := float64(c.R) * sa
			sg := float64(c.G) * sa
			sb := float64(c.B) * sa

			di := dx * 4
			inv := 1.0 - sa
			dRow[di] = byte(artClamp(math.Round(sb+float64(dRow[di])*inv), 0, 255))
			dRow[di+1] = byte(artClamp(math.Round(sg+float64(dRow[di+1])*inv), 0, 255))
			dRow[di+2] = byte(artClamp(math.Round(sr+float64(dRow[di+2])*inv), 0, 255))
			dRow[di+3] = byte(artClamp(math.Round(sa*255.0+float64(dRow[di+3])*inv), 0, 255))
		}
	}
}
