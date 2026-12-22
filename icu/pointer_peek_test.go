package icu

import (
	"testing"
	"time"
)

func TestOnPointer(t *testing.T) {
	for _, c := range []struct {
		dx, dy float64
		want   bool
	}{{0, 0, true}, {12, 14, true}, {-15.9, -0.9, true}, {-17, 0, false}, {0, -2, false}, {16, 10, false}, {10, 31, false}, {120, 90, false}} {
		if got := onPointer(c.dx, c.dy); got != c.want {
			t.Errorf("onPointer(%v, %v) = %v, want %v", c.dx, c.dy, got, c.want)
		}
	}
}

func TestNextFieldText(t *testing.T) {
	for name, c := range map[string]struct {
		cur         string
		loc, length int64
		known, all  bool
		want        string
		caret       int64
	}{
		"selection told":        {"darwin", 0, 6, true, false, "new", 3},
		"caret told":            {"darwin", 3, 0, true, false, "darnewwin", 6},
		"none told: at the end": {"darwin", 0, 0, false, false, "darwinnew", -1},
		"none told, all":        {"darwin", 0, 0, false, true, "new", -1},
		"a stale range":         {"ab", 5, 2, true, false, "abnew", -1},
	} {
		if got, caret := nextFieldText(c.cur, c.loc, c.length, c.known, c.all, "new"); got != c.want || caret != c.caret {
			t.Errorf("%s: %q, %d; want %q, %d", name, got, caret, c.want, c.caret)
		}
	}
}

// The patch has no visible edge: solid at the tip, nothing at the rim, and no step on the way.
func TestPatchMask(t *testing.T) {
	const n = 340
	m := patchMask(n)
	if a := m.AlphaAt(n/2, n/2).A; a != 255 {
		t.Errorf("at the tip %d, want 255", a)
	}
	for x := n / 2; x < n-1; x++ {
		a, b := int(m.AlphaAt(x, n/2).A), int(m.AlphaAt(x+1, n/2).A)
		if b > a || a-b > 4 {
			t.Fatalf("from %d to %d in one point at %d", a, b, x)
		}
	}
	if a := m.AlphaAt(n-1, n/2).A; a > 1 {
		t.Errorf("at the rim %d, want 0", a)
	}
}

func TestFader(t *testing.T) {
	now := time.Now()
	var f fader
	if v := f.step(true, now); v <= 0 || v >= 1 {
		t.Fatalf("first step %v, want partway", v)
	}
	for range 20 {
		now = now.Add(16 * time.Millisecond)
		f.step(true, now)
	}
	if f.v != 1 {
		t.Fatalf("%v, want 1", f.v)
	}
	for range 20 {
		now = now.Add(16 * time.Millisecond)
		f.step(false, now)
	}
	if f.v != 0 {
		t.Fatalf("%v, want 0", f.v)
	}
}
