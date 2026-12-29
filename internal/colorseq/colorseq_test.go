package colorseq

import (
	"math"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestPalette(t *testing.T) {
	var p Palette
	used := map[api.Color]bool{"#44aa88": true}
	var prev [3]float64
	for i := range 24 {
		// A sparse set has room for a full gap. Once crowded, only the
		// gap from the preceding draw is guaranteed.
		if i < len(api.Colors) {
			used[api.Colors[i]] = true
		}
		c := p.Next("team", used)
		if norm, ok := api.ParseColor(string(c)); !ok || c != norm || len(c) != 7 || c[0] != '#' {
			t.Fatalf("draw %d: invalid tag %q", i, c)
		}
		lab, _ := ColorToOKLab(c)
		// Quantising to 8-bit RGB rounds L. Gamut clipping can reduce C below 0.10.
		if chroma := math.Hypot(lab[1], lab[2]); lab[0] < 0.598 || lab[0] > 0.782 || chroma < 0.04 || chroma > 0.153 {
			t.Fatalf("draw %d: %s outside palette (L=%.4f C=%.4f)", i, c, lab[0], chroma)
		}
		if i > 0 && oklabDist(lab, prev) < 0.06 {
			t.Fatalf("draw %d: %s too close to previous colour", i, c)
		}
		if i < len(api.Colors) {
			for tag := range used {
				other, _ := ColorToOKLab(tag)
				if oklabDist(lab, other) < 0.06 {
					t.Fatalf("draw %d: %s too close to %s", i, c, tag)
				}
			}
			delete(used, api.Colors[i])
		} else {
			used[c] = true
		}
		prev = lab
	}
}

// Interleaving another scope must not consume this scope's next golden-angle step.
func TestIndependentScopes(t *testing.T) {
	var p Palette
	hue := func(c api.Color) float64 {
		lab, _ := ColorToOKLab(c)
		return math.Atan2(lab[2], lab[1])
	}
	first := hue(p.Next("one", nil))
	p.Next("two", nil)
	second := hue(p.Next("one", nil))
	// Each hue has up to 10 degrees of jitter, plus rounding to sRGB bytes.
	if angle := math.Acos(math.Cos(second-first)) * 180 / math.Pi; math.Abs(angle-137.507764) > 23 {
		t.Fatalf("unexpected step %.1f degrees", angle)
	}
}

func TestColorConflicts(t *testing.T) {
	for _, a := range api.Colors {
		for _, b := range api.Colors {
			if Conflicts(a, map[api.Color]bool{b: true}) != (a == b) {
				t.Fatalf("preset pair %s, %s", a, b)
			}
		}
	}
	used := map[api.Color]bool{"red": true, "#336699": true}
	if !Conflicts("#ee403d", used) || !Conflicts("#33669a", used) || Conflicts("", used) {
		t.Fatal("unexpected custom colour match")
	}
}
