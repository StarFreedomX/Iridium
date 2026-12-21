//go:build linux

package icu

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/composite"
	"github.com/jezek/xgb/shape"
	x "github.com/jezek/xgb/xproto"
)

const (
	pointerStay     = 15 * time.Second
	pointerFade     = 250 * time.Millisecond
	pointerPressMin = 140 * time.Millisecond
	pointerPressed  = 0.82
)

// X11 runs its overlay inside the backend process; no separate AppKit-style helper is required.
func RunPointer() {}

func (b *xDesktop) peepWinID() x.Window {
	if b.peep == nil {
		return 0
	}
	return b.peep.win
}

func (b *xDesktop) showPointer(rx, ry int16, pressed bool, target x.Window) {
	if !b.peepTried {
		b.peepTried = true
		if b.composite && b.shape && b.setup.ImageByteOrder == x.ImageOrderLSBFirst {
			if vis, ok := findARGB32Visual(b.screen, b.setup.PixmapFormats); ok && hasX11Compositor(b.c, b.screenIndex()) {
				b.peep = openXPeepholeOverlay(b.env, vis)
			}
		}
	}
	if b.peep != nil {
		b.peep.send(rx, ry, pressed, target)
		return
	}

	// Uncomposited X11 fallback (e.g. Xvfb / Xtigervnc): 24-bit shaped cursor marker.
	if b.marker == 0 {
		b.marker = b.createMarker()
		if b.marker == 0 {
			b.shape = false
			return
		}
	}
	values := []uint32{uint32(int32(rx) - int32(pointerHotX)), uint32(int32(ry) - int32(math.Round(pointerHotY))), x.StackModeAbove}
	x.ConfigureWindow(b.c, b.marker, x.ConfigWindowX|x.ConfigWindowY|x.ConfigWindowStackMode, values)
	x.MapWindow(b.c, b.marker)
}

func (b *xDesktop) screenIndex() int {
	for i := range b.setup.Roots {
		if b.setup.Roots[i].Root == b.root {
			return i
		}
	}
	return 0
}

func findARGB32Visual(scr *x.ScreenInfo, formats []x.Format) (x.VisualInfo, bool) {
	if scr == nil {
		return x.VisualInfo{}, false
	}
	hasDepth32Bpp32 := false
	for _, f := range formats {
		if f.Depth == 32 && f.BitsPerPixel == 32 {
			hasDepth32Bpp32 = true
			break
		}
	}
	if !hasDepth32Bpp32 {
		return x.VisualInfo{}, false
	}
	for _, d := range scr.AllowedDepths {
		if d.Depth != 32 {
			continue
		}
		for _, v := range d.Visuals {
			if v.Class == x.VisualClassTrueColor &&
				v.RedMask == 0xff0000 && v.GreenMask == 0x00ff00 && v.BlueMask == 0x0000ff {
				return v, true
			}
		}
	}
	return x.VisualInfo{}, false
}

func hasX11Compositor(c *xgb.Conn, screenIdx int) bool {
	name := fmt.Sprintf("_NET_WM_CM_S%d", screenIdx)
	atom, err := x.InternAtom(c, false, uint16(len(name)), name).Reply()
	if err != nil || atom == nil || atom.Atom == 0 {
		return false
	}
	sel, err := x.GetSelectionOwner(c, atom.Atom).Reply()
	return err == nil && sel != nil && sel.Owner != x.WindowNone
}

type xPeepMove struct {
	rx, ry  int16
	pressed bool
	target  x.Window
}

type xPeepholeOverlay struct {
	mu      sync.Mutex
	c       *xgb.Conn
	root    x.Window
	win     x.Window
	pix     x.Pixmap
	gc      x.Gcontext
	cmap    x.Colormap
	vis     x.VisualInfo
	setup   *x.SetupInfo
	screen  *x.ScreenInfo
	mapped  bool
	capHide bool
	moves   chan xPeepMove
	stop    chan struct{}
	done    chan struct{}
}

func openXPeepholeOverlay(env map[string]string, vis x.VisualInfo) *xPeepholeOverlay {
	c, err := dialX(env)
	if err != nil {
		return nil
	}
	if composite.Init(c) != nil || shape.Init(c) != nil {
		c.Close()
		return nil
	}
	s := x.Setup(c)
	scr := s.DefaultScreen(c)
	root := scr.Root
	const n = uint16(peepholeCanvasSizePt)

	cmap, err := x.NewColormapId(c)
	if err != nil || x.CreateColormapChecked(c, x.ColormapAllocNone, cmap, root, vis.VisualId).Check() != nil {
		c.Close()
		return nil
	}
	win, err := x.NewWindowId(c)
	if err != nil {
		x.FreeColormap(c, cmap)
		c.Close()
		return nil
	}
	// Depth-32 child of a depth-24 root requires BackPixel, BorderPixel, OverrideRedirect, and Colormap in ascending bit order.
	mask := uint32(x.CwBackPixel | x.CwBorderPixel | x.CwOverrideRedirect | x.CwColormap)
	vals := []uint32{0, 0, 1, uint32(cmap)}
	if x.CreateWindowChecked(c, 32, win, root, 0, 0, n, n, 0, x.WindowClassInputOutput, vis.VisualId, mask, vals).Check() != nil {
		x.FreeColormap(c, cmap)
		c.Close()
		return nil
	}
	if shape.RectanglesChecked(c, shape.SoSet, shape.SkInput, x.ClipOrderingUnsorted, win, 0, 0, nil).Check() != nil {
		x.DestroyWindow(c, win)
		x.FreeColormap(c, cmap)
		c.Close()
		return nil
	}
	pix, err := x.NewPixmapId(c)
	if err != nil || x.CreatePixmapChecked(c, 32, pix, x.Drawable(win), n, n).Check() != nil {
		x.DestroyWindow(c, win)
		x.FreeColormap(c, cmap)
		c.Close()
		return nil
	}
	gc, err := x.NewGcontextId(c)
	if err != nil || x.CreateGCChecked(c, gc, x.Drawable(pix), 0, nil).Check() != nil {
		x.FreePixmap(c, pix)
		x.DestroyWindow(c, win)
		x.FreeColormap(c, cmap)
		c.Close()
		return nil
	}
	_ = x.ChangeWindowAttributesChecked(c, win, x.CwBackPixmap, []uint32{uint32(pix)}).Check()

	p := &xPeepholeOverlay{
		c:      c,
		root:   root,
		win:    win,
		pix:    pix,
		gc:     gc,
		cmap:   cmap,
		vis:    vis,
		setup:  s,
		screen: scr,
		moves:  make(chan xPeepMove, 64),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	go p.loop()
	return p
}

func (p *xPeepholeOverlay) send(rx, ry int16, pressed bool, target x.Window) {
	select {
	case p.moves <- xPeepMove{rx: rx, ry: ry, pressed: pressed, target: target}:
	default:
	}
}

func (p *xPeepholeOverlay) hideForCapture() func() {
	p.mu.Lock()
	wasMapped := p.mapped
	p.capHide = true
	if wasMapped {
		x.UnmapWindow(p.c, p.win)
		_, _ = x.GetInputFocus(p.c).Reply()
	}
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		p.capHide = false
		if p.mapped {
			x.MapWindow(p.c, p.win)
			_, _ = x.GetInputFocus(p.c).Reply()
		}
		p.mu.Unlock()
	}
}

func (p *xPeepholeOverlay) Close() {
	close(p.stop)
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	x.FreeGC(p.c, p.gc)
	x.FreePixmap(p.c, p.pix)
	x.DestroyWindow(p.c, p.win)
	x.FreeColormap(p.c, p.cmap)
	p.c.Close()
}

func (p *xPeepholeOverlay) isTargetOccludedAt(target x.Window, rx, ry int) (occluded bool, tx, ty, tw, th int, tvis x.Visualid) {
	if target == 0 {
		return false, 0, 0, 0, 0, 0
	}
	a, ae := x.GetWindowAttributes(p.c, target).Reply()
	g, ge := x.GetGeometry(p.c, x.Drawable(target)).Reply()
	tr, te := x.TranslateCoordinates(p.c, target, p.root, 0, 0).Reply()
	if ae != nil || ge != nil || te != nil || a == nil || g == nil || tr == nil || a.MapState != x.MapStateViewable {
		return false, 0, 0, 0, 0, 0
	}
	tx, ty, tw, th, tvis = int(tr.DstX), int(tr.DstY), int(g.Width), int(g.Height), a.Visual
	if rx < tx || ry < ty || rx >= tx+tw || ry >= ty+th {
		return false, 0, 0, 0, 0, 0
	}
	// Walk root QueryTree from topmost downward until we hit target (or the WM frame ancestor wrapping target).
	tree, err := x.QueryTree(p.c, p.root).Reply()
	if err != nil || tree == nil {
		return false, 0, 0, 0, 0, 0
	}
	// Resolve target's direct child under root (WM decoration frame when reparented).
	topTarget := target
	for cur, depth := target, 0; cur != 0 && cur != p.root && depth < 8; depth++ {
		qt, err := x.QueryTree(p.c, cur).Reply()
		if err != nil || qt == nil || qt.Parent == 0 {
			break
		}
		if qt.Parent == p.root {
			topTarget = cur
			break
		}
		cur = qt.Parent
	}
	covered := false
	for i := len(tree.Children) - 1; i >= 0; i-- {
		w := tree.Children[i]
		if w == p.win {
			continue
		}
		if w == topTarget {
			return covered, tx, ty, tw, th, tvis
		}
		wa, err := x.GetWindowAttributes(p.c, w).Reply()
		if err != nil || wa == nil || wa.MapState != x.MapStateViewable || wa.Class != x.WindowClassInputOutput {
			continue
		}
		wg, err := x.GetGeometry(p.c, x.Drawable(w)).Reply()
		if err != nil || wg == nil || wg.Width < 24 || wg.Height < 24 {
			continue
		}
		if rx >= int(wg.X) && ry >= int(wg.Y) && rx < int(wg.X)+int(wg.Width) && ry < int(wg.Y)+int(wg.Height) {
			covered = true
		}
	}
	return false, 0, 0, 0, 0, 0
}

func (p *xPeepholeOverlay) captureTargetCrop(srcBGRA []byte, canvasPx, winX, winY int, target x.Window, tx, ty, tw, th int, tvis x.Visualid) bool {
	clear(srcBGRA)
	if target == 0 || tw <= 0 || th <= 0 {
		return false
	}
	ix0 := max(winX, tx)
	iy0 := max(winY, ty)
	ix1 := min(winX+canvasPx, tx+tw)
	iy1 := min(winY+canvasPx, ty+th)
	if ix0 >= ix1 || iy0 >= iy1 {
		return false
	}
	pix, err := x.NewPixmapId(p.c)
	if err != nil {
		return false
	}
	if err = composite.NameWindowPixmapChecked(p.c, target, pix).Check(); err != nil {
		return false
	}
	defer x.FreePixmap(p.c, pix)

	// Account for any X11 window border inside NameWindowPixmap.
	bw := 0
	if g, err := x.GetGeometry(p.c, x.Drawable(target)).Reply(); err == nil && g != nil {
		bw = int(g.BorderWidth)
	}
	cw, ch := ix1-ix0, iy1-iy0
	ox, oy := int16((ix0-tx)+bw), int16((iy0-ty)+bw)
	rep, err := x.GetImage(p.c, x.ImageFormatZPixmap, x.Drawable(pix), ox, oy, uint16(cw), uint16(ch), ^uint32(0)).Reply()
	if err != nil || rep == nil {
		return false
	}
	var fmtInfo x.Format
	for _, f := range p.setup.PixmapFormats {
		if f.Depth == rep.Depth {
			fmtInfo = f
			break
		}
	}
	for _, d := range p.screen.AllowedDepths {
		for _, v := range d.Visuals {
			if v.VisualId == tvis {
				rgba, err := decodeXImage(rep.Data, cw, ch, fmtInfo, v, p.setup.ImageByteOrder)
				if err != nil || rgba == nil {
					return false
				}
				rgbaToPremulBGRA(srcBGRA, canvasPx, rgba, ix0-winX, iy0-winY)
				return true
			}
		}
	}
	return false
}

func (p *xPeepholeOverlay) loop() {
	defer close(p.done)
	const canvasPx = int(peepholeCanvasSizePt)
	const halfPx = canvasPx / 2

	normalArt := renderPointerImage(int(pointerSizePt))
	pressedArt := renderPointerImage(int(math.Round(pointerSizePt * pointerPressed)))
	dstBGRA := make([]byte, canvasPx*canvasPx*4)
	srcBGRA := make([]byte, canvasPx*canvasPx*4)

	var (
		curX, curY    int
		winX, winY    int
		curTarget     x.Window
		down          bool
		occluded      bool
		tx, ty        int
		tw, th        int
		tvis          x.Visualid
		hasCrop       bool
		dirtyHole     [4]int
		dirtyArrow    [4]int
		curRadiusPt   float64
		shownRadiusPt float64
		globalAlpha   = 1.0
		lastOccCheck  time.Time
		lastCapAt     time.Time
		downAt, last  time.Time
		prevTick      = time.Now()
	)

	paint := func() {
		clearBGRABox(dstBGRA, canvasPx, dirtyHole[0], dirtyHole[1], dirtyHole[2], dirtyHole[3])
		clearBGRABox(dstBGRA, canvasPx, dirtyArrow[0], dirtyArrow[1], dirtyArrow[2], dirtyArrow[3])
		dirtyHole = [4]int{}

		if curRadiusPt >= 1.0 && hasCrop {
			c := float64(halfPx)
			x0, y0, x1, y1 := compositePeepholeBGRA(dstBGRA, srcBGRA, canvasPx, c, c, curRadiusPt, 1.0, globalAlpha)
			dirtyHole = [4]int{x0, y0, x1, y1}
		}

		isDown := down || time.Since(downAt) < pointerPressMin
		art := normalArt
		k := 1.0
		if isDown {
			art = pressedArt
			k = pointerPressed
		}
		ox := halfPx - int(math.Round(pointerHotX*k))
		oy := halfPx - int(math.Round(pointerHotY*k))
		overlayRGBAOntoBGRA(dstBGRA, canvasPx, art, ox, oy, globalAlpha)
		ab := art.Bounds()
		dirtyArrow = [4]int{ox, oy, ox + ab.Dx(), oy + ab.Dy()}

		// Upload rows spanning the union of the hole and pointer boxes so we never send all 518 KB when dormant.
		uy0 := max(0, min(dirtyArrow[1], dirtyHole[1]))
		uy1 := min(canvasPx, max(dirtyArrow[3], dirtyHole[3]))
		if dirtyHole[2] <= dirtyHole[0] {
			uy0 = max(0, dirtyArrow[1])
			uy1 = min(canvasPx, dirtyArrow[3])
		}
		if uy1 > uy0 {
			slice := dstBGRA[uy0*canvasPx*4 : uy1*canvasPx*4]
			_ = x.PutImageChecked(p.c, x.ImageFormatZPixmap, x.Drawable(p.pix), p.gc, uint16(canvasPx), uint16(uy1-uy0), 0, int16(uy0), 0, 32, slice)
			x.ClearArea(p.c, false, p.win, 0, 0, uint16(canvasPx), uint16(canvasPx))
		}
		shownRadiusPt = curRadiusPt
	}

	tick := time.NewTicker(16 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-p.stop:
			return
		case m := <-p.moves:
			p.mu.Lock()
			nx, ny := int(m.rx), int(m.ry)
			if nx != curX || ny != curY || m.target != curTarget {
				hasCrop = false
				lastOccCheck = time.Time{}
				clear(dstBGRA)
				_ = x.PutImageChecked(p.c, x.ImageFormatZPixmap, x.Drawable(p.pix), p.gc, uint16(canvasPx), uint16(canvasPx), 0, 0, 0, 32, dstBGRA)
			}
			curX, curY = nx, ny
			winX, winY = nx-halfPx, ny-halfPx
			curTarget = m.target
			if m.pressed && !down {
				downAt = time.Now()
			}
			down, globalAlpha, last = m.pressed, 1.0, time.Now()
			values := []uint32{uint32(int32(winX)), uint32(int32(winY)), x.StackModeAbove}
			x.ConfigureWindow(p.c, p.win, x.ConfigWindowX|x.ConfigWindowY|x.ConfigWindowStackMode, values)
			if curRadiusPt >= 1.0 && tx+tw > 0 {
				hasCrop = p.captureTargetCrop(srcBGRA, canvasPx, winX, winY, curTarget, tx, ty, tw, th, tvis)
				lastCapAt = time.Now()
			}
			paint()
			if !p.mapped {
				p.mapped = true
				if !p.capHide {
					x.MapWindow(p.c, p.win)
				}
			}
			p.mu.Unlock()
		case now := <-tick.C:
			dt := now.Sub(prevTick).Seconds()
			prevTick = now
			p.mu.Lock()
			if !p.mapped {
				p.mu.Unlock()
				continue
			}

			needPaint := false
			prevHole := dirtyHole
			if curTarget != 0 {
				if qp, err := x.QueryPointer(p.c, p.root).Reply(); err == nil && qp != nil {
					distPt := math.Hypot(float64(int(qp.RootX)-curX), float64(int(qp.RootY)-curY))
					if distPt < peepholeOuterDistPt+24 || curRadiusPt > 0 {
						if now.Sub(lastOccCheck) >= 150*time.Millisecond {
							occluded, tx, ty, tw, th, tvis = p.isTargetOccludedAt(curTarget, curX, curY)
							lastOccCheck = now
						}
						targetR := peepholeTargetRadius(distPt, occluded)
						curRadiusPt = peepholeStepRadius(curRadiusPt, targetR, dt)
						if curRadiusPt >= 1.0 {
							if !hasCrop || now.Sub(lastCapAt) >= 40*time.Millisecond {
								if p.captureTargetCrop(srcBGRA, canvasPx, winX, winY, curTarget, tx, ty, tw, th, tvis) {
									hasCrop = true
									lastCapAt = now
									needPaint = true
								}
							}
							if math.Abs(curRadiusPt-shownRadiusPt) >= 0.25 {
								needPaint = true
							}
						} else if shownRadiusPt > 0 {
							hasCrop = false
							needPaint = true
						}
					}
				}
			}

			age := now.Sub(last)
			switch {
			case age >= pointerStay+pointerFade:
				curRadiusPt, shownRadiusPt, hasCrop = 0, 0, false
				x.UnmapWindow(p.c, p.win)
				p.mapped = false
				p.mu.Unlock()
				continue
			case age > pointerStay:
				globalAlpha = 1.0 - float64(age-pointerStay)/float64(pointerFade)
				needPaint = true
			case !down && now.Sub(downAt) < pointerPressMin+20*time.Millisecond:
				needPaint = true
			}
			if needPaint {
				// Ensure shrinking hole rows outside the new hole box are uploaded too.
				oldY0, oldY1 := prevHole[1], prevHole[3]
				paint()
				if oldY1 > oldY0 && (dirtyHole[2] <= dirtyHole[0] || oldY0 < dirtyHole[1] || oldY1 > dirtyHole[3]) {
					ry0 := max(0, oldY0)
					ry1 := min(canvasPx, oldY1)
					if ry1 > ry0 {
						_ = x.PutImageChecked(p.c, x.ImageFormatZPixmap, x.Drawable(p.pix), p.gc, uint16(canvasPx), uint16(ry1-ry0), 0, int16(ry0), 0, 32, dstBGRA[ry0*canvasPx*4:ry1*canvasPx*4])
						x.ClearArea(p.c, false, p.win, 0, 0, uint16(canvasPx), uint16(canvasPx))
					}
				}
			}
			p.mu.Unlock()
		}
	}
}

// Use an empty input shape so the marker cannot receive mouse events or
// change the target of a click. Leave other pixel formats unmodified.
func (b *xDesktop) createMarker() x.Window {
	if !b.shape || b.screen.RootDepth != 24 || b.setup.ImageByteOrder != x.ImageOrderLSBFirst {
		return 0
	}
	ok := false
	for _, f := range b.setup.PixmapFormats {
		if f.Depth == 24 && f.BitsPerPixel == 32 {
			ok = true
		}
	}
	if !ok {
		return 0
	}
	const n = 32
	img := renderPointerImage(n)
	pixels := make([]byte, n*n*4)
	var spans []x.Rectangle
	for row := 0; row < n; row++ {
		start := -1
		for col := 0; col <= n; col++ {
			c := img.RGBAAt(col, row)
			if c.A >= 128 {
				i := (row*n + col) * 4
				pixels[i], pixels[i+1], pixels[i+2] = c.B, c.G, c.R
				if start < 0 {
					start = col
				}
			} else if start >= 0 {
				spans = append(spans, x.Rectangle{X: int16(start), Y: int16(row), Width: uint16(col - start), Height: 1})
				start = -1
			}
		}
	}
	pic, err := x.NewPixmapId(b.c)
	if err != nil || x.CreatePixmapChecked(b.c, 24, pic, x.Drawable(b.root), n, n).Check() != nil {
		return 0
	}
	defer x.FreePixmap(b.c, pic)
	gc, err := x.NewGcontextId(b.c)
	if err != nil || x.CreateGCChecked(b.c, gc, x.Drawable(pic), 0, nil).Check() != nil {
		return 0
	}
	defer x.FreeGC(b.c, gc)
	if x.PutImageChecked(b.c, x.ImageFormatZPixmap, x.Drawable(pic), gc, n, n, 0, 0, 0, 24, pixels).Check() != nil {
		return 0
	}
	id, err := x.NewWindowId(b.c)
	if err != nil {
		return 0
	}
	if err = x.CreateWindowChecked(b.c, 24, id, b.root, 0, 0, n, n, 0, x.WindowClassInputOutput, b.screen.RootVisual, x.CwBackPixmap|x.CwOverrideRedirect, []uint32{uint32(pic), 1}).Check(); err != nil {
		return 0
	}
	if shape.RectanglesChecked(b.c, shape.SoSet, shape.SkInput, x.ClipOrderingUnsorted, id, 0, 0, nil).Check() != nil ||
		shape.RectanglesChecked(b.c, shape.SoSet, shape.SkBounding, x.ClipOrderingUnsorted, id, 0, 0, spans).Check() != nil {
		x.DestroyWindow(b.c, id)
		return 0
	}
	return id
}
