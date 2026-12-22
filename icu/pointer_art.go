package icu

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

const (
	// pointerSizePt is the logical display size of the virtual pointer in points.
	pointerSizePt = 32.0
	// pointerArtPx is the backing pixel size: 4x, so a pixel of the gem is whole on Retina.
	pointerArtPx = 128
	// pointerHotX and pointerHotY locate the gem's tip inside the logical 32x32 canvas.
	pointerHotX = 16.0
	pointerHotY = 1.0

	// The gem's top left on the canvas and the side of one of its pixels, in points.
	gemX, gemY = 5.0, 1.0
	gemCell    = 1.5
)

// gem is the pointer: a pixel-art gem standing on its base, its tip at the top.
// A letter is a color of gemColors, a dot is see-through.
var gem = [...]string{
	".......a.......",
	"......abc......",
	"......adc......",
	".....ebfgh.....",
	".....edffh.....",
	"....ijbfkgl....",
	"....idbfkml....",
	"...ijbnfokgp...",
	"...idbnfokmp...",
	"..qjrnnfoosgt..",
	"..qdrnnfoosmt..",
	".qjrnnufvoosgw.",
	".qdrnnufvoosmw.",
	"xdrnnnufvooosmy",
	"xxdzzznffAAAsyy",
	".BBjdzzfAAsgBB.",
	"...BBzdffgBB...",
	"...CDzzfzzeC...",
	".....CDBDC.....",
	"......DzD......",
}

var gemColors = map[byte]uint32{
	'a': 0x5D82DB,
	'b': 0x0723CD,
	'c': 0x7495E2,
	'd': 0x4D88EC,
	'e': 0x3660CD,
	'f': 0x96B1F4,
	'g': 0x6AC4EB,
	'h': 0x6686D8,
	'i': 0x132CCC,
	'j': 0x4D5EC4,
	'k': 0x2641EA,
	'l': 0x4C7FF5,
	'm': 0xDCFEE6,
	'n': 0x4D5AB8,
	'o': 0x7E8CDF,
	'p': 0x3B6CE2,
	'q': 0x02159A,
	'r': 0x2536B8,
	's': 0x5467E0,
	't': 0x1E55D6,
	'u': 0x577CCC,
	'v': 0x4D65FD,
	'w': 0x0D3BB4,
	'x': 0x021079,
	'y': 0x022FA3,
	'z': 0x0E3AA3,
	'A': 0xAEB5EB,
	'B': 0x433580,
	'C': 0x32287E,
	'D': 0x3B47A8,
}

func artClamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

func artSmoothstep(e0, e1, x float64) float64 {
	t := artClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

// renderPointerImage draws the pointer, in straight color. Where a pixel of the
// picture lies over several of the gem's, it is their mean by area.
func renderPointerImage(pxSize int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, pxSize, pxSize))
	perPx := pointerSizePt / float64(pxSize) / gemCell
	// spans is the gem's pixels under picture pixel i along one side, with how much of it each takes.
	type span struct {
		cell int
		part float64
	}
	spans := func(i int, from float64, cells int) (out []span) {
		a := float64(i)*perPx - from/gemCell
		b := a + perPx
		for c := max(0, int(math.Floor(a))); c < cells && float64(c) < b; c++ {
			if part := (min(b, float64(c+1)) - max(a, float64(c))) / perPx; part > 1e-9 {
				out = append(out, span{c, part})
			}
		}
		return out
	}
	for y := range pxSize {
		ys := spans(y, gemY, len(gem))
		for x := range pxSize {
			var r, g, b, a float64
			for _, sx := range spans(x, gemX, len(gem[0])) {
				for _, sy := range ys {
					hex, ok := gemColors[gem[sy.cell][sx.cell]]
					if !ok {
						continue
					}
					w := sx.part * sy.part
					r += w * float64(hex>>16&0xff)
					g += w * float64(hex>>8&0xff)
					b += w * float64(hex&0xff)
					a += w
				}
			}
			if a > 1e-6 {
				img.SetRGBA(x, y, color.RGBA{uint8(math.Round(r / a)), uint8(math.Round(g / a)), uint8(math.Round(b / a)), uint8(math.Round(255 * min(a, 1)))})
			}
		}
	}
	return img
}

// renderPointerPNG encodes the virtual pointer artwork as a 4x PNG.
func renderPointerPNG() ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, renderPointerImage(pointerArtPx)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
