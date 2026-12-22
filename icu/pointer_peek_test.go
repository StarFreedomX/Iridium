package icu

import "testing"

func TestOnPointer(t *testing.T) {
	for _, c := range []struct {
		dx, dy float64
		want   bool
	}{{0, 0, true}, {12, 14, true}, {-3.9, -3.3, true}, {-5, 0, false}, {0, -4, false}, {28, 10, false}, {10, 28.6, false}, {120, 90, false}} {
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
