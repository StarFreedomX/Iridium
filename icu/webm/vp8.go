package webm

import (
	"image"
)

// encoder writes VP8 frames (RFC 6386) for pictures of a screen, using
// double-buffered reference frames, global/split-pane scroll projection search,
// local diamond search, and 6-tap quarter-pel motion vectors. Loop filter is off.
type encoder struct {
	w, h                       int // of the picture
	mw, mh                     int // in blocks
	src, nextSrc, rec, prevRec yuv
	before                     bool
	q                          quant
	mbs                        []mbInfo
	mbQ                        []uint8
	prevMBQ                    []uint8
	static                     []bool
	decisions                  []mbDecision
	above                      [][9]uint8
	head, body                 boolWriter
	out                        []byte
	codedScratch               coded
	globalsBuf                 []mv2
	samplesBuf                 []sampleMB
	maxDiamondIters            int // 0 uses default (4)
	prevRowProj                [][3]int32
	curRowProj                 [][3]int32
	prevColProj                []int32
	curColProj                 []int32
}

type yuv struct {
	y, u, v []uint8 // of whole blocks
}

func newEncoder(w, h int) *encoder {
	mw, mh := (w+15)/16, (h+15)/16
	n := mw * mh
	e := &encoder{
		w:           w,
		h:           h,
		mw:          mw,
		mh:          mh,
		mbs:         make([]mbInfo, n),
		mbQ:         make([]uint8, n),
		prevMBQ:     make([]uint8, n),
		static:      make([]bool, n),
		decisions:   make([]mbDecision, n),
		above:       make([][9]uint8, mw),
		prevRowProj: make([][3]int32, h),
		curRowProj:  make([][3]int32, h),
		prevColProj: make([]int32, w),
		curColProj:  make([]int32, w),
	}
	e.src, e.nextSrc, e.rec, e.prevRec = e.plane(), e.plane(), e.plane(), e.plane()
	return e
}

func (e *encoder) plane() yuv {
	n := e.mw * e.mh * 64
	return yuv{make([]uint8, 4*n), make([]uint8, n), make([]uint8, n)}
}

// quant are the steps of one quality: of the first (DC) coefficient and the others.
type quant struct {
	index     int
	y, y2, uv [2]int32
}

func quantAt(i int) quant {
	dc, ac := dcQuant[i], acQuant[i]
	return quant{i, [2]int32{dc, ac}, [2]int32{2 * dc, max(8, ac*155/100)}, [2]int32{min(dc, 132), ac}}
}

type mbDecision struct {
	info    mbInfo
	probs   [4]uint8
	diffY   int
	diffX   int
	yMode   int
	uvMode  int
	empty   bool
	skipped bool
}

// encode codes img at quality index q, 0 (best) to 127. changed: how much of the picture did, 0
// to 1; at 0 there is no frame. A frame is a key frame when asked for, or the first, or when a
// coarse grid check after global scroll discovery sees a full window switch.
// The returned frame slice aliases internal scratch storage and is valid until the next encode call.
func (e *encoder) encode(img *image.RGBA, q int, key bool) (frame []byte, isKey bool, changed float64) {
	now := e.nextSrc
	e.prevRowProj, e.curRowProj = e.curRowProj, e.prevRowProj
	e.prevColProj, e.curColProj = e.curColProj, e.prevColProj
	e.convert(img, now)

	changedMB := 0
	static := e.static
	for i := range e.mbs {
		if e.before && e.same(now, i%e.mw, i/e.mw) {
			static[i] = true
		} else {
			static[i] = false
			changedMB++
		}
	}
	changed = float64(changedMB) / float64(len(e.mbs))
	if !key && changedMB == 0 && e.before {
		e.prevRowProj, e.curRowProj = e.curRowProj, e.prevRowProj
		e.prevColProj, e.curColProj = e.curColProj, e.prevColProj
		return nil, false, 0
	}
	e.src, e.nextSrc = e.nextSrc, e.src
	key = key || !e.before
	// Rotate reference buffers: prevRec holds previous completed frame, rec receives the new one.
	e.prevRec, e.rec = e.rec, e.prevRec
	copy(e.prevMBQ, e.mbQ)
	e.before = true
	e.q = quantAt(q)

	var globals []mv2
	if !key && changedMB*10 >= len(e.mbs) {
		globals = e.findGlobalMVs(e.src.y)
		if changed > 0.55 && e.looksLikeSceneCut(globals) {
			key = true
		}
	}
	return e.codeFrame(q, key, static, globals, false), key, changed
}

func (e *encoder) needsSharpRefresh(sharpQ int) bool {
	if !e.before {
		return false
	}
	lim := uint8(sharpQ)
	for _, q := range e.mbQ {
		if q > lim {
			return true
		}
	}
	return false
}

// encodeSharpRefresh emits an inter P-frame at sharpQ that skips macroblocks already
// at or better than sharpQ and unchanged, and codes a fast (0,0) residual for lower-quality
// blocks so post-scroll text restores sharpness within ~1s without paying full motion search.
func (e *encoder) encodeSharpRefresh(img *image.RGBA, sharpQ int) (frame []byte, isKey bool) {
	if !e.before {
		f, k, _ := e.encode(img, sharpQ, true)
		return f, k
	}
	now := e.nextSrc
	e.prevRowProj, e.curRowProj = e.curRowProj, e.prevRowProj
	e.prevColProj, e.curColProj = e.curColProj, e.prevColProj
	e.convert(img, now)

	lim := uint8(sharpQ)
	need := false
	static := e.static
	for i := range e.mbs {
		s := e.same(now, i%e.mw, i/e.mw)
		static[i] = s
		if !s || e.mbQ[i] > lim {
			need = true
		}
	}
	if !need {
		e.prevRowProj, e.curRowProj = e.curRowProj, e.prevRowProj
		e.prevColProj, e.curColProj = e.curColProj, e.prevColProj
		return nil, false
	}
	e.src, e.nextSrc = e.nextSrc, e.src
	e.prevRec, e.rec = e.rec, e.prevRec
	copy(e.prevMBQ, e.mbQ)
	e.q = quantAt(sharpQ)
	return e.codeFrame(sharpQ, false, static, nil, true), false
}

// looksLikeSceneCut tests an 8x4 coarse grid of interior macroblocks against (0,0) and
// global scroll candidates so full window switches skip local diamond search and emit a keyframe.
func (e *encoder) looksLikeSceneCut(globals []mv2) bool {
	x0, x1 := 0, e.mw
	if e.mw > 2 {
		x0, x1 = 1, e.mw-1
	}
	y0, y1 := 0, e.mh
	if e.mh > 2 {
		y0, y1 = 1, e.mh-1
	}
	nx := min(8, x1-x0)
	ny := min(4, y1-y0)
	if nx <= 0 || ny <= 0 {
		return false
	}
	var tmp [256]uint8
	sampled := 0
	highSAD := 0
	for gy := range ny {
		my := y0 + gy*(y1-y0)/ny
		for gx := range nx {
			mx := x0 + gx*(x1-x0)/nx
			best := e.blockMVScore(e.src.y, e.prevRec.y, mx, my, mv2{}, &tmp)
			for _, g := range globals {
				cm := e.clampMV(g, mx, my)
				if s := e.blockMVScore(e.src.y, e.prevRec.y, mx, my, cm, &tmp); s < best {
					best = s
				}
			}
			sampled++
			if best > 3200 {
				highSAD++
			}
		}
	}
	return sampled > 0 && highSAD*100 >= sampled*65
}

func (e *encoder) worstSourceMBQ(mx, my int, mv mv2) uint8 {
	px := mx*16 + int(mv.x)/4
	py := my*16 + int(mv.y)/4
	x0 := min(max(px/16, 0), e.mw-1)
	y0 := min(max(py/16, 0), e.mh-1)
	x1 := min(max((px+15)/16, 0), e.mw-1)
	y1 := min(max((py+15)/16, 0), e.mh-1)
	worst := e.prevMBQ[y0*e.mw+x0]
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if q := e.prevMBQ[y*e.mw+x]; q > worst {
				worst = q
			}
		}
	}
	return worst
}

func (e *encoder) codeFrame(q int, key bool, static []bool, globals []mv2, sharpRefresh bool) []byte {
	decisions := e.decisions
	e.body.reset()
	above := e.above
	clear(above)
	clear(e.mbs)

	nonSkipCount := 0
	intraCount := 0
	lambda := max(4, int(e.q.y[1])/2)
	limQ := uint8(q)

	for my := range e.mh {
		var left [9]uint8
		for mx := range e.mw {
			i := my*e.mw + mx
			if !key && static[i] && (!sharpRefresh || e.prevMBQ[i] <= limQ) {
				_, _, _, probs := e.findNearMVs(mx, my)
				e.copyZeroBlock(mx, my)
				e.mbs[i] = mbInfo{inter: true, mode: mvZero}
				e.mbQ[i] = e.prevMBQ[i]
				decisions[i] = mbDecision{
					info:    e.mbs[i],
					probs:   probs,
					empty:   true,
					skipped: true,
				}
				above[mx], left = [9]uint8{}, [9]uint8{}
				continue
			}
			if key {
				c := e.intraBlock(mx, my)
				e.mbs[i] = mbInfo{inter: false}
				e.mbQ[i] = limQ
				empty := c.empty()
				if !empty {
					nonSkipCount++
					c.tokens(&e.body, &above[mx], &left)
				} else {
					above[mx], left = [9]uint8{}, [9]uint8{}
				}
				intraCount++
				decisions[i] = mbDecision{info: e.mbs[i], yMode: c.yMode, uvMode: c.uvMode, empty: empty}
				continue
			}

			var dec mbDecision
			var c *coded
			if sharpRefresh && static[i] {
				dec, c = e.interZeroBlock(mx, my)
				e.mbQ[i] = limQ
			} else {
				dec, c = e.interOrIntraBlock(mx, my, globals, lambda)
				if !dec.info.inter || (c != nil && !c.empty()) {
					e.mbQ[i] = limQ
				} else if sharpRefresh {
					e.mbQ[i] = limQ
				} else {
					e.mbQ[i] = e.worstSourceMBQ(mx, my, dec.info.mv)
				}
			}
			e.mbs[i] = dec.info
			if !dec.info.inter {
				intraCount++
			}
			if c == nil || c.empty() {
				dec.empty = true
				above[mx], left = [9]uint8{}, [9]uint8{}
			} else {
				nonSkipCount++
				c.tokens(&e.body, &above[mx], &left)
			}
			decisions[i] = dec
		}
	}

	e.head.reset()
	head := &e.head
	if key {
		head.bits(0, 2) // color space (BT.601 limited range), clamping
	}
	head.bits(0, 1)         // segments
	head.bits(0, 1+6+3)     // loop filter: none
	head.bits(0, 1)         // its adjustments
	head.bits(0, 2)         // one partition of tokens
	head.bits(uint32(q), 7) // quality
	head.bits(0, 5)         // the same for all kinds of blocks
	if !key {
		head.bits(0, 2+2+2+2) // golden and altref stay; their signs
	}
	head.bits(1, 1) // probabilities stay
	if !key {
		head.bits(1, 1) // the next frame follows this one
	}
	for i := range tokenProbUpdate {
		for j := range tokenProbUpdate[i] {
			for k := range tokenProbUpdate[i][j] {
				for _, p := range tokenProbUpdate[i][j][k] {
					head.bit(p, false)
				}
			}
		}
	}
	codedProb := uint8(min(max(255*nonSkipCount/len(e.mbs), 1), 255))
	probIntra := uint8(min(max(255*intraCount/len(e.mbs), 1), 255))
	head.bits(1, 1) // blocks may be without tokens
	head.bits(uint32(codedProb), 8)
	if !key {
		head.bits(uint32(probIntra), 8) // intra probability (bit 0 = intra, bit 1 = inter)
		head.bits(255, 8)               // LAST_FRAME probability
		head.bits(128, 8)               // GOLDEN vs ALTREF (unused)
		head.bits(0, 2)                 // intra mode probs stay default
		for _, ps := range mvProbUpdate {
			for _, p := range ps {
				head.bit(p, false)
			}
		}
	}

	for i := range decisions {
		d := &decisions[i]
		head.bit(codedProb, d.empty)
		if !key {
			head.bit(probIntra, d.info.inter)
		}
		if d.info.inter {
			head.bit(255, false) // LAST_FRAME
			writeMVRef(head, d.probs, d.info.mode)
			if d.info.mode == mvNew {
				writeMVComponent(head, d.diffY, &defaultMVContext[0])
				writeMVComponent(head, d.diffX, &defaultMVContext[1])
			}
		} else {
			writeIntraModes(head, key, d.yMode, d.uvMode)
		}
	}

	first, second := head.flush(), e.body.flush()
	tag := uint32(len(first))<<5 | 1<<4 // shown
	if !key {
		tag |= 1
	}
	frame := e.out[:0]
	frame = append(frame, byte(tag), byte(tag>>8), byte(tag>>16))
	if key {
		frame = append(frame, 0x9d, 0x01, 0x2a, byte(e.w), byte(e.w>>8), byte(e.h), byte(e.h>>8))
	}
	frame = append(frame, first...)
	frame = append(frame, second...)
	e.out = frame
	return frame
}

func (e *encoder) copyZeroBlock(mx, my int) {
	stride := 16 * e.mw
	for y := range 16 {
		i := (my*16+y)*stride + mx*16
		copy(e.rec.y[i:i+16], e.prevRec.y[i:i+16])
	}
	stride /= 2
	for y := range 8 {
		i := (my*8+y)*stride + mx*8
		copy(e.rec.u[i:i+8], e.prevRec.u[i:i+8])
		copy(e.rec.v[i:i+8], e.prevRec.v[i:i+8])
	}
}

// convert converts img to BT.601 YUV420 (replicated to whole MBs) and accumulates
// 1D row (3 horizontal bands) and column luma projections for scroll discovery.
func (e *encoder) convert(img *image.RGBA, to yuv) {
	stride := 16 * e.mw
	uvStride := 8 * e.mw
	w, h := e.w, e.h
	rowSum := e.curRowProj
	colSum := e.curColProj
	clear(rowSum)
	clear(colSum)
	b1 := w / 3
	b2 := 2 * w / 3
	cy0 := h / 8
	cy1 := h - h/8

	pix := img.Pix
	pStride := img.Stride
	evenW := w &^ 1
	evenH := h &^ 1
	b1e := b1 &^ 1
	b2e := b2 &^ 1
	yOut := to.y
	uOut := to.u
	vOut := to.v
	for y := 0; y < evenH; y += 2 {
		r0 := pix[y*pStride : y*pStride+evenW*4]
		r1 := pix[(y+1)*pStride : (y+1)*pStride+evenW*4]
		yr0 := yOut[y*stride : y*stride+evenW]
		yr1 := yOut[(y+1)*stride : (y+1)*stride+evenW]
		uy := (y >> 1) * uvStride
		uRow := uOut[uy : uy+evenW>>1]
		vRow := vOut[uy : uy+evenW>>1]
		var rs0, rs1, rs2, rs3, rs4, rs5 int32
		inColY := y >= cy0 && y < cy1
		for x := 0; x < evenW; x += 2 {
			px := x * 4
			r00, g00, b00 := int32(r0[px]), int32(r0[px+1]), int32(r0[px+2])
			r01, g01, b01 := int32(r0[px+4]), int32(r0[px+5]), int32(r0[px+6])
			r10, g10, b10 := int32(r1[px]), int32(r1[px+1]), int32(r1[px+2])
			r11, g11, b11 := int32(r1[px+4]), int32(r1[px+5]), int32(r1[px+6])
			l00 := uint8((16829*r00 + 33039*g00 + 6416*b00 + 1<<15 + 16<<16) >> 16)
			l01 := uint8((16829*r01 + 33039*g01 + 6416*b01 + 1<<15 + 16<<16) >> 16)
			l10 := uint8((16829*r10 + 33039*g10 + 6416*b10 + 1<<15 + 16<<16) >> 16)
			l11 := uint8((16829*r11 + 33039*g11 + 6416*b11 + 1<<15 + 16<<16) >> 16)
			yr0[x], yr0[x+1] = l00, l01
			yr1[x], yr1[x+1] = l10, l11
			rs := r00 + r01 + r10 + r11
			gs := g00 + g01 + g10 + g11
			bs := b00 + b01 + b10 + b11
			ui := x >> 1
			uRow[ui] = uint8((-9714*rs - 19070*gs + 28784*bs + 1<<17 + 128<<18) >> 18)
			vRow[ui] = uint8((28784*rs - 24103*gs - 4681*bs + 1<<17 + 128<<18) >> 18)
			if x < b1e {
				rs0 += int32(l00)
				rs1 += int32(l10)
			} else if x < b2e {
				rs2 += int32(l00)
				rs3 += int32(l10)
			} else {
				rs4 += int32(l00)
				rs5 += int32(l10)
			}
			if inColY {
				colSum[x] += int32(l00)
				colSum[x+1] += int32(l01)
			}
		}
		rowSum[y][0], rowSum[y][1], rowSum[y][2] = rs0, rs2, rs4
		rowSum[y+1][0], rowSum[y+1][1], rowSum[y+1][2] = rs1, rs3, rs5
	}
	// Handle odd right/bottom edge and padding to whole 16x16 macroblocks.
	for y := 0; y < 16*e.mh; y += 2 {
		startX := evenW
		if y >= evenH {
			startX = 0
		}
		y0 := min(y, h-1)
		y1 := min(y+1, h-1)
		r0 := pix[y0*pStride:]
		r1 := pix[y1*pStride:]
		uy := (y >> 1) * uvStride
		yr0 := y * stride
		yr1 := (y + 1) * stride
		for x := startX; x < stride; x += 2 {
			x0 := min(x, w-1) * 4
			x1 := min(x+1, w-1) * 4
			r00, g00, b00 := int32(r0[x0]), int32(r0[x0+1]), int32(r0[x0+2])
			r01, g01, b01 := int32(r0[x1]), int32(r0[x1+1]), int32(r0[x1+2])
			r10, g10, b10 := int32(r1[x0]), int32(r1[x0+1]), int32(r1[x0+2])
			r11, g11, b11 := int32(r1[x1]), int32(r1[x1+1]), int32(r1[x1+2])
			l00 := uint8((16829*r00 + 33039*g00 + 6416*b00 + 1<<15 + 16<<16) >> 16)
			l01 := uint8((16829*r01 + 33039*g01 + 6416*b01 + 1<<15 + 16<<16) >> 16)
			l10 := uint8((16829*r10 + 33039*g10 + 6416*b10 + 1<<15 + 16<<16) >> 16)
			l11 := uint8((16829*r11 + 33039*g11 + 6416*b11 + 1<<15 + 16<<16) >> 16)
			yOut[yr0+x], yOut[yr0+x+1] = l00, l01
			yOut[yr1+x], yOut[yr1+x+1] = l10, l11
			rs := r00 + r01 + r10 + r11
			gs := g00 + g01 + g10 + g11
			bs := b00 + b01 + b10 + b11
			ui := uy + x>>1
			uOut[ui] = uint8((-9714*rs - 19070*gs + 28784*bs + 1<<17 + 128<<18) >> 18)
			vOut[ui] = uint8((28784*rs - 24103*gs - 4681*bs + 1<<17 + 128<<18) >> 18)
		}
	}
	// Normalize projections to 0..4080 (16x luma) scale to preserve sub-luma text line gaps.
	bandW := [3]int32{max(1, int32((b1+1)/2)), max(1, int32((b2-b1+1)/2)), max(1, int32((w-b2+1)/2))}
	for y := range h {
		rowSum[y][0] = rowSum[y][0] * 16 / bandW[0]
		rowSum[y][1] = rowSum[y][1] * 16 / bandW[1]
		rowSum[y][2] = rowSum[y][2] * 16 / bandW[2]
	}
	colCnt := max(1, int32((cy1-cy0+1)/2))
	for x := range w {
		colSum[x] = colSum[x] * 16 / colCnt
	}
}

func (e *encoder) same(now yuv, mx, my int) bool {
	rows := func(a, b []uint8, side int) bool {
		stride := side * e.mw
		for y := range side {
			i := (my*side+y)*stride + mx*side
			if string(a[i:i+side]) != string(b[i:i+side]) {
				return false
			}
		}
		return true
	}
	return rows(e.src.y, now.y, 16) && rows(e.src.u, now.u, 8) && rows(e.src.v, now.v, 8)
}

// The ways a block is foretold from what is above and left of it.
const (
	dcPred = iota
	vPred
	hPred
	tmPred
)

// coded is a 16x16 block as it goes into the frame: levels in the order of the zigzag.
type coded struct {
	yMode, uvMode int
	y2            [16]int32
	y             [16][16]int32 // from the second on
	uv            [8][16]int32
	any           bool
}

func (c *coded) empty() bool { return !c.any }

func (e *encoder) encodeResidual(mx, my int, predY *[256]uint8, predUV *[2][64]uint8) *coded {
	c := &e.codedScratch
	*c = coded{}
	stride := 16 * e.mw
	var res [16][16]int32
	var dc [16]int32
	src := e.src.y[(my*stride+mx)*16:]
	for b := range 16 {
		x, y := b%4*4, b/4*4
		res[b] = fdct(src[y*stride+x:], stride, predY[y*16+x:], 16)
		dc[b] = res[b][0]
	}
	y2 := fwht(dc)
	c.y2 = c.quantize(&y2, e.q.y2, 0)
	for b := range 16 {
		c.y[b] = c.quantize(&res[b], e.q.y, 1)
	}
	uvStride := stride / 2
	var uvRes [8][16]int32
	for p, srcPlane := range [2][]uint8{e.src.u, e.src.v} {
		at := (my*uvStride + mx) * 8
		for b := range 4 {
			x, y := b%2*4, b/2*4
			r := fdct(srcPlane[at+y*uvStride+x:], uvStride, predUV[p][y*8+x:], 8)
			c.uv[p*4+b] = c.quantize(&r, e.q.uv, 0)
			uvRes[p*4+b] = r
		}
	}
	rec := e.rec.y[(my*stride+mx)*16:]
	if !c.any {
		// Bit-exact match with decoder skipping IDCT when skip_coeff == 1.
		for y := range 16 {
			copy(rec[y*stride:y*stride+16], predY[y*16:y*16+16])
		}
		for p, plane := range [2][]uint8{e.rec.u, e.rec.v} {
			at := (my*uvStride + mx) * 8
			for y := range 8 {
				copy(plane[at+y*uvStride:at+y*uvStride+8], predUV[p][y*8:y*8+8])
			}
		}
		return c
	}
	dc = iwht(y2)
	for b := range 16 {
		x, y := b%4*4, b/4*4
		res[b][0] = dc[b]
		idct(&res[b], predY[y*16+x:], 16, rec[y*stride+x:], stride)
	}
	for p, dstPlane := range [2][]uint8{e.rec.u, e.rec.v} {
		at := (my*uvStride + mx) * 8
		for b := range 4 {
			x, y := b%2*4, b/2*4
			idct(&uvRes[p*4+b], predUV[p][y*8+x:], 8, dstPlane[at+y*uvStride+x:], uvStride)
		}
	}
	return c
}

// intraBlock codes one intra macroblock and draws it into rec as a player will.
func (e *encoder) intraBlock(mx, my int) *coded {
	var pred [256]uint8
	var predUV [2][64]uint8
	stride := 16 * e.mw
	yMode, _ := predict(e.src.y, e.rec.y, stride, mx, my, 16, pred[:])
	uvMode := predictUV(e, mx, my, &predUV)
	c := e.encodeResidual(mx, my, &pred, &predUV)
	c.yMode, c.uvMode = yMode, uvMode
	return c
}

func (e *encoder) interZeroBlock(mx, my int) (mbDecision, *coded) {
	_, _, _, probs := e.findNearMVs(mx, my)
	stride := 16 * e.mw
	uvStride := stride / 2
	var predY [256]uint8
	var predUV [2][64]uint8
	for y := range 16 {
		i := (my*16+y)*stride + mx*16
		copy(predY[y*16:y*16+16], e.prevRec.y[i:i+16])
	}
	for y := range 8 {
		i := (my*8+y)*uvStride + mx*8
		copy(predUV[0][y*8:y*8+8], e.prevRec.u[i:i+8])
		copy(predUV[1][y*8:y*8+8], e.prevRec.v[i:i+8])
	}
	c := e.encodeResidual(mx, my, &predY, &predUV)
	return mbDecision{
		info:  mbInfo{inter: true, mode: mvZero},
		probs: probs,
	}, c
}

func (e *encoder) interOrIntraBlock(mx, my int, globals []mv2, lambda int) (mbDecision, *coded) {
	nearest, near, best, probs := e.findNearMVs(mx, my)
	stride := 16 * e.mw
	fullH := 16 * e.mh
	var predY, tmp [256]uint8

	bestMode := mvZero
	bestMV := mv2{}
	bestSAD := e.blockMVScore(e.src.y, e.prevRec.y, mx, my, mv2{}, &predY)
	bestCost := bestSAD + lambda*1
	bestDiffY, bestDiffX := 0, 0

	tryMode := func(mode uint8, raw mv2) {
		cm := e.clampMV(raw, mx, my)
		modeBits := 2
		dy, dx := 0, 0
		switch mode {
		case mvNearest:
			if cm == (mv2{}) {
				return
			}
			modeBits = 2
		case mvNear:
			if cm == (mv2{}) || cm == nearest {
				return
			}
			modeBits = 3
		case mvNew:
			if cm == (mv2{}) || cm == nearest || cm == near {
				return
			}
			dy = int(cm.y-best.y) >> 1
			dx = int(cm.x-best.x) >> 1
			if dy < -1023 || dy > 1023 || dx < -1023 || dx > 1023 {
				return
			}
			// Ensure decoder reconstruction (best + (diff<<1), clamped) equals cm.
			rec := e.clampMV(mv2{y: best.y + int16(dy*2), x: best.x + int16(dx*2)}, mx, my)
			if rec != cm {
				return
			}
			modeBits = 4 + mvComponentBits(dy) + mvComponentBits(dx)
		}
		sad := e.blockMVScore(e.src.y, e.prevRec.y, mx, my, cm, &tmp)
		cost := sad + lambda*modeBits
		if cost < bestCost {
			bestMode, bestMV, bestSAD, bestCost = mode, cm, sad, cost
			bestDiffY, bestDiffX = dy, dx
			predY = tmp
		}
	}

	tryMode(mvNearest, nearest)
	tryMode(mvNear, near)
	for _, g := range globals {
		tryMode(mvNew, g)
	}
	diamondThresh := 384
	intraThresh := 512
	if len(globals) > 0 && bestMV != (mv2{}) {
		diamondThresh = 3200
		intraThresh = 2400
	}
	if bestSAD > diamondThresh {
		dm, _ := e.localDiamondSearch(e.src.y, mx, my, bestMV, &tmp)
		if dm != (mv2{}) {
			tryMode(mvNew, dm)
		}
	}

	// Skip 16x16 intra search when inter prediction already matches tightly.
	if bestSAD > intraThresh {
		var intraY [256]uint8
		yMode, intraSAD := predict(e.src.y, e.rec.y, stride, mx, my, 16, intraY[:])
		if intraSAD+lambda*4 < bestCost {
			var predUV [2][64]uint8
			uvMode := predictUV(e, mx, my, &predUV)
			c := e.encodeResidual(mx, my, &intraY, &predUV)
			c.yMode, c.uvMode = yMode, uvMode
			return mbDecision{
				info:   mbInfo{inter: false},
				yMode:  yMode,
				uvMode: uvMode,
			}, c
		}
	}
	var predUV [2][64]uint8
	uvX8 := chromaMV(int(bestMV.x))
	uvY8 := chromaMV(int(bestMV.y))
	interpPlane(e.prevRec.u, stride/2, fullH/2, mx*8, my*8, uvX8, uvY8, 8, predUV[0][:])
	interpPlane(e.prevRec.v, stride/2, fullH/2, mx*8, my*8, uvX8, uvY8, 8, predUV[1][:])
	c := e.encodeResidual(mx, my, &predY, &predUV)
	return mbDecision{
		info:  mbInfo{inter: true, mode: bestMode, mv: bestMV},
		probs: probs,
		diffY: bestDiffY,
		diffX: bestDiffX,
	}, c
}

var zigzag = [16]int{0, 1, 4, 8, 5, 2, 3, 6, 9, 12, 13, 10, 7, 11, 14, 15}

// quantize rounds the coefficients to steps of q, leaving in them what a player gets back.
func (c *coded) quantize(co *[16]int32, q [2]int32, from int) (levels [16]int32) {
	for i := from; i < 16; i++ {
		at := zigzag[i]
		step := q[min(i, 1)]
		v := co[at]
		l := min((max(v, -v)+step*3/8)/step, 2047)
		if v < 0 {
			l = -l
		}
		levels[i], co[at] = l, l*step
		c.any = c.any || l != 0
	}
	return levels
}

// edges are the pixels above and left of a block of rec and the corner, as a player takes them
// at the picture's edge.
func edges(rec []uint8, stride, mx, my, side int) (top, left [16]uint8, corner uint8) {
	at := (my*stride + mx) * side
	for i := range side {
		top[i], left[i] = 127, 129
		if my > 0 {
			top[i] = rec[at-stride+i]
		}
		if mx > 0 {
			left[i] = rec[at+i*stride-1]
		}
	}
	switch {
	case my == 0:
		corner = 127
	case mx == 0:
		corner = 129
	default:
		corner = rec[at-stride-1]
	}
	return top, left, corner
}

func foretell(mode int, rec []uint8, stride, mx, my, side int, to []uint8) {
	top, left, corner := edges(rec, stride, mx, my, side)
	dc, n := 0, 0
	for i := range side {
		if my > 0 {
			dc += int(top[i])
			n++
		}
		if mx > 0 {
			dc += int(left[i])
			n++
		}
	}
	if n == 0 {
		dc = 128
	} else {
		dc = (dc + n/2) / n
	}
	for y := range side {
		row := to[y*side : (y+1)*side]
		for x := range row {
			switch mode {
			case dcPred:
				row[x] = uint8(dc)
			case vPred:
				row[x] = top[x]
			case hPred:
				row[x] = left[y]
			case tmPred:
				row[x] = clip(int32(left[y]) + int32(top[x]) - int32(corner))
			}
		}
	}
}

func distance(src []uint8, stride int, pred []uint8, side int) (d int) {
	for y := range side {
		a, b := src[y*stride:y*stride+side], pred[y*side:(y+1)*side]
		for x := range a {
			v := int(a[x]) - int(b[x])
			d += max(v, -v)
		}
	}
	return d
}

// predict puts the nearest of the ways into to and returns its mode and SAD.
func predict(src, rec []uint8, stride, mx, my, side int, to []uint8) (best, least int) {
	var try [256]uint8
	least = -1
	for mode := range 4 {
		foretell(mode, rec, stride, mx, my, side, try[:])
		if d := distance(src[(my*stride+mx)*side:], stride, try[:], side); least < 0 || d < least {
			best, least = mode, d
			copy(to, try[:side*side])
		}
	}
	return best, least
}

func predictUV(e *encoder, mx, my int, to *[2][64]uint8) (best int) {
	stride := 8 * e.mw
	at := (my*stride + mx) * 8
	least := -1
	for mode := range 4 {
		var try [2][64]uint8
		foretell(mode, e.rec.u, stride, mx, my, 8, try[0][:])
		foretell(mode, e.rec.v, stride, mx, my, 8, try[1][:])
		if d := distance(e.src.u[at:], stride, try[0][:], 8) + distance(e.src.v[at:], stride, try[1][:], 8); least < 0 || d < least {
			best, least, *to = mode, d, try
		}
	}
	return best
}

func clip(v int32) uint8 { return uint8(min(max(v, 0), 255)) }

func bit(on bool) int32 {
	if on {
		return 1
	}
	return 0
}

// fdct and fwht are libvpx's transforms, idct and iwht the ones the format prescribes.
func fdct(src []uint8, stride int, pred []uint8, pstride int) (o [16]int32) {
	var t [16]int32
	for y := range 4 {
		var d [4]int32
		for x := range d {
			d[x] = int32(src[y*stride+x]) - int32(pred[y*pstride+x])
		}
		a, b, c, e := (d[0]+d[3])*8, (d[1]+d[2])*8, (d[1]-d[2])*8, (d[0]-d[3])*8
		t[y*4], t[y*4+2] = a+b, a-b
		t[y*4+1] = (c*2217 + e*5352 + 14500) >> 12
		t[y*4+3] = (e*2217 - c*5352 + 7500) >> 12
	}
	for x := range 4 {
		a, b, c, e := t[x]+t[12+x], t[4+x]+t[8+x], t[4+x]-t[8+x], t[x]-t[12+x]
		o[x], o[8+x] = (a+b+7)>>4, (a-b+7)>>4
		o[4+x] = (c*2217+e*5352+12000)>>16 + bit(e != 0)
		o[12+x] = (e*2217 - c*5352 + 51000) >> 16
	}
	return o
}

func fwht(in [16]int32) (o [16]int32) {
	var t [16]int32
	for y := range 4 {
		d := in[y*4 : y*4+4]
		a, b, c, e := (d[0]+d[2])*4, (d[0]-d[2])*4, (d[1]-d[3])*4, (d[1]+d[3])*4
		t[y*4], t[y*4+1], t[y*4+2], t[y*4+3] = a+e+bit(a != 0), b+c, b-c, a-e
	}
	for x := range 4 {
		a, b, c, e := t[x]+t[8+x], t[x]-t[8+x], t[4+x]-t[12+x], t[4+x]+t[12+x]
		for i, v := range [4]int32{a + e, b + c, b - c, a - e} {
			o[i*4+x] = (v + bit(v < 0) + 3) >> 3
		}
	}
	return o
}

func iwht(in [16]int32) (o [16]int32) {
	var t [16]int32
	for x := range 4 {
		a, b, c, d := in[x]+in[12+x], in[4+x]+in[8+x], in[4+x]-in[8+x], in[x]-in[12+x]
		t[x], t[4+x], t[8+x], t[12+x] = a+b, c+d, a-b, d-c
	}
	for y := range 4 {
		r := t[y*4 : y*4+4]
		a, b, c, d := r[0]+r[3], r[1]+r[2], r[1]-r[2], r[0]-r[3]
		o[y*4], o[y*4+1], o[y*4+2], o[y*4+3] = (a+b+3)>>3, (c+d+3)>>3, (a-b+3)>>3, (d-c+3)>>3
	}
	return o
}

func idct(co *[16]int32, pred []uint8, pstride int, to []uint8, stride int) {
	turn := func(a, b, c, d int32) (int32, int32, int32, int32) {
		p, q := a+c, a-c
		r := (b*35468)>>16 - (d + (d*20091)>>16)
		s := b + (b*20091)>>16 + (d*35468)>>16
		return p + s, q + r, q - r, p - s
	}
	var t [16]int32
	for x := range 4 {
		t[x], t[4+x], t[8+x], t[12+x] = turn(co[x], co[4+x], co[8+x], co[12+x])
	}
	for y := range 4 {
		a, b, c, d := turn(t[y*4], t[y*4+1], t[y*4+2], t[y*4+3])
		for x, v := range [4]int32{a, b, c, d} {
			to[y*stride+x] = clip(int32(pred[y*pstride+x]) + (v+4)>>3)
		}
	}
}

func writeIntraModes(w *boolWriter, key bool, yMode, uvMode int) {
	uv := [3]uint8{162, 101, 204}
	if key {
		uv = [3]uint8{142, 114, 183}
		w.bit(145, true)
		w.bit(156, yMode >= hPred)
		if yMode >= hPred {
			w.bit(128, yMode == tmPred)
		} else {
			w.bit(163, yMode == vPred)
		}
	} else {
		w.bit(112, yMode != dcPred)
		if yMode != dcPred {
			w.bit(86, yMode == tmPred)
			if yMode == tmPred {
				w.bit(37, false)
			} else {
				w.bit(140, yMode == hPred)
			}
		}
	}
	for mode := range 3 {
		w.bit(uv[mode], uvMode != mode)
		if uvMode == mode {
			break
		}
	}
}

func (c *coded) tokens(w *boolWriter, above, left *[9]uint8) {
	put := func(kind, from int, levels *[16]int32, a, l *uint8) {
		some := tokens(w, &tokenProb[kind], from, int(*a+*l), levels)
		*a, *l = some, some
	}
	put(1, 0, &c.y2, &above[8], &left[8])
	for b := range 16 {
		put(0, 1, &c.y[b], &above[b%4], &left[b/4])
	}
	for b := range 8 {
		put(2, 0, &c.uv[b], &above[4+b/4*2+b%2], &left[4+b/4*2+b/2%2])
	}
}

var bands = [17]int{0, 1, 2, 3, 6, 4, 5, 6, 6, 6, 6, 6, 6, 6, 6, 7, 0}

// The larger levels: from which, and the probabilities of the bits that say how far above it.
var large = [6]struct {
	from  int32
	extra []uint8
}{
	{5, []uint8{159}},
	{7, []uint8{165, 145}},
	{11, []uint8{173, 148, 140}},
	{19, []uint8{176, 155, 140, 135}},
	{35, []uint8{180, 157, 141, 134, 130}},
	{67, []uint8{254, 254, 243, 230, 196, 177, 153, 140, 133, 130, 129}},
}

func tokens(w *boolWriter, probs *[8][3][11]uint8, from, ctx int, levels *[16]int32) (some uint8) {
	last := 15
	for last >= from && levels[last] == 0 {
		last--
	}
	p := &probs[bands[from]][ctx]
	if last < from {
		w.bit(p[0], false)
		return 0
	}
	w.bit(p[0], true)
	for i := from; ; {
		v := levels[i]
		i++
		if v == 0 {
			w.bit(p[1], false)
			p = &probs[bands[i]][0]
			continue
		}
		w.bit(p[1], true)
		l := max(v, -v)
		w.bit(p[2], l > 1)
		next := &probs[bands[i]][1]
		if l > 1 {
			next = &probs[bands[i]][2]
			w.bit(p[3], l > 4)
			if l <= 4 {
				if w.bit(p[4], l > 2); l > 2 {
					w.bit(p[5], l == 4)
				}
			} else {
				n := 5
				for l < large[n].from {
					n--
				}
				if w.bit(p[6], n > 1); n < 2 {
					w.bit(p[7], n == 1)
				} else {
					w.bit(p[8], n > 3)
					w.bit(p[9+bit(n > 3)], n%2 == 1)
				}
				for j, e := range large[n].extra {
					w.bit(e, (l-large[n].from)>>(len(large[n].extra)-1-j)&1 != 0)
				}
			}
		}
		w.bit(128, v < 0)
		if i == 16 {
			return 1
		}
		p = next
		w.bit(p[0], i <= last)
		if i > last {
			return 1
		}
	}
}

// boolWriter is the format's arithmetic coder.
type boolWriter struct {
	out         []byte
	low, spread uint32
	left        int
}

func (w *boolWriter) init()  { w.spread, w.left = 255, 24 }
func (w *boolWriter) reset() { w.out, w.low, w.spread, w.left = w.out[:0], 0, 255, 24 }

func (w *boolWriter) carry() {
	i := len(w.out) - 1
	for ; w.out[i] == 255; i-- {
		w.out[i] = 0
	}
	w.out[i]++
}

// bit writes one that is not set with a probability of p in 256.
func (w *boolWriter) bit(p uint8, set bool) {
	split := 1 + (w.spread-1)*uint32(p)>>8
	if set {
		w.low += split
		w.spread -= split
	} else {
		w.spread = split
	}
	for w.spread < 128 {
		w.spread <<= 1
		if w.low&(1<<31) != 0 {
			w.carry()
		}
		w.low <<= 1
		if w.left--; w.left == 0 {
			w.out = append(w.out, byte(w.low>>24))
			w.low &= 1<<24 - 1
			w.left = 8
		}
	}
}

// bits writes the low n bits of v, the highest first.
func (w *boolWriter) bits(v uint32, n int) {
	for n--; n >= 0; n-- {
		w.bit(128, v>>n&1 != 0)
	}
}

func (w *boolWriter) flush() []byte {
	if w.low&(1<<(32-w.left)) != 0 {
		w.carry()
	}
	v := w.low << (w.left & 7)
	for range w.left >> 3 {
		v <<= 8
	}
	return append(w.out, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}
