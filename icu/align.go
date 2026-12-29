package icu

import (
	"image"
	"math"
	"slices"
)

// How far a scrolled area has moved is told from its pictures alone, by rows: each row is
// brought down to a few averages across the area, and two pictures are laid over each other
// where most rows with something on them agree. Part of the area may have changed meanwhile (a
// line folded out, a clock): the rest still agrees.

const (
	rowBins      = 64
	fineBins     = 256 // for the text of one line
	rowSame      = 4   // luma: two rows whose averages differ less on average are the same
	rowInk       = 2.5 // luma spread from which a row has something on it
	alignEnough  = 0.6 // of the rows with ink have to agree
	alignMinRows = 12  // rows with ink two pictures have to share
)

// rows is an area's picture, one line of averages for each of its rows.
type rows struct {
	bin   [][rowBins]uint8
	rough [][rowBins / 2]uint16 // sums of two over three rows, for the first search
	fine  [][fineBins]uint8     // for sameLine
	ink   []bool
}

func (r rows) len() int { return len(r.bin) }

func (r rows) part(from, to int) rows {
	return rows{bin: r.bin[from:to], rough: r.rough[from:to], fine: r.fine[from:to], ink: r.ink[from:to]}
}

// rowsOf reads area of img.
func rowsOf(img *image.RGBA, area image.Rectangle) rows {
	area = area.Intersect(img.Rect)
	w, h := area.Dx(), area.Dy()
	out := rows{bin: make([][rowBins]uint8, h), rough: make([][rowBins / 2]uint16, h), fine: make([][fineBins]uint8, h), ink: make([]bool, h)}
	if w < rowBins {
		return out
	}
	for y := range h {
		line := img.Pix[img.PixOffset(area.Min.X, area.Min.Y+y):][:w*4]
		var lo, hi uint8 = 255, 0
		for b := range rowBins {
			sum, n := 0, 0
			for x := b * w / rowBins; x < (b+1)*w/rowBins; x++ {
				v := luma(line[x*4], line[x*4+1], line[x*4+2])
				sum, n = sum+int(v), n+1
				lo, hi = min(lo, v), max(hi, v)
			}
			out.bin[y][b] = uint8(sum / max(n, 1))
		}
		for b := range fineBins {
			x0 := b * w / fineBins
			x1 := max((b+1)*w/fineBins, x0+1)
			sum := 0
			for x := x0; x < x1; x++ {
				sum += int(luma(line[x*4], line[x*4+1], line[x*4+2]))
			}
			out.fine[y][b] = uint8(sum / (x1 - x0))
		}
		// Thin text hardly moves an average, so ink is told by the pixels themselves.
		out.ink[y] = float64(hi)-float64(lo) > rowInk*4
	}
	// Over three rows, so that a place found half a row off still looks like itself.
	for y := range h {
		up, down := &out.bin[max(y-1, 0)], &out.bin[min(y+1, h-1)]
		for b := range out.rough[y] {
			sum := 0
			for i := b * 2; i < b*2+2; i++ {
				sum += int(up[i]) + int(out.bin[y][i]) + int(down[i])
			}
			out.rough[y][b] = uint16(sum)
		}
	}
	return out
}

func rowDiff(a, b *[rowBins]uint8) float64 {
	sum := 0
	for i := range a {
		sum += absInt(int(a[i]) - int(b[i]))
	}
	return float64(sum) / rowBins
}

// sameRow allows a row to lie one higher or lower: a picture made smaller is not cut at the
// same pixels after every scroll.
func (r rows) sameRow(y int, o *[rowBins]uint8) (same bool, diff float64) {
	diff = math.MaxFloat64
	for d := -1; d <= 1; d++ {
		if y+d >= 0 && y+d < len(r.bin) {
			diff = min(diff, rowDiff(&r.bin[y+d], o))
		}
	}
	return diff < rowSame, diff
}

// alignment is where one picture lies on another.
type alignment struct {
	at    int     // the row of the long one that the first row of the view is
	share float64 // of the rows with ink, those that agree
	ok    bool
}

// align finds where view lies on long, which it may stick out of at either end by all but
// a part of it. Of places as good (rows of a list that look alike) the nearest to guess counts.
func align(long, view rows, guess int) alignment {
	return alignIn(long, view, guess, -view.len()*3/4, long.len()-view.len()/4)
}

func alignIn(long, view rows, guess, from, to int) alignment {
	// The distance only parts twins: rows of a list that are all alike.
	far := func(at int) float64 {
		return math.Abs(float64(at-guess)) / float64(long.len()+view.len()) / 200
	}
	type cand struct {
		at   int
		cost float64
	}
	var top [24]cand
	for i := range top {
		top[i].cost = math.MaxFloat64
	}
	// First by a rough look at every third row.
	lastAt := -1 // the candidate entered last
	for at := from; at <= to; at++ {
		n, sum := 0, 0
		for y := 0; y < view.len(); y += 3 {
			ly := at + y
			if ly < 0 || ly >= long.len() || !view.ink[y] && !long.ink[ly] {
				continue
			}
			n++
			d := 0
			p, q := &long.rough[ly], &view.rough[y]
			for i := range p {
				d += absInt(int(p[i]) - int(q[i]))
			}
			sum += min(d, 4000)
		}
		if n < alignMinRows/3 {
			continue
		}
		c := float64(sum)/float64(n)/4000 + far(at)
		// Of places side by side only the best is a candidate, or they push out all others.
		i := len(top) - 1
		if last := lastAt; last >= 0 && at-top[last].at <= 2 {
			if c >= top[last].cost {
				continue
			}
			i = last
		} else if c >= top[i].cost {
			continue
		}
		for ; i > 0 && top[i-1].cost > c; i-- {
			top[i] = top[i-1]
		}
		lastAt = i
		top[i] = cand{at, c}
	}
	best := alignment{}
	bestCost := math.MaxFloat64
	done := map[int]bool{}
	for _, c := range top {
		if c.cost == math.MaxFloat64 {
			break
		}
		for at := c.at - 1; at <= c.at+1; at++ {
			if done[at] {
				continue
			}
			done[at] = true
			n, same, sum, exact := 0, 0, 0.0, 0.0
			for y := range view.len() {
				ly := at + y
				if ly < 0 || ly >= long.len() || !view.ink[y] && !long.ink[ly] {
					continue
				}
				n++
				ok, d := long.sameRow(ly, &view.bin[y])
				if ok {
					same++
				}
				sum += min(d, 40)
				exact += min(rowDiff(&long.bin[ly], &view.bin[y]), 40)
			}
			if n < alignMinRows {
				continue
			}
			share := float64(same) / float64(n)
			if cost := (1 - share) + (sum+exact/4)/float64(n)/60 + far(at); cost < bestCost {
				bestCost, best = cost, alignment{at: at, share: share, ok: share >= alignEnough}
			}
		}
	}
	return best
}

// lineDiff compares the text of the line around row ly of long with that around vy of view, but for
// what is within off of at (shares of the width): the thing acted on may look different now, its
// line must not. ok is false when the line has nothing else on it to tell it by.
func lineDiff(long, view rows, ly, vy int, at, off float64) (diff float64, ok bool) {
	const around = 18
	ground := func(l [fineBins]uint8) int {
		slices.Sort(l[:])
		return int(l[fineBins/2])
	}
	ink, bad := 0, 0
	for d := -around; d <= around; d++ {
		if ly+d < 1 || ly+d >= long.len()-1 || vy+d < 0 || vy+d >= view.len() {
			continue
		}
		// Each against its own ground: a line the pointer is over is tinted, no more.
		gl, gv := ground(long.fine[ly+d]), ground(view.fine[vy+d])
		for b := range fineBins {
			if math.Abs((float64(b)+0.5)/fineBins-at) <= off {
				continue
			}
			v := int(view.fine[vy+d][b]) - gv
			was := int(long.fine[ly+d][b]) - gl
			if absInt(v) <= 24 && absInt(was) <= 24 {
				continue
			}
			ink++
			least := absInt(v - was)
			for _, o := range []int{ly + d - 1, ly + d + 1} {
				least = min(least, absInt(v+gl-int(long.fine[o][b])))
			}
			if least > 40 {
				bad++
			}
		}
	}
	if ink < 24 {
		return 0, false
	}
	return float64(bad) / float64(ink), true
}

// scrolledArea finds the area around at that scrolled between two pictures of a window. ok is false
// when nothing there did.
func scrolledArea(a, b *image.RGBA, at image.Point) (area image.Rectangle, ok bool) {
	const cell = 16
	r := a.Rect.Intersect(b.Rect)
	cw, ch := (r.Dx()+cell-1)/cell, (r.Dy()+cell-1)/cell
	if cw == 0 || ch == 0 {
		return image.Rectangle{}, false
	}
	hit := make([]bool, cw*ch)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		p, q := a.Pix[a.PixOffset(r.Min.X, y):], b.Pix[b.PixOffset(r.Min.X, y):]
		for x := range r.Dx() {
			i := x * 4
			if absInt(int(p[i+1])-int(q[i+1])) > pixelDeltaThresh || absInt(int(p[i])-int(q[i])) > pixelDeltaThresh {
				hit[(y-r.Min.Y)/cell*cw+x/cell] = true
			}
		}
	}
	// What changed is one area as far as its parts lie near each other: text with a margin, or
	// columns with a gap. A sidebar beside it that did not move parts nothing.
	const near = 4
	seen := make([]bool, len(hit))
	bestDist := math.MaxFloat64
	for i := range hit {
		if !hit[i] || seen[i] {
			continue
		}
		box := image.Rectangle{}
		stack := []int{i}
		seen[i] = true
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cx, cy := c%cw, c/cw
			box = box.Union(image.Rect(cx, cy, cx+1, cy+1))
			for ny := max(0, cy-near); ny <= min(ch-1, cy+near); ny++ {
				for nx := max(0, cx-near); nx <= min(cw-1, cx+near); nx++ {
					if n := ny*cw + nx; hit[n] && !seen[n] {
						seen[n] = true
						stack = append(stack, n)
					}
				}
			}
		}
		px := image.Rect(box.Min.X*cell, box.Min.Y*cell, box.Max.X*cell, box.Max.Y*cell).Add(r.Min).Intersect(r)
		dx := float64(max(px.Min.X-at.X, at.X-px.Max.X, 0))
		dy := float64(max(px.Min.Y-at.Y, at.Y-px.Max.Y, 0))
		// A clock ticking right at the point is no scrolled area.
		if px.Dx() < rowBins*2 || px.Dy() < cell*3 {
			continue
		}
		if d := math.Hypot(dx, dy); d < bestDist {
			bestDist, area, ok = d, px, true
		}
	}
	// To the row: what never moves at an edge would come again with every view laid on.
	// The scroll bar beside it, which may show only now, does not count.
	const bar = 20
	still := func(y int) bool {
		p, q := a.Pix[a.PixOffset(area.Min.X, y):], b.Pix[b.PixOffset(area.Min.X, y):]
		for i := 0; i < (area.Dx()-bar)*4; i += 4 {
			if absInt(int(p[i+1])-int(q[i+1])) > pixelDeltaThresh {
				return false
			}
		}
		return true
	}
	for area.Dy() > cell && still(area.Min.Y) {
		area.Min.Y++
	}
	for area.Dy() > cell && still(area.Max.Y-1) {
		area.Max.Y--
	}
	stillAt := func(x int) bool {
		for y := area.Min.Y; y < area.Max.Y; y++ {
			p, q := a.Pix[a.PixOffset(x, y):], b.Pix[b.PixOffset(x, y):]
			if absInt(int(p[1])-int(q[1])) > pixelDeltaThresh {
				return false
			}
		}
		return true
	}
	// Sideways only what is of the first and last cell: a margin belongs to the content.
	for range cell {
		if area.Dx() > rowBins*2 && stillAt(area.Min.X) {
			area.Min.X++
		}
	}
	return area, ok
}
