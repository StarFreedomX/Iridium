// Package colorseq draws distinct sRGB tags from independent OKLCH sequences.
package colorseq

import (
	"encoding/hex"
	"math"
	"math/rand/v2"
	"sync"

	"github.com/kumoSleeping/iridium/internal/api"
)

// Palette keeps a bounded set of sequences. Its zero value is ready for concurrent use.
type Palette struct {
	mu   sync.Mutex
	seqs map[string]*seq
	keys []string
}

// Conflicts uses the same perceptual distance as the palette, including for presets.
func Conflicts(c api.Color, used map[api.Color]bool) bool {
	lab, ok := ColorToOKLab(c)
	if !ok {
		return false
	}
	for tag, inUse := range used {
		if inUse {
			if other, ok := ColorToOKLab(tag); ok && oklabDist(lab, other) < MinGap {
				return true
			}
		}
	}
	return false
}

// Next advances scope alone, avoiding used colours and the last draw in this scope.
func (p *Palette) Next(scope string, used map[api.Color]bool) api.Color {
	taken := make([][3]float64, 0, len(used))
	for c, inUse := range used {
		if !inUse {
			continue
		}
		if lab, ok := ColorToOKLab(c); ok {
			taken = append(taken, lab)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.seqs == nil {
		p.seqs = make(map[string]*seq)
	}
	q := p.seqs[scope]
	if q == nil {
		if len(p.keys) == maxScopes {
			delete(p.seqs, p.keys[0])
			p.keys = p.keys[1:]
		}
		q = newSeq()
		p.seqs[scope] = q
		p.keys = append(p.keys, scope)
	}
	return q.draw(taken)
}

const (
	goldenAngleDeg = 137.507764
	r2LightStep    = 0.7548777
	r2ChromaStep   = 0.5698403
	lightMin       = 0.60
	lightSpan      = 0.18
	chromaMin      = 0.10
	chromaSpan     = 0.05
	hueJitter      = 10.0
	MinGap         = 0.06
	maxScopes      = 256
)

// Each sequence starts at a random hue and direction. Hue advances by the golden angle
// with jitter, lightness and chroma by the two steps of the R2 sequence.
type seq struct {
	h0, l0, c0, dir float64
	step            int
	hasLast         bool
	lastLab         [3]float64
}

func newSeq() *seq {
	dir := 1.0
	if rand.IntN(2) == 0 {
		dir = -1.0
	}
	return &seq{
		h0:  rand.Float64() * 360,
		l0:  rand.Float64(),
		c0:  rand.Float64(),
		dir: dir,
	}
}

func frac(x float64) float64 { return x - math.Floor(x) }

func (q *seq) at(step int) (api.Color, [3]float64) {
	i := float64(step)
	jitter := rand.Float64()*2*hueJitter - hueJitter
	h := math.Mod(math.Mod(q.h0+q.dir*i*goldenAngleDeg+jitter, 360)+360, 360)
	l := lightMin + lightSpan*frac(q.l0+i*r2LightStep)
	c := chromaMin + chromaSpan*frac(q.c0+i*r2ChromaStep)
	return oklchToHex(l, c, h)
}

// Take the first candidate with enough room. In a crowded palette use the one
// farthest from its nearest neighbour, advancing only to the chosen step.
func (q *seq) draw(taken [][3]float64) api.Color {
	var best api.Color
	var bestLab [3]float64
	bestK, bestDist := 0, -1.0
	for k := range 32 {
		cand, lab := q.at(q.step + k)
		if q.hasLast && oklabDist(lab, q.lastLab) < MinGap {
			continue
		}
		d := minOKLabDist(lab, taken)
		if d > bestDist {
			bestDist, best, bestLab, bestK = d, cand, lab, k
		}
		if d >= MinGap {
			break
		}
	}
	if best == "" {
		best, bestLab = q.at(q.step)
	}
	q.step += bestK + 1
	q.lastLab, q.hasLast = bestLab, true
	return best
}

func oklchLinearRGB(L, c, cosH, sinH float64) (r, g, b float64) {
	a := c * cosH
	bb := c * sinH
	l_ := L + 0.3963377774*a + 0.2158037573*bb
	m_ := L - 0.1055613458*a - 0.0638541728*bb
	s_ := L - 0.0894841775*a - 1.2914855480*bb
	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_
	r = +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	g = -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	b = -0.0041960863*l - 0.7034186147*m + 1.7076147010*s
	return r, g, b
}

func inSRGBGamut(r, g, b float64) bool {
	return r >= 0 && r <= 1 && g >= 0 && g <= 1 && b >= 0 && b <= 1
}

func linearToSRGBByte(u float64) uint8 {
	u = min(1, max(0, u))
	var s float64
	if u <= 0.0031308 {
		s = 12.92 * u
	} else {
		s = 1.055*math.Pow(u, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(min(1, max(0, s)) * 255))
}

// oklchToHex converts OKLCH (L in [0,1], C >= 0, H in degrees) to #rrggbb, binary-searching C back
// onto the sRGB gamut boundary when (L, C, H) overflows sRGB.
func oklchToHex(L, C, H float64) (api.Color, [3]float64) {
	rad := H * math.Pi / 180
	cosH, sinH := math.Cos(rad), math.Sin(rad)
	c := C
	r, g, b := oklchLinearRGB(L, c, cosH, sinH)
	if !inSRGBGamut(r, g, b) {
		lo, hi := 0.0, C
		for range 16 {
			mid := 0.5 * (lo + hi)
			mr, mg, mb := oklchLinearRGB(L, mid, cosH, sinH)
			if inSRGBGamut(mr, mg, mb) {
				lo = mid
			} else {
				hi = mid
			}
		}
		c = lo
		r, g, b = oklchLinearRGB(L, c, cosH, sinH)
	}
	r8, g8, b8 := linearToSRGBByte(r), linearToSRGBByte(g), linearToSRGBByte(b)
	return api.Color("#" + hex.EncodeToString([]byte{r8, g8, b8})), srgbToOKLab(r8, g8, b8)
}

func srgbToOKLab(r8, g8, b8 uint8) [3]float64 {
	lin := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	r, g, b := lin(r8), lin(g8), lin(b8)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

var presetOKLCH = map[api.Color][3]float64{
	api.ColorRed:    {0.63, 0.20, 25},
	api.ColorOrange: {0.70, 0.17, 55},
	api.ColorYellow: {0.80, 0.15, 90},
	api.ColorGreen:  {0.66, 0.16, 150},
	api.ColorBlue:   {0.62, 0.16, 250},
	api.ColorPurple: {0.60, 0.17, 305},
}

// ColorToOKLab converts a preset or custom tag to OKLab. Empty and invalid tags have no colour.
func ColorToOKLab(raw api.Color) ([3]float64, bool) {
	c, ok := api.ParseColor(string(raw))
	if !ok || c == "" {
		return [3]float64{}, false
	}
	if p, isPreset := presetOKLCH[c]; isPreset {
		rad := p[2] * math.Pi / 180
		return [3]float64{p[0], p[1] * math.Cos(rad), p[1] * math.Sin(rad)}, true
	}
	if len(c) == 7 && c[0] == '#' {
		if rgb, err := hex.DecodeString(string(c[1:])); err == nil && len(rgb) == 3 {
			return srgbToOKLab(rgb[0], rgb[1], rgb[2]), true
		}
	}
	return [3]float64{}, false
}

func oklabDist(a, b [3]float64) float64 {
	dl, da, db := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dl*dl + da*da + db*db)
}

func minOKLabDist(lab [3]float64, taken [][3]float64) float64 {
	best := math.Inf(1)
	for _, t := range taken {
		if d := oklabDist(lab, t); d < best {
			best = d
		}
	}
	return best
}
