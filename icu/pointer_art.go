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
	// pointerArtPx is the backing pixel size: 4x, crisp on Retina.
	pointerArtPx = 128
	// pointerHotX and pointerHotY locate the gem's tip inside the logical 32x32 canvas.
	pointerHotX = 4.0
	pointerHotY = 2.0

	// gemCell is the side of one of the gem's pixels, in points.
	gemCell = 1.5
	// gemTilt turns the gem about its tip to point up and left, its left edge upright, as a mouse arrow does.
	gemTilt = 28 * math.Pi / 180
)

// gem is the pointer: a pixel-art gem, drawn upright here, its tip at the top.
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

// gemAt is the gem's color at a point of the canvas.
func gemAt(x, y float64) (hex uint32, ok bool) {
	sin, cos := math.Sincos(gemTilt)
	dx, dy := (x-pointerHotX)/gemCell, (y-pointerHotY)/gemCell
	col := int(math.Floor(dx*cos - dy*sin + float64(len(gem[0]))/2))
	row := int(math.Floor(dx*sin + dy*cos))
	if row < 0 || row >= len(gem) || col < 0 || col >= len(gem[0]) {
		return 0, false
	}
	hex, ok = gemColors[gem[row][col]]
	return hex, ok
}

// renderPointerImage draws the pointer, in straight color, each pixel the mean
// of what lies under it.
func renderPointerImage(pxSize int) *image.RGBA {
	const ss = 8
	img := image.NewRGBA(image.Rect(0, 0, pxSize, pxSize))
	step := pointerSizePt / float64(pxSize) / ss
	for y := range pxSize {
		for x := range pxSize {
			var r, g, b, n uint32
			for i := range ss * ss {
				hex, ok := gemAt((float64(x*ss+i%ss)+0.5)*step, (float64(y*ss+i/ss)+0.5)*step)
				if !ok {
					continue
				}
				r += hex >> 16 & 0xff
				g += hex >> 8 & 0xff
				b += hex & 0xff
				n++
			}
			if n > 0 {
				img.SetRGBA(x, y, color.RGBA{uint8((r + n/2) / n), uint8((g + n/2) / n), uint8((b + n/2) / n), uint8(n * 255 / (ss * ss))})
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
