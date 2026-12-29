package webm

type sampleMB struct {
	mx, my int
	score  int
}

// Motion-vector prediction, 6-tap sub-pixel interpolation, and fast scroll-aware
// motion search for VP8 inter frames (RFC 6386 Sections 16.3, 17.1, 18.1-18.3).

const (
	mvZero    uint8 = 0
	mvNearest uint8 = 1
	mvNear    uint8 = 2
	mvNew     uint8 = 3
)

// mv2 is a motion vector in 1/8-pel units (always even for luma: 2 * qpel).
type mv2 struct{ y, x int16 }

type mbInfo struct {
	inter bool
	mode  uint8
	mv    mv2
}

func (e *encoder) clampMV(m mv2, mx, my int) mv2 {
	toLeft := -((mx + 1) << 7)
	toRight := (e.mw - mx) << 7
	toTop := -((my + 1) << 7)
	toBottom := (e.mh - my) << 7
	// Clamp to both frame margin and [-2046..+2046] even 1/8-pel range.
	if toLeft < -2046 {
		toLeft = -2046
	}
	if toRight > 2046 {
		toRight = 2046
	}
	if toTop < -2046 {
		toTop = -2046
	}
	if toBottom > 2046 {
		toBottom = 2046
	}
	x, y := int(m.x)&^1, int(m.y)&^1
	if x < toLeft {
		x = toLeft
	} else if x > toRight {
		x = toRight
	}
	if y < toTop {
		y = toTop
	} else if y > toBottom {
		y = toBottom
	}
	return mv2{y: int16(y), x: int16(x)}
}

// findNearMVs reproduces RFC 6386 Section 20.11 find_near_mvs for LAST_FRAME
// without SPLITMV (so cnt[CNT_SPLITMV] is always 0).
func (e *encoder) findNearMVs(mx, my int) (nearest, near, best mv2, probs [4]uint8) {
	var nearMVs [4]mv2
	var cnt [4]int
	mvIdx := 0
	cntIdx := 0

	if my > 0 {
		above := e.mbs[(my-1)*e.mw+mx]
		if above.inter {
			if above.mv != (mv2{}) {
				mvIdx++
				nearMVs[mvIdx] = above.mv
				cntIdx++
			}
			cnt[cntIdx] += 2
		}
	}
	if mx > 0 {
		left := e.mbs[my*e.mw+mx-1]
		if left.inter {
			if left.mv != (mv2{}) {
				if left.mv != nearMVs[mvIdx] {
					mvIdx++
					nearMVs[mvIdx] = left.mv
					cntIdx++
				}
				cnt[cntIdx] += 2
			} else {
				cnt[0] += 2
			}
		}
	}
	if mx > 0 && my > 0 {
		al := e.mbs[(my-1)*e.mw+mx-1]
		if al.inter {
			if al.mv != (mv2{}) {
				if al.mv != nearMVs[mvIdx] {
					mvIdx++
					nearMVs[mvIdx] = al.mv
					cntIdx++
				}
				cnt[cntIdx]++
			} else {
				cnt[0]++
			}
		}
	}
	// Merge above-left MV with NEAREST before overwriting cnt[3] with SPLITMV count (RFC 6386 Sec 20.11).
	if cnt[3] > 0 && nearMVs[3] == nearMVs[1] {
		cnt[1]++
	}
	cnt[3] = 0
	if cnt[2] > cnt[1] {
		cnt[1], cnt[2] = cnt[2], cnt[1]
		nearMVs[1], nearMVs[2] = nearMVs[2], nearMVs[1]
	}
	if cnt[1] >= cnt[0] {
		nearMVs[0] = nearMVs[1]
	}
	nearest = e.clampMV(nearMVs[1], mx, my)
	near = e.clampMV(nearMVs[2], mx, my)
	best = e.clampMV(nearMVs[0], mx, my)
	probs[0] = mvModeContexts[cnt[0]][0]
	probs[1] = mvModeContexts[cnt[1]][1]
	probs[2] = mvModeContexts[cnt[2]][2]
	probs[3] = mvModeContexts[cnt[3]][3]
	return nearest, near, best, probs
}

func writeMVRef(w *boolWriter, probs [4]uint8, mode uint8) {
	switch mode {
	case mvZero:
		w.bit(probs[0], false)
	case mvNearest:
		w.bit(probs[0], true)
		w.bit(probs[1], false)
	case mvNear:
		w.bit(probs[0], true)
		w.bit(probs[1], true)
		w.bit(probs[2], false)
	default: // mvNew
		w.bit(probs[0], true)
		w.bit(probs[1], true)
		w.bit(probs[2], true)
		w.bit(probs[3], false)
	}
}

// writeMVComponent is the exact inverse of RFC 6386 read_mvcomponent.
func writeMVComponent(w *boolWriter, diffQpel int, mvc *[19]uint8) {
	a := diffQpel
	if a < 0 {
		a = -a
	}
	if a < 8 {
		w.bit(mvc[0], false) // short
		b2 := a >> 2
		b1 := (a >> 1) & 1
		w.bit(mvc[2], b2 != 0)
		w.bit(mvc[3+3*b2], b1 != 0)
		w.bit(mvc[4+b2+(a>>1)], a&1 != 0)
	} else {
		w.bit(mvc[0], true) // long
		for i := 0; i < 3; i++ {
			w.bit(mvc[9+i], (a>>i)&1 != 0)
		}
		for i := 9; i > 3; i-- {
			w.bit(mvc[9+i], (a>>i)&1 != 0)
		}
		if (a & 0xfff0) != 0 {
			w.bit(mvc[9+3], (a>>3)&1 != 0)
		}
	}
	if a != 0 {
		w.bit(mvc[1], diffQpel < 0)
	}
}

func chromaMV(luma8 int) int {
	s := 4 * luma8
	if s >= 0 {
		return (s + 4) >> 3
	}
	return -((-s + 4) >> 3)
}

func mvComponentBits(diffQpel int) int {
	a := diffQpel
	if a < 0 {
		a = -a
	}
	if a == 0 {
		return 3
	}
	if a < 8 {
		return 5
	}
	return 12
}

// interpPlane computes a side x side prediction block from src (width fullW, height fullH,
// stride fullW) at (baseX, baseY) displaced by 1/8-pel vector (mvX8, mvY8).
func interpPlane(src []uint8, fullW, fullH, baseX, baseY, mvX8, mvY8, side int, dst []uint8) {
	x := baseX + (mvX8 >> 3)
	y := baseY + (mvY8 >> 3)
	fx := mvX8 & 7
	fy := mvY8 & 7

	if fx == 0 && fy == 0 {
		if x >= 0 && x+side <= fullW && y >= 0 && y+side <= fullH {
			for r := range side {
				copy(dst[r*side:r*side+side], src[(y+r)*fullW+x:(y+r)*fullW+x+side])
			}
			return
		}
		for r := range side {
			cy := min(max(y+r, 0), fullH-1) * fullW
			drow := dst[r*side : r*side+side]
			for c := range side {
				drow[c] = src[cy+min(max(x+c, 0), fullW-1)]
			}
		}
		return
	}

	if fy == 0 {
		fil := subpelFilters[fx]
		f0, f1, f2, f3, f4, f5 := fil[0], fil[1], fil[2], fil[3], fil[4], fil[5]
		if x-2 >= 0 && x+side+3 <= fullW && y >= 0 && y+side <= fullH {
			for r := range side {
				srow := src[(y+r)*fullW:]
				drow := dst[r*side : r*side+side]
				for c := range side {
					px := x + c
					sum := int32(srow[px-2])*f0 + int32(srow[px-1])*f1 + int32(srow[px])*f2 +
						int32(srow[px+1])*f3 + int32(srow[px+2])*f4 + int32(srow[px+3])*f5
					drow[c] = clip((sum + 64) >> 7)
				}
			}
			return
		}
		for r := range side {
			cy := min(max(y+r, 0), fullH-1) * fullW
			drow := dst[r*side : r*side+side]
			for c := range side {
				px := x + c
				sum := int32(src[cy+min(max(px-2, 0), fullW-1)])*f0 +
					int32(src[cy+min(max(px-1, 0), fullW-1)])*f1 +
					int32(src[cy+min(max(px, 0), fullW-1)])*f2 +
					int32(src[cy+min(max(px+1, 0), fullW-1)])*f3 +
					int32(src[cy+min(max(px+2, 0), fullW-1)])*f4 +
					int32(src[cy+min(max(px+3, 0), fullW-1)])*f5
				drow[c] = clip((sum + 64) >> 7)
			}
		}
		return
	}

	if fx == 0 {
		fil := subpelFilters[fy]
		f0, f1, f2, f3, f4, f5 := fil[0], fil[1], fil[2], fil[3], fil[4], fil[5]
		if x >= 0 && x+side <= fullW && y-2 >= 0 && y+side+3 <= fullH {
			for r := range side {
				by := (y + r) * fullW
				drow := dst[r*side : r*side+side]
				for c := range side {
					px := x + c
					sum := int32(src[by-2*fullW+px])*f0 + int32(src[by-fullW+px])*f1 + int32(src[by+px])*f2 +
						int32(src[by+fullW+px])*f3 + int32(src[by+2*fullW+px])*f4 + int32(src[by+3*fullW+px])*f5
					drow[c] = clip((sum + 64) >> 7)
				}
			}
			return
		}
		for r := range side {
			ry := y + r
			y0 := min(max(ry-2, 0), fullH-1) * fullW
			y1 := min(max(ry-1, 0), fullH-1) * fullW
			y2 := min(max(ry, 0), fullH-1) * fullW
			y3 := min(max(ry+1, 0), fullH-1) * fullW
			y4 := min(max(ry+2, 0), fullH-1) * fullW
			y5 := min(max(ry+3, 0), fullH-1) * fullW
			drow := dst[r*side : r*side+side]
			for c := range side {
				cx := min(max(x+c, 0), fullW-1)
				sum := int32(src[y0+cx])*f0 + int32(src[y1+cx])*f1 + int32(src[y2+cx])*f2 +
					int32(src[y3+cx])*f3 + int32(src[y4+cx])*f4 + int32(src[y5+cx])*f5
				drow[c] = clip((sum + 64) >> 7)
			}
		}
		return
	}

	// Separable 2-pass 6-tap: horizontal into temp (side+5 rows), then vertical into dst.
	var temp [21 * 16]uint8
	hf := subpelFilters[fx]
	h0, h1, h2, h3, h4, h5 := hf[0], hf[1], hf[2], hf[3], hf[4], hf[5]
	vf := subpelFilters[fy]
	v0, v1, v2, v3, v4, v5 := vf[0], vf[1], vf[2], vf[3], vf[4], vf[5]
	tRows := side + 5

	if x-2 >= 0 && x+side+3 <= fullW && y-2 >= 0 && y+side+3 <= fullH {
		for r := range tRows {
			srow := src[(y-2+r)*fullW:]
			trow := temp[r*side : r*side+side]
			for c := range side {
				px := x + c
				sum := int32(srow[px-2])*h0 + int32(srow[px-1])*h1 + int32(srow[px])*h2 +
					int32(srow[px+1])*h3 + int32(srow[px+2])*h4 + int32(srow[px+3])*h5
				trow[c] = clip((sum + 64) >> 7)
			}
		}
	} else {
		for r := range tRows {
			cy := min(max(y-2+r, 0), fullH-1) * fullW
			trow := temp[r*side : r*side+side]
			for c := range side {
				px := x + c
				sum := int32(src[cy+min(max(px-2, 0), fullW-1)])*h0 +
					int32(src[cy+min(max(px-1, 0), fullW-1)])*h1 +
					int32(src[cy+min(max(px, 0), fullW-1)])*h2 +
					int32(src[cy+min(max(px+1, 0), fullW-1)])*h3 +
					int32(src[cy+min(max(px+2, 0), fullW-1)])*h4 +
					int32(src[cy+min(max(px+3, 0), fullW-1)])*h5
				trow[c] = clip((sum + 64) >> 7)
			}
		}
	}
	for r := range side {
		base := r * side
		drow := dst[base : base+side]
		for c := range side {
			sum := int32(temp[base+c])*v0 + int32(temp[base+side+c])*v1 + int32(temp[base+2*side+c])*v2 +
				int32(temp[base+3*side+c])*v3 + int32(temp[base+4*side+c])*v4 + int32(temp[base+5*side+c])*v5
			drow[c] = clip((sum + 64) >> 7)
		}
	}
}

// sad16Sub2 computes 2x2-subsampled SAD (fast coarse search) for a 16x16 luma block.
func sad16Sub2(src []uint8, stride int, ref []uint8, fullW, fullH, rx, ry int) int {
	if rx >= 0 && rx+16 <= fullW && ry >= 0 && ry+16 <= fullH {
		d := 0
		for y := 0; y < 16; y += 2 {
			sr := src[y*stride : y*stride+16]
			rr := ref[(ry+y)*fullW+rx : (ry+y)*fullW+rx+16]
			for x := 0; x < 16; x += 2 {
				v := int(sr[x]) - int(rr[x])
				if v < 0 {
					v = -v
				}
				d += v
			}
		}
		return d * 4
	}
	d := 0
	for y := 0; y < 16; y += 2 {
		cy := min(max(ry+y, 0), fullH-1) * fullW
		sr := src[y*stride : y*stride+16]
		for x := 0; x < 16; x += 2 {
			v := int(sr[x]) - int(ref[cy+min(max(rx+x, 0), fullW-1)])
			if v < 0 {
				v = -v
			}
			d += v
		}
	}
	return d * 4
}

func (e *encoder) blockMVScore(nowY, refY []uint8, mx, my int, mv mv2, tmp *[256]uint8) int {
	stride := 16 * e.mw
	fullH := 16 * e.mh
	bx, by := mx*16, my*16
	interpPlane(refY, stride, fullH, bx, by, int(mv.x), int(mv.y), 16, tmp[:])
	return distance(nowY[by*stride+bx:], stride, tmp[:], 16)
}

// findGlobalMVs uses 1D row/column luma projections to discover 0..2 dominant
// scroll/translation vectors (including split-pane vertical scroll), refined to
// quarter-pel resolution against prevRec on interior high-variance blocks.
func (e *encoder) findGlobalMVs(nowY []uint8) []mv2 {
	h, w := e.h, e.w
	if h < 48 || w < 48 {
		return nil
	}
	maxDY := min(h/2, 240)
	maxDX := min(w/2, 240)

	type cand struct {
		dy, dx int
		score  float64
	}
	var cands []cand
	addCand := func(dy, dx int, score float64) {
		if dy == 0 && dx == 0 {
			return
		}
		for _, c := range cands {
			ddy, ddx := c.dy-dy, c.dx-dx
			if ddy < 0 {
				ddy = -ddy
			}
			if ddx < 0 {
				ddx = -ddx
			}
			if ddy <= 3 && ddx <= 3 {
				return
			}
		}
		cands = append(cands, cand{dy: dy, dx: dx, score: score})
	}

	// Vertical shift search across 3 horizontal bands (catches sidebar + scrolling pane).
	for band := range 3 {
		bandDiff := func(dy int) float64 {
			y0 := max(0, -dy)
			y1 := min(h, h-dy)
			if y1-y0 < h/3 {
				return 1e18
			}
			sum := int64(0)
			cnt := int64(0)
			for y := y0; y < y1; y++ {
				d := e.curRowProj[y][band] - e.prevRowProj[y+dy][band]
				if d < 0 {
					d = -d
				}
				sum += int64(d)
				cnt++
			}
			return float64(sum) / float64(cnt)
		}
		zeroD := bandDiff(0)
		if zeroD < 16 {
			continue
		}
		bestDY, bestD := 0, zeroD
		for dy := -maxDY; dy <= maxDY; dy += 2 {
			if dy == 0 {
				continue
			}
			if d := bandDiff(dy); d < bestD {
				bestDY, bestD = dy, d
			}
		}
		for _, dy := range [2]int{bestDY - 1, bestDY + 1} {
			if dy >= -maxDY && dy <= maxDY && dy != 0 {
				if d := bandDiff(dy); d < bestD {
					bestDY, bestD = dy, d
				}
			}
		}
		if bestDY != 0 && bestD < zeroD*0.82 {
			addCand(bestDY, 0, bestD/zeroD)
		}
	}

	// Horizontal shift search on interior column projection.
	colDiff := func(dx int) float64 {
		x0 := max(0, -dx)
		x1 := min(w, w-dx)
		if x1-x0 < w/3 {
			return 1e18
		}
		sum := int64(0)
		cnt := int64(0)
		for x := x0; x < x1; x += 2 {
			d := e.curColProj[x] - e.prevColProj[x+dx]
			if d < 0 {
				d = -d
			}
			sum += int64(d)
			cnt++
		}
		return float64(sum) / float64(cnt)
	}
	if zeroX := colDiff(0); zeroX >= 16 {
		bestDX, bestD := 0, zeroX
		for dx := -maxDX; dx <= maxDX; dx += 2 {
			if dx == 0 {
				continue
			}
			if d := colDiff(dx); d < bestD {
				bestDX, bestD = dx, d
			}
		}
		for _, dx := range [2]int{bestDX - 1, bestDX + 1} {
			if dx >= -maxDX && dx <= maxDX && dx != 0 {
				if d := colDiff(dx); d < bestD {
					bestDX, bestD = dx, d
				}
			}
		}
		if bestDX != 0 && bestD < zeroX*0.82 {
			addCand(0, bestDX, bestD/zeroX)
		}
	}

	if len(cands) == 0 {
		return nil
	}
	// Sort by relative improvement and keep top 2.
	if len(cands) > 1 {
		for i := 0; i < len(cands)-1; i++ {
			for j := i + 1; j < len(cands); j++ {
				if cands[j].score < cands[i].score {
					cands[i], cands[j] = cands[j], cands[i]
				}
			}
		}
		if len(cands) > 2 {
			cands = cands[:2]
		}
	}

	// Pick up to 4 high-edge-energy interior macroblocks per candidate inside the
	// clean overlap region (excluding fixed top bars and newly scrolled edges).
	stride := 16 * e.mw
	fullH := 16 * e.mh
	fullW := 16 * e.mw
	stepY := max(1, e.mh/6)
	stepX := max(1, e.mw/8)
	samplesBuf := e.samplesBuf[:0]
	out := e.globalsBuf[:0]
	var tmp [256]uint8
	for _, c := range cands {
		samples := samplesBuf[:0]
		for my := 1; my < e.mh-1; my += stepY {
			py := my * 16
			if py < 64 || py+c.dy < 16 || py+c.dy+16 > e.h-16 || py+c.dy+16 > fullH {
				continue
			}
			for mx := 1; mx < e.mw-1; mx += stepX {
				px := mx * 16
				if px+c.dx < 16 || px+c.dx+16 > e.w-16 || px+c.dx+16 > fullW {
					continue
				}
				if e.static[my*e.mw+mx] {
					continue
				}
				base := py*stride + px
				var eSum int
				for y := 0; y < 16; y += 4 {
					r := nowY[base+y*stride:]
					for x := 0; x < 12; x += 4 {
						d := int(r[x]) - int(r[x+4])
						if d < 0 {
							d = -d
						}
						eSum += d
					}
				}
				if eSum > 40 {
					samples = append(samples, sampleMB{mx: mx, my: my, score: eSum})
				}
			}
		}
		for i := 0; i < len(samples)-1; i++ {
			for j := i + 1; j < len(samples); j++ {
				if samples[j].score > samples[i].score {
					samples[i], samples[j] = samples[j], samples[i]
				}
			}
		}
		if len(samples) > 4 {
			samples = samples[:4]
		}
		samplesBuf = samples[:0]
		e.samplesBuf = samplesBuf
		by, bx := c.dy*8, c.dx*8
		if len(samples) == 0 {
			out = append(out, mv2{y: int16(by), x: int16(bx)})
			continue
		}
		bestMV := mv2{y: int16(by), x: int16(bx)}
		eval := func(m mv2) int {
			tot := 0
			for _, sm := range samples {
				cm := e.clampMV(m, sm.mx, sm.my)
				bx0, by0 := sm.mx*16, sm.my*16
				interpPlane(e.prevRec.y, stride, fullH, bx0, by0, int(cm.x), int(cm.y), 16, tmp[:])
				tot += distance(nowY[by0*stride+bx0:], stride, tmp[:], 16)
			}
			return tot
		}
		bestCost := eval(bestMV)
		// +-2 full-pel refinement along dominant axis first, then 2D.
		for step := 16; step >= 8; step /= 2 {
			for _, d := range [4][2]int16{{0, -int16(step)}, {0, int16(step)}, {-int16(step), 0}, {int16(step), 0}} {
				try := mv2{y: bestMV.y + d[0], x: bestMV.x + d[1]}
				if try == (mv2{}) {
					continue
				}
				if cost := eval(try); cost < bestCost {
					bestMV, bestCost = try, cost
				}
			}
		}
		// Half-pel (+-4 in 1/8-pel) and quarter-pel (+-2 in 1/8-pel).
		for _, step := range [2]int16{4, 2} {
			base := bestMV
			for _, d := range [4][2]int16{{-step, 0}, {step, 0}, {0, -step}, {0, step}} {
				try := mv2{y: base.y + d[0], x: base.x + d[1]}
				if try == (mv2{}) {
					continue
				}
				if cost := eval(try); cost < bestCost {
					bestMV, bestCost = try, cost
				}
			}
		}
		if bestMV != (mv2{}) {
			dup := false
			for _, ex := range out {
				if ex == bestMV {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, bestMV)
			}
		}
	}
	e.globalsBuf = out
	return out
}

func (e *encoder) localDiamondSearch(nowY []uint8, mx, my int, start mv2, tmp *[256]uint8) (mv2, int) {
	stride := 16 * e.mw
	fullH := 16 * e.mh
	bx, by := mx*16, my*16
	srcBlk := nowY[by*stride+bx:]
	cur := e.clampMV(mv2{y: (start.y + 4) &^ 7, x: (start.x + 4) &^ 7}, mx, my)
	bestS := sad16Sub2(srcBlk, stride, e.prevRec.y, stride, fullH, bx+(int(cur.x)>>3), by+(int(cur.y)>>3))
	for _, step := range [5]int16{16, 8, 4, 2, 1} {
		for range 4 {
			improved := false
			base := cur
			for _, d := range [4][2]int16{{-step, 0}, {step, 0}, {0, -step}, {0, step}} {
				c := e.clampMV(mv2{y: base.y + d[0]*8, x: base.x + d[1]*8}, mx, my)
				if c == cur {
					continue
				}
				s := sad16Sub2(srcBlk, stride, e.prevRec.y, stride, fullH, bx+(int(c.x)>>3), by+(int(c.y)>>3))
				if s < bestS {
					cur, bestS, improved = c, s, true
				}
			}
			if !improved {
				break
			}
		}
	}
	// Refine around integer winner with 6-tap half-pel and quarter-pel steps.
	bestSAD := e.blockMVScore(nowY, e.prevRec.y, mx, my, cur, tmp)
	for _, step := range [2]int16{4, 2} {
		base := cur
		for _, d := range [4][2]int16{{-step, 0}, {step, 0}, {0, -step}, {0, step}} {
			c := e.clampMV(mv2{y: base.y + d[0], x: base.x + d[1]}, mx, my)
			if c == cur {
				continue
			}
			if s := e.blockMVScore(nowY, e.prevRec.y, mx, my, c, tmp); s < bestSAD {
				cur, bestSAD = c, s
			}
		}
	}
	return cur, bestSAD
}
