package cuhost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
)

type mockBackend struct {
	mu      sync.Mutex
	events  []string
	lastPt  cu.FloatPoint
	lastKey string
}

func (m *mockBackend) Permissions() cu.Permissions {
	return cu.Permissions{ScreenRecording: true, Accessibility: true}
}

func (m *mockBackend) Displays() ([]cu.Display, error) {
	return []cu.Display{{
		Index: 0, ID: 1, Main: true,
		LogicalW: 1000, LogicalH: 600, PixelW: 1000, PixelH: 600, Scale: 1,
	}}, nil
}

func (m *mockBackend) Capture(context.Context, cu.Display) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 120))
	img.SetRGBA(10, 10, color.RGBA{255, 120, 40, 255})
	return img, nil
}

func (m *mockBackend) Input(_ cu.Window, _ *cu.Cursor) (cu.Input, error) {
	return &mockInput{b: m}, nil
}

type mockInput struct {
	b *mockBackend
}

func (i *mockInput) record(ev string, pt cu.FloatPoint) {
	i.b.mu.Lock()
	i.b.events = append(i.b.events, ev)
	i.b.lastPt = pt
	i.b.mu.Unlock()
}

func (i *mockInput) Point(cu.FloatPoint, bool)   {}
func (i *mockInput) Hold([]cu.Modifier)          {}
func (i *mockInput) Done()                       {}
func (i *mockInput) Move(pt cu.FloatPoint) error { i.record("move", pt); return nil }
func (i *mockInput) DragMove(pt cu.FloatPoint, _ cu.Button) error {
	i.record("drag", pt)
	return nil
}
func (i *mockInput) MouseButton(pt cu.FloatPoint, btn cu.Button, down bool, _ int) error {
	dir := "up"
	if down {
		dir = "down"
	}
	i.record(string(btn)+"_"+dir, pt)
	return nil
}
func (i *mockInput) Scroll(pt cu.FloatPoint, _, _ int) error { i.record("scroll", pt); return nil }
func (i *mockInput) TypeText(text string, _ bool) error {
	i.b.mu.Lock()
	i.b.events = append(i.b.events, "type:"+text)
	i.b.mu.Unlock()
	return nil
}
func (i *mockInput) PressKey(_ []cu.Modifier, key cu.KeyCode) error {
	i.b.mu.Lock()
	i.b.events = append(i.b.events, "key:"+string(key))
	i.b.lastKey = string(key)
	i.b.mu.Unlock()
	return nil
}
func (i *mockInput) PinchZoom(cu.FloatPoint, int) error { return nil }

// heldBackend's pictures are being taken until let go of.
type heldBackend struct {
	mockBackend
	taking, letGo chan struct{}
}

func newHeldBackend(t *testing.T) *heldBackend {
	b := &heldBackend{taking: make(chan struct{}, 1), letGo: make(chan struct{})}
	t.Cleanup(b.release)
	return b
}

func (b *heldBackend) release() {
	select {
	case <-b.letGo:
	default:
		close(b.letGo)
	}
}

func (b *heldBackend) Capture(ctx context.Context, d cu.Display) (image.Image, error) {
	select {
	case b.taking <- struct{}{}:
	default:
	}
	<-b.letGo
	return b.mockBackend.Capture(ctx, d)
}

func within[T any](t *testing.T, what string, from <-chan T) (v T) {
	t.Helper()
	select {
	case v = <-from:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: nothing came", what)
	}
	return v
}

type ran struct {
	res api.CUResult
	err error
}

func runScript(t *testing.T, h *Host, as, script string) <-chan ran {
	done := make(chan ran, 1)
	dir := t.TempDir()
	go func() {
		res, err := h.Run(context.Background(), sha256.Sum256([]byte(as)), dir, api.CURun{Script: script})
		done <- ran{res, err}
	}()
	return done
}

// A live view taking its picture keeps no script waiting.
func TestScriptRunsWhileStreamCaptures(t *testing.T) {
	b := newHeldBackend(t)
	h := NewWith(func() (cu.Backend, error) { return b, nil }, func() bool { return true })
	_, unsub := h.Subscribe("host@test", 0, 0, Tier("high"), nil)
	defer unsub()
	within(t, "the view's picture", b.taking)
	if got := within(t, "the script", runScript(t, h, "a", "status")); got.err != nil || !got.res.OK {
		t.Fatalf("script beside a live view: %+v %v", got.res, got.err)
	}
}

// A session has one script at a time, another session's runs beside it.
func TestOneScriptPerSession(t *testing.T) {
	b := newHeldBackend(t)
	h := NewWith(func() (cu.Backend, error) { return b, nil }, func() bool { return true })
	first := runScript(t, h, "a", "shot")
	within(t, "the first script's picture", b.taking)
	if got := within(t, "its second script", runScript(t, h, "a", "status")); !errors.Is(got.err, ErrBusy) {
		t.Fatalf("expected ErrBusy for the same session, got %v", got.err)
	}
	if got := within(t, "another's script", runScript(t, h, "b", "status")); got.err != nil || !got.res.OK {
		t.Fatalf("another session's script: %+v %v", got.res, got.err)
	}
	b.release()
	if got := within(t, "the first script", first); got.err != nil || !got.res.OK {
		t.Fatalf("first script failed: %+v %v", got.res, got.err)
	}
	if state, _ := h.State(); state != "sleeping" {
		t.Errorf("after the scripts: %s", state)
	}
}

// appsBackend has an app of two windows (1, 2) and one of a window (3). Presses in window 1 last
// until let go of.
type appsBackend struct {
	mockBackend
	pressing, letGo chan struct{}
	cursors         []cu.Cursor
}

func (b *appsBackend) Windows() ([]cu.Window, error) {
	win := func(id uint32, pid int32, app string, x float64) cu.Window {
		return cu.Window{ID: id, PID: pid, App: app, OriginX: x, LogicalW: 200, LogicalH: 120, Scale: 1}
	}
	return []cu.Window{win(1, 10, "Notes", 0), win(2, 10, "Notes", 300), win(3, 20, "Maps", 600)}, nil
}

func (b *appsBackend) CaptureWindow(ctx context.Context, _ cu.Window) (image.Image, error) {
	return b.Capture(ctx, cu.Display{})
}

func (b *appsBackend) Input(w cu.Window, c *cu.Cursor) (cu.Input, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c != nil {
		b.cursors = append(b.cursors, *c)
	}
	return &appInput{mockInput{&b.mockBackend}, b, w.ID}, nil
}

type appInput struct {
	mockInput
	apps *appsBackend
	win  uint32
}

func (i *appInput) MouseButton(pt cu.FloatPoint, btn cu.Button, down bool, n int) error {
	if i.win == 1 && down {
		i.apps.pressing <- struct{}{}
		<-i.apps.letGo
	}
	return i.mockInput.MouseButton(pt, btn, down, n)
}

// Scripts act in different apps at once; in one app they, and people, take turns.
func TestAppsTakeTurns(t *testing.T) {
	b := &appsBackend{pressing: make(chan struct{}, 9), letGo: make(chan struct{})}
	release := sync.OnceFunc(func() { close(b.letGo) })
	defer release()
	h := NewWith(func() (cu.Backend, error) { return b, nil }, func() bool { return true })
	run := func(as string, color api.Color, script string) <-chan ran {
		done := make(chan ran, 1)
		dir := t.TempDir()
		go func() {
			res, err := h.Run(t.Context(), sha256.Sum256([]byte(as)), dir, api.CURun{Script: script, By: &api.CUBy{Name: as, Color: color}})
			done <- ran{res, err}
		}()
		return done
	}
	notes := run("Hideki", api.ColorOrange, "shot --window 1\nclick @50,50")
	within(t, "a press in Notes", b.pressing)

	if got := within(t, "a script in Maps", run("Eito", "#102030", "shot --window 3\nclick @50,50")); got.err != nil || !got.res.OK {
		t.Fatalf("beside one in another app: %+v %v", got.res, got.err)
	}
	if r, err := h.Input(t.Context(), api.CUInput{Kind: "click", WindowID: 3, X: 0.5, Y: 0.5}); err != nil || !r.OK {
		t.Errorf("a person's click in Maps: %+v %v", r, err)
	}
	if _, err := h.Input(t.Context(), api.CUInput{Kind: "click", WindowID: 2, X: 0.5, Y: 0.5}); !errors.Is(err, ErrBusy) {
		t.Errorf("a person's click in Notes: %v, want ErrBusy", err)
	}
	other := run("Keiji", "", "shot --window 2\nclick @50,50")
	select {
	case got := <-other:
		t.Fatalf("acted in Notes while another did: %+v %v", got.res, got.err)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	for what, c := range map[string]<-chan ran{"the first in Notes": notes, "the next in Notes": other} {
		if got := within(t, what, c); got.err != nil || !got.res.OK {
			t.Errorf("%s: %+v %v", what, got.res, got.err)
		}
	}
	ids := map[string]bool{}
	names := map[string]uint32{}
	for _, c := range b.cursors {
		ids[c.ID], names[c.Name] = true, c.Color
	}
	if len(ids) != 3 || names["Hideki"] != 0xEC7C0E || names["Eito"] != 0x102030 || names["Keiji"] != 0 {
		t.Errorf("cursors %v", b.cursors)
	}

	// A person's press held down keeps the app till it is let go of.
	if r, err := h.Input(t.Context(), api.CUInput{Kind: "down", WindowID: 3, X: 0.5, Y: 0.5}); err != nil || !r.OK {
		t.Fatalf("down: %+v %v", r, err)
	}
	dragged := run("Eito", "", "shot --window 3\nclick @50,50")
	select {
	case got := <-dragged:
		t.Fatalf("acted in Maps while a person dragged there: %+v %v", got.res, got.err)
	case <-time.After(300 * time.Millisecond):
	}
	if r, err := h.Input(t.Context(), api.CUInput{Kind: "up", WindowID: 3, X: 0.6, Y: 0.5}); err != nil || !r.OK {
		t.Fatalf("up: %+v %v", r, err)
	}
	if got := within(t, "the script in Maps", dragged); got.err != nil || !got.res.OK {
		t.Errorf("after the drag: %+v %v", got.res, got.err)
	}
}

func TestDirectInput(t *testing.T) {
	mb := &mockBackend{}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })
	ctx := context.Background()

	res, err := h.Input(ctx, api.CUInput{Kind: "click", X: 0.25, Y: 0.5, Button: "right", Count: 1})
	if err != nil || !res.OK {
		t.Fatalf("direct click: res=%+v err=%v", res, err)
	}
	mb.mu.Lock()
	pt := mb.lastPt
	mb.mu.Unlock()
	if pt.X != 250 || pt.Y != 300 {
		t.Fatalf("unexpected click coords: got %v, want (250,300)", pt)
	}

	// Stateful drag: down -> move -> up
	for _, step := range []api.CUInput{
		{Kind: "down", X: 0.1, Y: 0.1},
		{Kind: "move", X: 0.4, Y: 0.6},
		{Kind: "up", X: 0.4, Y: 0.6},
	} {
		if r, err := h.Input(ctx, step); err != nil || !r.OK {
			t.Fatalf("drag step %s failed: %+v %v", step.Kind, r, err)
		}
	}

	if r, err := h.Input(ctx, api.CUInput{Kind: "key", Key: "enter"}); err != nil || !r.OK {
		t.Fatalf("direct key failed: %+v %v", r, err)
	}
	mb.mu.Lock()
	lastKey := mb.lastKey
	mb.mu.Unlock()
	if lastKey != "enter" {
		t.Fatalf("expected enter key, got %q", lastKey)
	}
}

// A person's actions sent together are all done; the second press of a double click is one press,
// its first sent before it.
func TestLiveInputsWaitForEachOther(t *testing.T) {
	mb := &mockBackend{}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if r, err := h.Input(t.Context(), api.CUInput{Kind: "click", X: 0.5, Y: 0.5}); err != nil || !r.OK {
				t.Errorf("click: %+v %v", r, err)
			}
		})
	}
	wg.Wait()
	if r, err := h.Input(t.Context(), api.CUInput{Kind: "click", X: 0.5, Y: 0.5, Count: 2}); err != nil || !r.OK {
		t.Fatalf("second press: %+v %v", r, err)
	}
	downs := 0
	for _, e := range mb.events {
		if e == "left_down" {
			downs++
		}
	}
	if downs != 6 {
		t.Fatalf("%d presses, want 6: %v", downs, mb.events)
	}
}

type mutableMockBackend struct {
	mockBackend
	img *image.RGBA
}

func (m *mutableMockBackend) Capture(_ context.Context, _ cu.Display) (image.Image, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := image.NewRGBA(m.img.Bounds())
	copy(cp.Pix, m.img.Pix)
	return cp, nil
}

func decodeWirePacket(t *testing.T, wire []byte) (api.CUStreamHeader, [][]byte) {
	t.Helper()
	if len(wire) < 4 {
		t.Fatalf("wire too short: %d", len(wire))
	}
	hdrLen := int(binary.BigEndian.Uint32(wire[:4]))
	var hdr api.CUStreamHeader
	if err := json.Unmarshal(wire[4:4+hdrLen], &hdr); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	off := 4 + hdrLen
	patches := make([][]byte, 0, len(hdr.Patches))
	for _, p := range hdr.Patches {
		patches = append(patches, wire[off:off+p.Len])
		off += p.Len
	}
	return hdr, patches
}

func TestStreamLateSubscriberGetsCurrentFrameAfterPatches(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 480, 300))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{20, 100, 230, 255}}, image.Point{}, draw.Src)
	mb := &mutableMockBackend{img: img}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })

	spec := Tier("high")
	sub1, unsub1 := h.Subscribe("host@test", 0, 0, spec, nil)
	defer unsub1()

	// Sub 1 gets initial full blue frame.
	select {
	case <-sub1.Notify():
		pkt := sub1.Take()
		if pkt == nil || !pkt.Full {
			t.Fatalf("sub1 initial packet: %+v", pkt)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for sub1 initial frame")
	}

	// Mutate a small rectangle to green so the producer emits a delta patch (not a full keyframe).
	mb.mu.Lock()
	draw.Draw(mb.img, image.Rect(64, 64, 160, 128), &image.Uniform{C: color.RGBA{20, 220, 80, 255}}, image.Point{}, draw.Src)
	mb.mu.Unlock()
	h.NotifyProducers()

	select {
	case <-sub1.Notify():
		pkt := sub1.Take()
		if pkt == nil || pkt.Full {
			t.Fatalf("expected delta patch for sub1, got %+v", pkt)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for sub1 delta patch")
	}

	// Sub 2 joins after the patch; it must receive an up-to-date full frame
	// containing the green patch, never the stale pre-patch blue frame.
	sub2, unsub2 := h.Subscribe("host@test", 0, 0, spec, nil)
	defer unsub2()

	select {
	case <-sub2.Notify():
		pkt := sub2.Take()
		if pkt == nil || !pkt.Full {
			t.Fatalf("expected full frame for late-joining sub2, got %+v", pkt)
		}
		hdr, patches := decodeWirePacket(t, pkt.Wire)
		if hdr.Kind != "full" || len(patches) != 1 {
			t.Fatalf("unexpected sub2 packet header: %+v", hdr)
		}
		decoded, err := jpeg.Decode(bytes.NewReader(patches[0]))
		if err != nil {
			t.Fatalf("decode sub2 jpeg: %v", err)
		}
		r, g, b, _ := decoded.At(96, 96).RGBA()
		if uint8(g>>8) < 160 || uint8(b>>8) > 130 || uint8(r>>8) > 100 {
			t.Fatalf("late subscriber got stale frame at patched pixel: r=%d g=%d b=%d", r>>8, g>>8, b>>8)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for sub2 full frame")
	}
}

type targetTestBackend struct {
	mockBackend
	displays   []cu.Display
	onscreen   []cu.Window
	allWindows []cu.Window
	dispImgs   map[uint32]color.RGBA
	winImgs    map[uint32]color.RGBA
}

func (b *targetTestBackend) Displays() ([]cu.Display, error) { return b.displays, nil }
func (b *targetTestBackend) Windows() ([]cu.Window, error)   { return b.onscreen, nil }
func (b *targetTestBackend) AllWindows() ([]cu.Window, error) {
	return b.allWindows, nil
}
func (b *targetTestBackend) Capture(_ context.Context, d cu.Display) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: b.dispImgs[d.ID]}, image.Point{}, draw.Src)
	return img, nil
}
func (b *targetTestBackend) CaptureWindow(_ context.Context, w cu.Window) (image.Image, error) {
	c, ok := b.winImgs[w.ID]
	if !ok {
		return nil, errors.New("window capture unavailable")
	}
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	return img, nil
}

func TestResolveTargetFallbackAndDisplayRouting(t *testing.T) {
	mainDisp := cu.Display{Index: 0, ID: 1, Main: true, OriginX: 0, OriginY: 0, LogicalW: 1440, LogicalH: 900, PixelW: 1440, PixelH: 900, Scale: 1}
	vdisp := cu.Display{Index: 1, ID: 2, Main: false, OriginX: 1440, OriginY: 0, LogicalW: 1600, LogicalH: 1000, PixelW: 1600, PixelH: 1000, Scale: 1}
	offscreenWin := cu.Window{ID: 172495, PID: 10, App: "Zen", Title: "DNS", Offscreen: true, OriginX: 50, OriginY: 60, LogicalW: 1200, LogicalH: 800}
	vdispWin := cu.Window{ID: 172500, PID: 11, App: "Zen", Title: "CF", OriginX: 1500, OriginY: 40, LogicalW: 1400, LogicalH: 900}

	b := &targetTestBackend{
		displays:   []cu.Display{mainDisp, vdisp},
		onscreen:   []cu.Window{vdispWin},
		allWindows: []cu.Window{vdispWin, offscreenWin},
		dispImgs: map[uint32]color.RGBA{
			1: {R: 220, G: 30, B: 30, A: 255},
			2: {R: 30, G: 210, B: 60, A: 255},
		},
		winImgs: map[uint32]color.RGBA{
			172495: {R: 30, G: 90, B: 230, A: 255},
			172500: {R: 230, G: 200, B: 30, A: 255},
		},
	}
	h := NewWith(func() (cu.Backend, error) { return b, nil }, func() bool { return true })
	ctx := context.Background()

	// 1. Offscreen window (other Space): not in Windows(), resolved via AllWindows() instead of falling back to main display.
	img, label, actualWin, actualDisp, err := captureLiveTarget(ctx, b, 172495, 0)
	if err != nil {
		t.Fatalf("offscreen capture: %v", err)
	}
	if actualWin != 172495 || actualDisp != 1 || label != "Zen DNS" {
		t.Fatalf("offscreen capture got win=%d disp=%d label=%q, want 172495/1/Zen DNS", actualWin, actualDisp, label)
	}
	if px := img.At(10, 10).(color.RGBA); px.B < 200 {
		t.Fatalf("expected offscreen window blue frame, got %+v", px)
	}
	win, ox, oy, lw, lh, hasBound, err := h.resolveDirectSpace(b, 172495, 0)
	if err != nil || !hasBound || win.ID != 172495 || ox != 50 || oy != 60 || lw != 1200 || lh != 800 {
		t.Fatalf("offscreen direct space: win=%+v bounds=(%v,%v,%v,%v) bound=%v err=%v", win, ox, oy, lw, lh, hasBound, err)
	}

	// 2. Virtual/secondary display target (windowID=0, displayID=2): routes to display 2, not main display.
	img, _, actualWin, actualDisp, err = captureLiveTarget(ctx, b, 0, 2)
	if err != nil {
		t.Fatalf("vdisp capture: %v", err)
	}
	if actualWin != 0 || actualDisp != 2 {
		t.Fatalf("vdisp capture got win=%d disp=%d, want 0/2", actualWin, actualDisp)
	}
	if px := img.At(10, 10).(color.RGBA); px.G < 180 {
		t.Fatalf("expected virtual display green frame, got %+v", px)
	}
	_, ox, oy, lw, lh, hasBound, err = h.resolveDirectSpace(b, 0, 2)
	if err != nil || hasBound || ox != 1440 || oy != 0 || lw != 1600 || lh != 1000 {
		t.Fatalf("vdisp direct space: bounds=(%v,%v,%v,%v) bound=%v err=%v", ox, oy, lw, lh, hasBound, err)
	}

	// 3. Closed window with explicit displayID=2 falls back to display 2 rather than main display.
	_, _, actualWin, actualDisp, err = captureLiveTarget(ctx, b, 999999, 2)
	if err != nil || actualWin != 0 || actualDisp != 2 {
		t.Fatalf("closed window + displayID=2 got win=%d disp=%d err=%v, want 0/2", actualWin, actualDisp, err)
	}

	// The preview may show the display then; a click there would land on what is under the window.
	if r, err := h.Input(ctx, api.CUInput{Kind: "click", WindowID: 999999, DisplayID: 2, X: 0.5, Y: 0.5}); err != nil || r.OK {
		t.Fatalf("click on a closed window: %+v %v, want refused", r, err)
	}

	// 4. Window on display 2 resolves its actual display (2) even when stale displayID=1 is passed.
	_, _, actualWin, actualDisp, err = captureLiveTarget(ctx, b, 172500, 1)
	if err != nil || actualWin != 172500 || actualDisp != 2 {
		t.Fatalf("window on vdisp with stale displayID=1 got win=%d disp=%d err=%v, want 172500/2", actualWin, actualDisp, err)
	}
	win, ox, oy, lw, lh, hasBound, err = h.resolveDirectSpace(b, 172500, 1)
	if err != nil || !hasBound || win.ID != 172500 || ox != 1500 || oy != 40 || lw != 1400 || lh != 900 {
		t.Fatalf("moved window direct space with stale displayID=1: win=%+v bounds=(%v,%v,%v,%v) bound=%v err=%v", win, ox, oy, lw, lh, hasBound, err)
	}

	// 5. Missing window and unknown displayID fall back to main display (1).
	_, _, actualWin, actualDisp, err = captureLiveTarget(ctx, b, 999999, 777)
	if err != nil || actualWin != 0 || actualDisp != 1 {
		t.Fatalf("fallback to main got win=%d disp=%d err=%v, want 0/1", actualWin, actualDisp, err)
	}
}

// A live view opened while a script is at work shows its picture before the script ends.
func TestStreamStartsDuringScript(t *testing.T) {
	held := newHeldBackend(t)
	backends := make(chan cu.Backend, 2) // the script's, then the view's
	backends <- held
	backends <- &mockBackend{}
	h := NewWith(func() (cu.Backend, error) { return <-backends, nil }, func() bool { return true })
	script := runScript(t, h, "long", "shot")
	within(t, "the script's picture", held.taking)

	sub, unsub := h.Subscribe("host@test", 0, 0, Tier("large"), nil)
	defer unsub()
	within(t, "the view's first frame", sub.Notify())
	if pkt := sub.Take(); pkt == nil || !pkt.Full {
		t.Fatalf("expected initial full frame during the script, got %+v", pkt)
	}

	held.release()
	if got := within(t, "the script", script); got.err != nil || !got.res.OK {
		t.Fatalf("script failed: %+v %v", got.res, got.err)
	}
}

// A recording goes on between its session's scripts, whatever other sessions do, and comes back
// with the one that stops it; turned off, Computer Use keeps none.
func TestRecordingAcrossScripts(t *testing.T) {
	h := NewWith(func() (cu.Backend, error) { return &appsBackend{}, nil }, func() bool { return true })
	run := func(as, script string) api.CUResult {
		t.Helper()
		got := within(t, script, runScript(t, h, as, script))
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got.res
	}
	if res := run("a", "shot --window 3\nrecord start"); !res.OK || res.VideoBase64 != "" {
		t.Fatalf("%+v", res)
	}
	if state, _ := h.State(); state != "running" {
		t.Errorf("while it records: %s", state)
	}
	for i := range 12 {
		run(string(rune('b'+i)), "shot --window 3")
	}
	res := run("a", "click 50,50\nrecord stop")
	video, _ := base64.StdEncoding.DecodeString(res.VideoBase64)
	if !res.OK || http.DetectContentType(video) != "video/webm" || !strings.Contains(res.Text, " click 50,50") {
		t.Fatalf("%s: %d bytes", res.Text, len(video))
	}
	if state, _ := h.State(); state != "sleeping" {
		t.Errorf("after it: %s", state)
	}
	run("a", "record start")
	h.SetEnabled(false)
	h.SetEnabled(true)
	if res := run("a", "record stop"); res.OK || !strings.Contains(res.Error, "nothing is being recorded") {
		t.Errorf("after Computer Use was off: %+v", res)
	}
}

func TestPowerGuardAndHighFPSPreviewLifecycle(t *testing.T) {
	var mu sync.Mutex
	var calls []bool
	pg := newPowerGuard(func(on bool) {
		mu.Lock()
		calls = append(calls, on)
		mu.Unlock()
	})
	snap := func() []bool {
		mu.Lock()
		defer mu.Unlock()
		out := make([]bool, len(calls))
		copy(out, calls)
		return out
	}
	assertCalls := func(want ...bool) {
		t.Helper()
		got := snap()
		if len(got) != len(want) {
			t.Fatalf("power calls = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("power calls = %v, want %v", got, want)
			}
		}
	}

	// Direct guard idempotency and re-acquire.
	r1 := pg.acquire()
	r2 := pg.acquire()
	r1()
	r1() // double release must not underflow
	assertCalls(true)
	r2()
	assertCalls(true, false)
	r3 := pg.acquire()
	r3()
	assertCalls(true, false, true, false)

	// Host.Subscribe integration: mini/large never toggle; high ref-counts cleanly across targets.
	mu.Lock()
	calls = nil
	mu.Unlock()
	h := NewWith(func() (cu.Backend, error) { return &mockBackend{}, nil }, nil)
	h.power = pg

	_, unMini := h.Subscribe("pc", 0, 0, Tier("mini"), nil)
	_, unLarge := h.Subscribe("pc", 0, 0, Tier("large"), nil)
	assertCalls()

	_, unHigh1 := h.Subscribe("pc", 0, 0, Tier("high"), nil)
	assertCalls(true)
	_, unHigh2 := h.Subscribe("pc", 0, 0, Tier("high"), nil)
	_, unHigh3 := h.Subscribe("pc", 0, 1, Tier("high"), nil)
	assertCalls(true)

	unHigh1()
	unHigh1() // double unsub (e.g. Lite Bash close + defer) must not underflow
	assertCalls(true)
	unHigh2()
	assertCalls(true)
	unHigh3()
	assertCalls(true, false)

	unMini()
	unLarge()
	assertCalls(true, false)

	// Disabling the host while a high viewer is active immediately restores default power policy.
	_, unHigh4 := h.Subscribe("pc", 0, 0, Tier("high"), nil)
	assertCalls(true, false, true)
	h.SetEnabled(false)
	assertCalls(true, false, true, false)
	unHigh4()
	assertCalls(true, false, true, false)
}

type pacedMockBackend struct {
	mu         sync.Mutex
	img        *image.RGBA
	captureIn  []time.Time
	captureOut []time.Time
	capDelay   time.Duration
	stepFn     func(n int, img *image.RGBA)
}

func (b *pacedMockBackend) Permissions() cu.Permissions {
	return cu.Permissions{ScreenRecording: true, Accessibility: true}
}
func (b *pacedMockBackend) Displays() ([]cu.Display, error) {
	return []cu.Display{{Index: 0, ID: 1, Main: true, LogicalW: float64(b.img.Bounds().Dx()), LogicalH: float64(b.img.Bounds().Dy()), PixelW: b.img.Bounds().Dx(), PixelH: b.img.Bounds().Dy(), Scale: 1}}, nil
}
func (b *pacedMockBackend) Capture(_ context.Context, _ cu.Display) (image.Image, error) {
	in := time.Now()
	b.mu.Lock()
	n := len(b.captureIn)
	b.captureIn = append(b.captureIn, in)
	delay := b.capDelay
	if b.stepFn != nil {
		b.stepFn(n, b.img)
	}
	img := b.img
	b.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	b.mu.Lock()
	out := time.Now()
	cp := image.NewRGBA(img.Bounds())
	copy(cp.Pix, img.Pix)
	b.captureOut = append(b.captureOut, out)
	b.mu.Unlock()
	return cp, nil
}
func (b *pacedMockBackend) Input(cu.Window, *cu.Cursor) (cu.Input, error) {
	return nil, errors.New("unsupported")
}

func paintPattern(img *image.RGBA, offset int) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := y * img.Stride
		for x := b.Min.X; x < b.Max.X; x++ {
			stripe := ((x + y + offset) / 16) % 3
			v := uint8(((x*7 + y*13 + offset*29) ^ (stripe * 85)) & 0xff)
			img.Pix[row+x*4+0] = v
			img.Pix[row+x*4+1] = uint8((int(v) + stripe*70) & 0xff)
			img.Pix[row+x*4+2] = uint8((255 - int(v) + offset*17) & 0xff)
			img.Pix[row+x*4+3] = 255
		}
	}
}

func TestStreamHighPacingMinRestAndIdleWake(t *testing.T) {
	spec := Tier("high")
	if spec.ActiveInterval != 105*time.Millisecond || spec.IdleInterval != 220*time.Millisecond {
		t.Fatalf("unexpected high tier spec: %+v", spec)
	}
	if large := Tier("large"); large.ActiveInterval != 650*time.Millisecond || large.IdleInterval != 1800*time.Millisecond {
		t.Fatalf("large tier changed unexpectedly: %+v", large)
	}
	if mini := Tier("mini"); mini.ActiveInterval != 950*time.Millisecond || mini.IdleInterval != 2200*time.Millisecond {
		t.Fatalf("mini tier changed unexpectedly: %+v", mini)
	}

	// Verify active frame delivery and clean producer teardown without timing sleeps.
	moving := &pacedMockBackend{
		img: image.NewRGBA(image.Rect(0, 0, 320, 200)),
		stepFn: func(n int, img *image.RGBA) {
			paintPattern(img, n)
		},
	}
	hMove := NewWith(func() (cu.Backend, error) { return moving, nil }, func() bool { return true })
	subMove, unsubMove := hMove.Subscribe("host@test", 0, 0, spec, nil)
	for range 3 {
		select {
		case <-subMove.Notify():
			if subMove.Take() == nil {
				t.Fatal("nil packet during active stream")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for active frame")
		}
	}
	unsubMove()
	if got := hMove.ProducerCount(); got != 0 {
		t.Fatalf("producer count after unsub = %d, want 0", got)
	}

	// Verify static stream emits no extra frames and delivers a sudden mutation.
	staticImg := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(staticImg, staticImg.Bounds(), &image.Uniform{C: color.RGBA{30, 60, 90, 255}}, image.Point{}, draw.Src)
	mb := &mutableMockBackend{img: staticImg}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })
	sub, unsub := h.Subscribe("host@test", 0, 0, spec, nil)
	select {
	case <-sub.Notify():
		if pkt := sub.Take(); pkt == nil || !pkt.Full {
			t.Fatalf("expected initial full packet, got %+v", pkt)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for initial frame")
	}
	if pkt := sub.Take(); pkt != nil {
		t.Fatalf("expected 0 static packets, got seq=%d len=%d", pkt.Seq, len(pkt.Wire))
	}
	mb.mu.Lock()
	draw.Draw(mb.img, image.Rect(100, 100, 220, 200), &image.Uniform{C: color.RGBA{230, 40, 40, 255}}, image.Point{}, draw.Src)
	mb.mu.Unlock()
	select {
	case <-sub.Notify():
		if pkt := sub.Take(); pkt == nil {
			t.Fatal("nil packet on screen mutation")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for screen mutation")
	}
	unsub()
	if got := h.ProducerCount(); got != 0 {
		t.Fatalf("producer count after unsub = %d, want 0", got)
	}
}

func TestStreamRawUnchangedSkipsReencodeAndReusesBuffer(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2560, 1600))
	paintPattern(src, 0)
	buf1 := cu.EncodePreviewRGBAInto(nil, src, 1280)
	if buf1 == nil || len(buf1.Pix) == 0 {
		t.Fatal("expected non-empty preview buffer")
	}
	firstPtr := &buf1.Pix[0]
	buf2 := cu.EncodePreviewRGBAInto(buf1, src, 1280)
	if &buf2.Pix[0] != firstPtr {
		t.Fatal("EncodePreviewRGBAInto allocated a new buffer when dimensions matched")
	}

	a := image.NewRGBA(image.Rect(10, 20, 42, 52))
	draw.Draw(a, a.Bounds(), &image.Uniform{C: color.RGBA{12, 34, 56, 255}}, image.Point{}, draw.Src)
	b := copyRGBAInto(nil, a)
	if !sameRGBA(a, b) {
		t.Fatal("sameRGBA returned false for equal sub-rect image")
	}
	a.SetRGBA(15, 25, color.RGBA{200, 34, 56, 255})
	if sameRGBA(a, b) {
		t.Fatal("sameRGBA returned true after pixel mutation")
	}
}

func TestStreamSlowViewerDegradesRecoversAndIsolatesFastViewer(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	paintPattern(img, 0)
	mb := &mutableMockBackend{img: img}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })
	spec := Tier("high")

	fastSub, fastUnsub := h.Subscribe("host@test", 0, 0, spec, nil)
	defer fastUnsub()
	slowSub, slowUnsub := h.Subscribe("host@test", 0, 0, spec, nil)
	defer slowUnsub()

	waitPkt := func(sub *StreamSub, label string) *EncodedPacket {
		t.Helper()
		select {
		case <-sub.Notify():
			pkt := sub.Take()
			if pkt == nil {
				t.Fatalf("%s: nil packet", label)
			}
			return pkt
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: timed out", label)
			return nil
		}
	}
	initialFast := waitPkt(fastSub, "fast initial")
	initialSlow := waitPkt(slowSub, "slow initial")
	if !initialFast.Full || !initialSlow.Full {
		t.Fatalf("expected full initial frames: fast=%v slow=%v", initialFast.Full, initialSlow.Full)
	}

	// Simulate severe congestion on slowSub only.
	slowSub.ReportWrite(360*time.Millisecond, len(initialSlow.Wire))
	slowSub.mu.Lock()
	gotTier := slowSub.pace.QualityTier
	slowSub.mu.Unlock()
	if gotTier != 2 {
		t.Fatalf("slowSub qualityTier = %d, want 2", gotTier)
	}

	// Mutate full frame: fastSub stays at Q72 while slowSub gets compact Q26 full frame.
	mb.mu.Lock()
	paintPattern(mb.img, 7)
	mb.mu.Unlock()
	h.NotifyProducers()

	fastMoving := waitPkt(fastSub, "fast moving")
	slowMoving := waitPkt(slowSub, "slow moving")
	if len(slowMoving.Wire) >= len(fastMoving.Wire) {
		t.Fatalf("expected degraded slow packet smaller than fast packet: slow=%d fast=%d", len(slowMoving.Wire), len(fastMoving.Wire))
	}
	fastSub.mu.Lock()
	fastShownLow := fastSub.pace.ShownLowQ
	fastTier := fastSub.pace.QualityTier
	fastSub.mu.Unlock()
	if fastShownLow || fastTier != 0 {
		t.Fatalf("fast viewer affected by slow viewer: shownLow=%v tier=%d", fastShownLow, fastTier)
	}

	// Verify untaken pending frame is overwritten directly with latest degraded full frame.
	slowSub.mu.Lock()
	slowSub.pending = &EncodedPacket{Seq: slowMoving.Seq, Full: true, Wire: slowMoving.Wire}
	slowSub.mu.Unlock()
	mb.mu.Lock()
	paintPattern(mb.img, 19)
	mb.mu.Unlock()
	h.NotifyProducers()
	_ = waitPkt(fastSub, "fast overwrite tick")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		slowSub.mu.Lock()
		seq := slowSub.lastSeq
		need := slowSub.needFull
		slowSub.mu.Unlock()
		if seq > slowMoving.Seq && !need {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	overwritten := slowSub.Take()
	select {
	case <-slowSub.Notify():
	default:
	}
	if overwritten == nil || !overwritten.Full || overwritten.Seq <= slowMoving.Seq {
		t.Fatalf("expected overwritten newer full frame for slowSub, got %+v (prev seq=%d)", overwritten, slowMoving.Seq)
	}

	// Stop mutating and wait for idle crisp recovery (>450ms + 200ms poll).
	recovered := waitPkt(slowSub, "slow idle recovery")
	if !recovered.Full || len(recovered.Wire) <= len(overwritten.Wire) {
		t.Fatalf("expected larger crisp recovery frame: rec=%d low=%d full=%v", len(recovered.Wire), len(overwritten.Wire), recovered.Full)
	}
	slowSub.mu.Lock()
	recLow := slowSub.pace.ShownLowQ
	recTier := slowSub.pace.QualityTier
	slowSub.mu.Unlock()
	if recLow || recTier != 0 {
		t.Fatalf("slowSub did not clear low-Q state after idle recovery: shownLow=%v tier=%d", recLow, recTier)
	}

	// Also verify moving recovery after 2 fast writes past streamRecoverMove.
	slowSub.ReportWrite(220*time.Millisecond, len(recovered.Wire))
	slowSub.mu.Lock()
	slowSub.pace.LastCongested = time.Now().Add(-600 * time.Millisecond)
	slowSub.pace.ShownLowQ = true
	slowSub.mu.Unlock()
	slowSub.ReportWrite(20*time.Millisecond, 40*1024)
	slowSub.ReportWrite(20*time.Millisecond, 40*1024)
	slowSub.mu.Lock()
	movedTier := slowSub.pace.QualityTier
	movedNeed := slowSub.needFull
	slowSub.mu.Unlock()
	if movedTier != 0 || !movedNeed {
		t.Fatalf("expected moving recovery to reset tier=0 and request crisp full, got tier=%d needFull=%v", movedTier, movedNeed)
	}

	fastUnsub()
	slowUnsub()
	if got := h.ProducerCount(); got != 0 {
		t.Fatalf("producer count after unsub = %d, want 0", got)
	}
}

func TestStreamActiveWriteDegradesBeforeReturnAndKeepsTier(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	paintPattern(img, 0)
	mb := &mutableMockBackend{img: img}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, func() bool { return true })
	sub, unsub := h.Subscribe("host@test", 0, 0, Tier("high"), nil)
	defer unsub()

	select {
	case <-sub.Notify():
		_ = sub.Take()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for initial frame")
	}

	// Simulate an in-flight write blocked for >320ms without returning yet.
	sub.mu.Lock()
	sub.pace.WriteStart = time.Now().Add(-360 * time.Millisecond)
	sub.pace.ShownLowQ = true
	sub.pace.LastCongested = time.Now().Add(-600 * time.Millisecond)
	sub.mu.Unlock()

	// Static recovery must NOT fire while the slow write is still in flight.
	now := time.Now()
	need, qTier, _, shownLow, _, writing := sub.effectiveState(now)
	if !writing || qTier != 2 || !shownLow || need {
		t.Fatalf("unexpected active-write state: need=%v tier=%d shownLow=%v writing=%v", need, qTier, shownLow, writing)
	}
	prod := h.producers[streamKey{tier: "high"}]
	anySharp, _, _ := prod.staticNeeds(now)
	if anySharp {
		t.Fatal("staticNeeds requested sharp recovery while write was still active")
	}

	// A qTier=0 full frame delivered while qualityTier>0 must NOT wipe qualityTier to 0.
	full := &EncodedPacket{Seq: 99, Full: true, Wire: []byte("dummy")}
	sub.deliverWithTier(full, 0)
	sub.mu.Lock()
	gotTier := sub.pace.QualityTier
	sub.mu.Unlock()
	if gotTier != 2 {
		t.Fatalf("deliverWithTier(full, 0) cleared active qualityTier: got %d, want 2", gotTier)
	}

	// Single overwrite on a fast viewer (no active slow write) must not degrade.
	fast := &StreamSub{notify: make(chan struct{}, 1)}
	fast.deliverWithTier(&EncodedPacket{Seq: 1, Full: true, Wire: []byte("a")}, 0)
	fast.deliverWithTier(&EncodedPacket{Seq: 2, Full: true, Wire: []byte("b")}, 0)
	fast.mu.Lock()
	fastTier := fast.pace.QualityTier
	sub.EndWrite(0)
	fast.mu.Unlock()
	if fastTier != 0 {
		t.Fatalf("single full-frame overwrite falsely degraded fast viewer: tier=%d", fastTier)
	}
}
