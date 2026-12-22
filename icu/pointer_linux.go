//go:build linux

package icu

import (
	"fmt"
	"image"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/composite"
	"github.com/jezek/xgb/render"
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

// ownWindow reports whether id is one of the pointer's own windows.
func (b *xDesktop) ownWindow(id x.Window) bool {
	return id == b.marker || b.overlay != nil && (id == b.overlay.win || id == b.overlay.peek)
}

// act keeps the pointer's window out of the mouse's way until the returned
// func is called: MPX input goes to whatever is on screen at the point.
func (b *xDesktop) act() (done func()) {
	b.acting.Add(1)
	if b.overlay != nil {
		b.overlay.letThrough()
	}
	return sync.OnceFunc(func() { b.acting.Add(-1) })
}

func (b *xDesktop) showPointer(rx, ry int16, pressed bool, target x.Window) {
	if !b.overlayTried {
		b.overlayTried = true
		if b.composite && b.shape && b.setup.ImageByteOrder == x.ImageOrderLSBFirst {
			if vis, ok := findARGB32Visual(b.screen, b.setup.PixmapFormats); ok && hasX11Compositor(b.c, b.screenIndex()) {
				var screens []image.Rectangle
				ds, _ := b.Displays()
				for _, d := range ds {
					at := image.Pt(int(d.OriginX), int(d.OriginY))
					screens = append(screens, image.Rectangle{Min: at, Max: at.Add(image.Pt(d.PixelW, d.PixelH))})
				}
				b.overlay = openXPointer(b.env, vis, screens, &b.acting)
			}
		}
	}
	if b.overlay != nil {
		b.overlay.send(rx, ry, pressed, target)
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

type xPointerMove struct {
	rx, ry  int16
	pressed bool
	target  x.Window
}

// xPointer is the pointer on a composited screen: an ARGB window of its own
// connection, and the picture shown while the person holds it down
// (pointer_peek.go).
type xPointer struct {
	mu      sync.Mutex
	c       *xgb.Conn
	root    x.Window
	screen  *x.ScreenInfo
	win     x.Window
	pix     x.Pixmap
	gc      x.Gcontext
	cmap    x.Colormap
	mapped  bool
	capHide bool
	takes   bool // win takes the mouse
	acting  *atomic.Int32
	moves   chan xPointerMove
	stop    chan struct{}
	done    chan struct{}

	peek     x.Window // 0: no way to draw it
	peekPix  x.Pixmap
	peekPic  render.Picture
	peekAt   image.Rectangle
	peekOn   bool
	screens  []image.Rectangle
	formats  map[x.Visualid]render.Pictformat
	rootPmap x.Atom
	winType  x.Atom
	typeDock x.Atom
}

const xPointerPx = int(pointerSizePt)

func openXPointer(env map[string]string, vis x.VisualInfo, screens []image.Rectangle, acting *atomic.Int32) *xPointer {
	c, err := dialX(env)
	if err != nil {
		return nil
	}
	p := &xPointer{
		c:       c,
		screen:  x.Setup(c).DefaultScreen(c),
		acting:  acting,
		screens: screens,
		moves:   make(chan xPointerMove, 64),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	p.root = p.screen.Root
	if composite.Init(c) != nil || shape.Init(c) != nil || !p.open(vis) {
		c.Close() // and with it all it made
		return nil
	}
	p.openPeek()
	go p.loop()
	return p
}

// open makes the pointer's window, which starts out letting the mouse through.
func (p *xPointer) open(vis x.VisualInfo) bool {
	const n = uint16(xPointerPx)
	var err error
	if p.cmap, err = x.NewColormapId(p.c); err != nil || x.CreateColormapChecked(p.c, x.ColormapAllocNone, p.cmap, p.root, vis.VisualId).Check() != nil {
		return false
	}
	if p.win, err = x.NewWindowId(p.c); err != nil {
		return false
	}
	// Depth-32 child of a depth-24 root requires BackPixel, BorderPixel, OverrideRedirect, and Colormap in ascending bit order.
	mask := uint32(x.CwBackPixel | x.CwBorderPixel | x.CwOverrideRedirect | x.CwEventMask | x.CwColormap)
	vals := []uint32{0, 0, 1, x.EventMaskButtonPress | x.EventMaskButtonRelease, uint32(p.cmap)}
	if x.CreateWindowChecked(p.c, 32, p.win, p.root, 0, 0, n, n, 0, x.WindowClassInputOutput, vis.VisualId, mask, vals).Check() != nil {
		return false
	}
	if shape.RectanglesChecked(p.c, shape.SoSet, shape.SkInput, x.ClipOrderingUnsorted, p.win, 0, 0, nil).Check() != nil {
		return false
	}
	if p.pix, err = x.NewPixmapId(p.c); err != nil || x.CreatePixmapChecked(p.c, 32, p.pix, x.Drawable(p.win), n, n).Check() != nil {
		return false
	}
	if p.gc, err = x.NewGcontextId(p.c); err != nil || x.CreateGCChecked(p.c, p.gc, x.Drawable(p.pix), 0, nil).Check() != nil {
		return false
	}
	return x.ChangeWindowAttributesChecked(p.c, p.win, x.CwBackPixmap, []uint32{uint32(p.pix)}).Check() == nil
}

// openPeek makes the window for the held pointer's picture. It never takes the mouse.
func (p *xPointer) openPeek() {
	if render.Init(p.c) != nil {
		return
	}
	if _, err := render.QueryVersion(p.c, 0, 11).Reply(); err != nil {
		return
	}
	pf, err := render.QueryPictFormats(p.c).Reply()
	if err != nil {
		return
	}
	p.formats = map[x.Visualid]render.Pictformat{}
	for _, s := range pf.Screens {
		for _, d := range s.Depths {
			for _, v := range d.Visuals {
				p.formats[v.Visual] = v.Format
			}
		}
	}
	if p.formats[p.screen.RootVisual] == 0 {
		return
	}
	for name, a := range map[string]*x.Atom{"_XROOTPMAP_ID": &p.rootPmap, "_NET_WM_WINDOW_TYPE": &p.winType, "_NET_WM_WINDOW_TYPE_DOCK": &p.typeDock} {
		r, err := x.InternAtom(p.c, false, uint16(len(name)), name).Reply()
		if err != nil {
			return
		}
		*a = r.Atom
	}
	win, err := x.NewWindowId(p.c)
	if err != nil || x.CreateWindowChecked(p.c, p.screen.RootDepth, win, p.root, 0, 0, 1, 1, 0, x.WindowClassInputOutput, p.screen.RootVisual, x.CwBackPixel|x.CwOverrideRedirect, []uint32{0, 1}).Check() != nil {
		return
	}
	if shape.RectanglesChecked(p.c, shape.SoSet, shape.SkInput, x.ClipOrderingUnsorted, win, 0, 0, nil).Check() != nil {
		x.DestroyWindow(p.c, win)
		return
	}
	p.peek = win
}

func (p *xPointer) send(rx, ry int16, pressed bool, target x.Window) {
	select {
	case p.moves <- xPointerMove{rx: rx, ry: ry, pressed: pressed, target: target}:
	default:
	}
}

func (p *xPointer) sync() { _, _ = x.GetInputFocus(p.c).Reply() }

func (p *xPointer) letThrough() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.takeMouse(false)
}

// takeMouse is called with mu held.
func (p *xPointer) takeMouse(take bool) {
	take = take && p.acting.Load() == 0
	if take == p.takes {
		return
	}
	p.takes = take
	var at []x.Rectangle
	if take {
		at = []x.Rectangle{{Width: uint16(xPointerPx), Height: uint16(xPointerPx)}}
	}
	shape.Rectangles(p.c, shape.SoSet, shape.SkInput, x.ClipOrderingUnsorted, p.win, 0, 0, at)
	p.sync()
}

func (p *xPointer) hideForCapture() (restore func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.capHide = true
	if p.mapped {
		x.UnmapWindow(p.c, p.win)
		if p.peekOn {
			x.UnmapWindow(p.c, p.peek)
		}
		p.sync()
	}
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.capHide = false
		if p.mapped {
			if p.peekOn {
				x.MapWindow(p.c, p.peek)
			}
			x.MapWindow(p.c, p.win)
			p.sync()
		}
	}
}

func (p *xPointer) Close() {
	close(p.stop)
	<-p.done
	p.c.Close()
}

type xLayer struct {
	win  x.Window
	area image.Rectangle // on the root, borders included
	vis  x.Visualid
	dock bool
}

// layers lists the viewable top-level windows, the lowest first, and where the
// one holding target is among them (-1 when it is not on screen).
func (p *xPointer) layers(target x.Window) (out []xLayer, at int) {
	at = -1
	tree, err := x.QueryTree(p.c, p.root).Reply()
	if err != nil {
		return nil, at
	}
	top := target
	for range 8 {
		t, err := x.QueryTree(p.c, top).Reply()
		if err != nil || t.Parent == 0 {
			return nil, at
		}
		if t.Parent == p.root {
			break
		}
		top = t.Parent
	}
	for _, w := range tree.Children {
		if w == p.win || w == p.peek {
			continue
		}
		a, ae := x.GetWindowAttributes(p.c, w).Reply()
		g, ge := x.GetGeometry(p.c, x.Drawable(w)).Reply()
		if ae != nil || ge != nil || a.MapState != x.MapStateViewable || a.Class != x.WindowClassInputOutput {
			continue
		}
		if w == top {
			at = len(out)
		}
		l := xLayer{win: w, vis: a.Visual, area: image.Rect(0, 0, int(g.Width)+2*int(g.BorderWidth), int(g.Height)+2*int(g.BorderWidth)).Add(image.Pt(int(g.X), int(g.Y)))}
		if r, err := x.GetProperty(p.c, false, w, p.winType, x.AtomAtom, 0, 8).Reply(); err == nil {
			for v := r.Value; len(v) >= 4; v = v[4:] {
				l.dock = l.dock || x.Atom(xgb.Get32(v)) == p.typeDock
			}
		}
		out = append(out, l)
	}
	return out, at
}

// covered reports whether an app's window lies over part of target's.
func (p *xPointer) covered(target x.Window) bool {
	all, at := p.layers(target)
	if at < 0 {
		return false
	}
	for _, l := range all[at+1:] {
		if !l.dock && l.area.Dx() >= 24 && l.area.Dy() >= 24 && l.area.Overlaps(all[at].area) {
			return true
		}
	}
	return false
}

// show draws the screen at pt as it would look with nothing above target but
// the panels, and brings it up the first time.
func (p *xPointer) show(target x.Window, pt image.Point) bool {
	all, at := p.layers(target)
	if p.peek == 0 || at < 0 {
		return p.peekOn
	}
	area := image.Rect(0, 0, int(p.screen.WidthInPixels), int(p.screen.HeightInPixels))
	for _, s := range p.screens {
		if pt.In(s) {
			area = s
		}
	}
	fresh := area != p.peekAt
	if fresh && !p.sizePeek(area) {
		return p.peekOn
	}
	full := x.Rectangle{Width: uint16(area.Dx()), Height: uint16(area.Dy())}
	render.FillRectangles(p.c, render.PictOpSrc, p.peekPic, render.Color{Alpha: 0xffff}, []x.Rectangle{full})
	if r, err := x.GetProperty(p.c, false, p.root, p.rootPmap, x.AtomPixmap, 0, 1).Reply(); err == nil && len(r.Value) == 4 {
		p.paste(x.Pixmap(xgb.Get32(r.Value)), p.screen.RootVisual, image.Rect(0, 0, int(p.screen.WidthInPixels), int(p.screen.HeightInPixels)))
	}
	drawn := false
	for i, l := range all {
		if i > at && !l.dock || !l.area.Overlaps(area) {
			continue
		}
		pix, err := x.NewPixmapId(p.c)
		if err != nil || composite.NameWindowPixmapChecked(p.c, l.win, pix).Check() != nil {
			continue
		}
		ok := p.paste(pix, l.vis, l.area)
		drawn = drawn || ok && i == at
		x.FreePixmap(p.c, pix)
	}
	if !drawn {
		return p.peekOn
	}
	x.ClearArea(p.c, false, p.peek, 0, 0, 0, 0)
	if !p.peekOn {
		p.peekOn = true
		for _, w := range []x.Window{p.peek, p.win} {
			x.ConfigureWindow(p.c, w, x.ConfigWindowStackMode, []uint32{x.StackModeAbove})
		}
		if !p.capHide {
			x.MapWindow(p.c, p.peek)
		}
	}
	p.sync()
	return true
}

// sizePeek gives the picture its place and the pixmap it is drawn in.
func (p *xPointer) sizePeek(area image.Rectangle) bool {
	p.freePeek()
	pix, err := x.NewPixmapId(p.c)
	if err != nil || x.CreatePixmapChecked(p.c, p.screen.RootDepth, pix, x.Drawable(p.root), uint16(area.Dx()), uint16(area.Dy())).Check() != nil {
		return false
	}
	pic, err := render.NewPictureId(p.c)
	if err != nil || render.CreatePictureChecked(p.c, pic, x.Drawable(pix), p.formats[p.screen.RootVisual], 0, nil).Check() != nil {
		x.FreePixmap(p.c, pix)
		return false
	}
	p.peekPix, p.peekPic, p.peekAt = pix, pic, area
	x.ConfigureWindow(p.c, p.peek, x.ConfigWindowX|x.ConfigWindowY|x.ConfigWindowWidth|x.ConfigWindowHeight,
		[]uint32{uint32(int32(area.Min.X)), uint32(int32(area.Min.Y)), uint32(area.Dx()), uint32(area.Dy())})
	x.ChangeWindowAttributes(p.c, p.peek, x.CwBackPixmap, []uint32{uint32(pix)})
	return true
}

func (p *xPointer) freePeek() {
	if p.peekPix != 0 {
		render.FreePicture(p.c, p.peekPic)
		x.FreePixmap(p.c, p.peekPix)
		p.peekPix, p.peekPic, p.peekAt = 0, 0, image.Rectangle{}
	}
}

// paste draws a pixmap of the given visual, which lies at area on the root, into the picture.
func (p *xPointer) paste(pix x.Pixmap, vis x.Visualid, area image.Rectangle) bool {
	pic, err := render.NewPictureId(p.c)
	if err != nil || p.formats[vis] == 0 || render.CreatePictureChecked(p.c, pic, x.Drawable(pix), p.formats[vis], 0, nil).Check() != nil {
		return false
	}
	at := area.Min.Sub(p.peekAt.Min)
	err = render.CompositeChecked(p.c, render.PictOpOver, pic, 0, p.peekPic, 0, 0, 0, 0, int16(at.X), int16(at.Y), uint16(area.Dx()), uint16(area.Dy())).Check()
	render.FreePicture(p.c, pic)
	return err == nil
}

func (p *xPointer) hidePeek() {
	if p.peekOn {
		x.UnmapWindow(p.c, p.peek)
		p.peekOn = false
	}
	p.freePeek()
}

func (p *xPointer) loop() {
	defer close(p.done)
	normal := renderPointerImage(xPointerPx)
	pressed := renderPointerImage(int(math.Round(pointerSizePt * pointerPressed)))
	var (
		at           image.Point
		target       x.Window
		down         bool
		downAt, last time.Time
		drawnAt      time.Time // the held picture
		covered      bool      // the pointed-at pointer's window is, as of checked
		checked      time.Time
		held         bool
	)
	paint := func(alpha float64) {
		art, k := normal, 1.0
		if down || time.Since(downAt) < pointerPressMin {
			art, k = pressed, pointerPressed
		}
		px := pointerBGRA(xPointerPx, art, int(math.Round(pointerHotX*(1-k))), int(math.Round(pointerHotY*(1-k))), alpha)
		x.PutImage(p.c, x.ImageFormatZPixmap, x.Drawable(p.pix), p.gc, uint16(xPointerPx), uint16(xPointerPx), 0, 0, 0, 32, px)
		x.ClearArea(p.c, false, p.win, 0, 0, 0, 0)
	}
	step := func(now time.Time) {
		for {
			ev, err := p.c.PollForEvent()
			if ev == nil && err == nil {
				break
			}
			if e, ok := ev.(x.ButtonPressEvent); ok && e.Event == p.win && e.Detail == 1 && !held {
				if held = p.show(target, at); held {
					drawnAt = now
				}
			}
		}
		if !p.mapped {
			return
		}
		m, err := x.QueryPointer(p.c, p.root).Reply()
		if err != nil {
			return
		}
		if held {
			last = now
			if m.Mask&x.ButtonMask1 == 0 {
				held = false
				p.hidePeek()
			} else if now.Sub(drawnAt) >= peekRefresh {
				p.show(target, at)
				drawnAt = now
			}
		}
		if !held {
			over := target != 0 && onPointer(float64(int(m.RootX)-at.X), float64(int(m.RootY)-at.Y))
			if !over {
				covered, checked = false, time.Time{}
			} else if now.Sub(checked) >= peekRecheck {
				covered, checked = p.peek != 0 && p.covered(target), now
			}
			p.takeMouse(over && covered)
		}
		age := now.Sub(last)
		switch {
		case age >= pointerStay+pointerFade:
			p.takeMouse(false)
			x.UnmapWindow(p.c, p.win)
			p.mapped = false
		case age > pointerStay:
			paint(1 - float64(age-pointerStay)/float64(pointerFade))
		case !down && now.Sub(downAt) < pointerPressMin+20*time.Millisecond:
			paint(1)
		}
	}
	tick := time.NewTicker(16 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-p.stop:
			return
		case m := <-p.moves:
			p.mu.Lock()
			if m.target != target {
				covered, checked = false, time.Time{}
			}
			at, target = image.Pt(int(m.rx), int(m.ry)), m.target
			if m.pressed && !down {
				downAt = time.Now()
			}
			down, last = m.pressed, time.Now()
			x.ConfigureWindow(p.c, p.win, x.ConfigWindowX|x.ConfigWindowY|x.ConfigWindowStackMode,
				[]uint32{uint32(int32(at.X) - int32(pointerHotX)), uint32(int32(at.Y) - int32(math.Round(pointerHotY))), x.StackModeAbove})
			paint(1)
			if !p.mapped {
				p.mapped = true
				if !p.capHide {
					x.MapWindow(p.c, p.win)
				}
			}
			p.mu.Unlock()
		case now := <-tick.C:
			p.mu.Lock()
			step(now)
			p.mu.Unlock()
		}
	}
}

// pointerBGRA is the pointer's art, which keeps straight color, at (ox, oy) of
// an n x n premultiplied BGRA picture.
func pointerBGRA(n int, art *image.RGBA, ox, oy int, alpha float64) []byte {
	out := make([]byte, n*n*4)
	b := art.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			dx, dy := px+ox, y+oy
			if dx < 0 || dy < 0 || dx >= n || dy >= n {
				continue
			}
			c := art.RGBAAt(px, y)
			a := float64(c.A) * artClamp(alpha, 0, 1)
			i := (dy*n + dx) * 4
			out[i], out[i+1], out[i+2], out[i+3] = byte(float64(c.B)*a/255), byte(float64(c.G)*a/255), byte(float64(c.R)*a/255), byte(a)
		}
	}
	return out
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
