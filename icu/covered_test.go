package icu

import "testing"

func TestCovered(t *testing.T) {
	win := func(id uint32, x, y, w, h float64) Window {
		return Window{ID: id, OriginX: x, OriginY: y, LogicalW: w, LogicalH: h}
	}
	screen := []Display{{LogicalW: 1000, LogicalH: 800}}
	it := win(1, 100, 100, 400, 300)
	for name, c := range map[string]struct {
		wins []Window
		want bool
	}{
		"in front":           {[]Window{it, win(2, 0, 0, 1000, 800)}, false},
		"under a larger one": {[]Window{win(2, 0, 0, 1000, 800), it}, true},
		"under two halves":   {[]Window{win(2, 0, 0, 300, 800), win(3, 300, 0, 700, 800), it}, true},
		"a gap between them": {[]Window{win(2, 0, 0, 300, 800), win(3, 301, 0, 699, 800), it}, false},
		"a corner shows":     {[]Window{win(2, 101, 101, 899, 699), it}, false},
		"not on the screen":  {[]Window{win(2, 0, 0, 1000, 800)}, false},
		"nothing in front":   {[]Window{it}, false},
	} {
		if got := covered(c.wins, it, screen); got != c.want {
			t.Errorf("%s: covered = %v", name, got)
		}
	}
	// What lies past the edge of the screen shows nowhere.
	edge := win(1, 900, 100, 400, 300)
	if !covered([]Window{win(2, 900, 0, 100, 800), edge}, edge, screen) {
		t.Error("the part on the screen is covered")
	}
	off := win(1, -6000, 0, 100, 100)
	if !covered([]Window{off}, off, screen) {
		t.Error("a window off every display")
	}
}
