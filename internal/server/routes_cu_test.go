package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/cuhost"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/macright"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

const cuEndpoint = "/v1/internal/cu/run"

// The destination decides support. Never send a host command to a Lite Bash connection.
func TestCUHost(t *testing.T) {
	t.Parallel()
	l := start(t)
	var cap api.CUCap
	l.want(200, "socket", "GET", "/v1/internal/cu/cap", nil, &cap)
	if cap.OS != runtime.GOOS || cap.Supported != cu.Supported() {
		t.Fatalf("capability: %+v", cap)
	}
	refs := []string{place.At("laptop", l.s.ownName())}
	if !cap.Supported {
		refs = append(refs, "", place.At("", l.s.ownName()))
	}
	for _, ref := range refs {
		var e api.Error
		l.want(501, "socket", "POST", cuEndpoint, api.CURun{Computer: ref, Script: "status"}, &e)
		if e.Code != "cu_not_supported" {
			t.Fatalf("computer %q: %+v", ref, e)
		}
	}
}

// A synthetic display that never accesses the test machine's screen or input.
type cuScreen struct {
	cu.Backend
	img *image.RGBA
}

func (b cuScreen) Displays() ([]cu.Display, error) {
	size := b.img.Bounds().Size()
	return []cu.Display{{Main: true, LogicalW: float64(size.X), LogicalH: float64(size.Y), Scale: 1}}, nil
}

func (b cuScreen) Capture(context.Context, cu.Display) (image.Image, error) { return b.img, nil }

func cuDisplay(img *image.RGBA) func(*Server, config.Config, string) {
	return func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return cuScreen{img: img}, nil }, nil)
	}
}

func TestCUScriptSession(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 800, 500))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(60, 60, 180, 100), image.Black, image.Point{}, draw.Src)
	l := startWith(t, cuDisplay(img))
	call := func(as, session, script string) api.CUResult {
		t.Helper()
		var out api.CUResult
		l.want(200, as, "POST", cuEndpoint, api.CURun{
			Computer: place.At("", l.s.ownName()), Script: script, Session: session, Format: "jpg",
		}, &out)
		return out
	}
	// An invalid target aborts the script and returns the last usable image.
	f := call("socket", "one", "shot\nclick Z99\nshot")
	if f.OK || f.Error == "" || f.MIME != "image/jpeg" || f.MarkedBase64 == "" || f.RawBase64 != "" || len(f.Marks) == 0 {
		t.Fatalf("stopped script: %q, marks=%d, mime=%s", f.Text, len(f.Marks), f.MIME)
	}
	target := "resolve " + f.Marks[0].Label
	got := call("socket", "one", target)
	if !got.OK || !strings.Contains(got.Text, "screen=") || got.MarkedBase64 != "" {
		t.Fatalf("resolve: %q", got.Text)
	}
	if other := call("socket", "two", target); other.OK || other.MarkedBase64 != "" {
		t.Fatal("another session resolved the previous frame")
	}
	if other := call("bare", "one", "zoom A"); other.OK || other.MarkedBase64 != "" {
		t.Fatal("another caller obtained the previous frame")
	}
	got = call("socket", "one", "zoom A")
	if !got.OK || got.OutW <= 0 || got.OutW >= f.OutW || got.OutH <= 0 || got.OutH >= f.OutH {
		t.Fatalf("zoom: %dx%d, %q", got.OutW, got.OutH, got.Text)
	}
}

// A linked agent sends its person's login to the provider. The response
// carries both images in one request, including when larger than 4 MiB.
func TestCULink(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	_, _ = rand.New(rand.NewSource(1)).Read(img.Pix)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	provider, client := startWith(t, cuDisplay(img)), start(t)
	_, node := pairBoth(t, provider, client)
	ch := client.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(client.work), Text: "first"})
	client.waitReply("web", ch, "ok: first")
	as := "agent-in:" + client.agentOf(ch)
	req := api.CURun{Computer: place.At("", client.s.nodeName(node)), Script: "shot", Raw: true, Format: "png"}
	var body string
	if code := client.do(as, "POST", cuEndpoint, req, &body); code != http.StatusOK {
		t.Fatalf("linked capture: %d %.200s", code, body)
	}
	var out api.CUResult
	if err := json.Unmarshal([]byte(body), &out); err != nil || !out.OK || len(body) <= 4<<20 || out.MIME != "image/png" {
		t.Fatalf("linked capture: %d bytes, error %v, %q", len(body), err, out.Error)
	}
	for i, enc := range []string{out.MarkedBase64, out.RawBase64} {
		buf, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := image.Decode(bytes.NewReader(buf))
		want := img.Bounds()
		if i == 0 {
			want = cu.FrameRuler(img).Bounds()
		}
		if err != nil || got.Bounds() != want {
			t.Fatalf("incomplete linked screenshot %d: got %v want %v err %v", i, got.Bounds(), want, err)
		}
	}
	lid, _ := provider.s.links.Of(client.s.self)
	// Calling a Lite Bash computer returns 501 listing available Link hosts and clarifying scripts are unsupported.
	var unsup api.Error
	client.want(http.StatusNotImplemented, as, "POST", cuEndpoint, api.CURun{Computer: place.At("laptop", client.s.ownName()), Script: "windows"}, &unsup)
	wantHost := place.At(place.Host, client.s.nodeName(node))
	if unsup.Code != "cu_not_supported" || !strings.Contains(unsup.Message, wantHost) || !strings.Contains(unsup.Message, "Lite Bash") {
		t.Fatalf("expected 501 with available Link host %q, got %+v", wantHost, unsup)
	}
	provider.want(200, "socket", "PUT", grantPath("link:"+lid, client.s.personID(client.s.meID())), api.MachineGrant{All: true, Harness: []string{"*"}}, nil)
	if code := client.do(as, "POST", cuEndpoint, req, nil); code != http.StatusForbidden {
		t.Fatalf("after revoking Bash: %d", code)
	}
}

// An agent running elsewhere must use the login that called its turn. A
// grant to a different person on the same node does not travel with it.
func TestCUCallingNode(t *testing.T) {
	t.Parallel()
	r := newFarRig(t)
	r.b.s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return cuScreen{}, nil }, nil)
	req := api.CURun{Computer: "host@Bravo", Script: "version"}
	r.call(r.kumo)
	code, raw := r.ir("POST", cuEndpoint, req)
	r.done(r.kumo)
	var out api.CUResult
	if code != 200 || json.Unmarshal([]byte(raw), &out) != nil || !out.OK {
		t.Fatalf("calling node's host: %d %.200s", code, raw)
	}
	r.call(r.guest)
	defer r.done(r.guest)
	if code, _ := r.ir("POST", cuEndpoint, req); code != http.StatusForbidden {
		t.Fatalf("guest turn: %d", code)
	}
}

type liveTestScreen struct {
	cu.Backend
	mu  sync.Mutex
	img *image.RGBA
}

func (b *liveTestScreen) Displays() ([]cu.Display, error) {
	b.mu.Lock()
	size := b.img.Bounds().Size()
	b.mu.Unlock()
	return []cu.Display{{Main: true, LogicalW: float64(size.X), LogicalH: float64(size.Y), Scale: 1}}, nil
}

func (b *liveTestScreen) Capture(context.Context, cu.Display) (image.Image, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	cp := image.NewRGBA(b.img.Bounds())
	copy(cp.Pix, b.img.Pix)
	return cp, nil
}

func (b *liveTestScreen) setPatch(r image.Rectangle, c color.RGBA) {
	b.mu.Lock()
	defer b.mu.Unlock()
	draw.Draw(b.img, r, &image.Uniform{C: c}, image.Point{}, draw.Src)
}

func readOneCUPacket(t *testing.T, rd io.Reader) (api.CUStreamHeader, [][]byte) {
	t.Helper()
	var lenBuf [4]byte
	if _, err := io.ReadFull(rd, lenBuf[:]); err != nil {
		t.Fatalf("read packet header len: %v", err)
	}
	hdrLen := binary.BigEndian.Uint32(lenBuf[:])
	hdrBytes := make([]byte, hdrLen)
	if _, err := io.ReadFull(rd, hdrBytes); err != nil {
		t.Fatalf("read packet header: %v", err)
	}
	var hdr api.CUStreamHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	slices := make([][]byte, len(hdr.Patches))
	for i, p := range hdr.Patches {
		buf := make([]byte, p.Len)
		if _, err := io.ReadFull(rd, buf); err != nil {
			t.Fatalf("read patch %d: %v", i, err)
		}
		slices[i] = buf
	}
	return hdr, slices
}

// openCUStream opens l's live view with query as its page: the packets, and the way to leave it.
func openCUStream(t *testing.T, l *live, query string) (packets io.Reader, leave func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", l.base+"/v1/internal/cu/stream?"+query, nil)
	req.Header.Set("Cookie", pageCookie(l.s))
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("stream %s: err=%v resp=%v", query, err, resp)
	}
	return resp.Body, func() { cancel(); resp.Body.Close() }
}

// wantFullFrame reads the first packet of a viewer: the whole screen, the colour of its top left
// corner given back.
func wantFullFrame(t *testing.T, packets io.Reader) (api.CUStreamHeader, color.RGBA) {
	t.Helper()
	hdr, patches := readOneCUPacket(t, packets)
	if hdr.Kind != "full" || len(patches) != 1 {
		t.Fatalf("the first packet is not a full frame: %+v", hdr)
	}
	return hdr, decodePatchRGB(t, patches[0])
}

// waitPatch reads until a change of the screen comes as a patch.
func waitPatch(t *testing.T, packets io.Reader) {
	t.Helper()
	for {
		hdr, patches := readOneCUPacket(t, packets)
		if hdr.Kind != "patch" {
			continue
		}
		if len(patches) == 0 {
			t.Fatalf("an empty patch: %+v", hdr)
		}
		decodePatchRGB(t, patches[0])
		return
	}
}

// waitCUAsleep waits until l's host captures no more, nobody watching it.
func waitCUAsleep(t *testing.T, l *live) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		state, _ := l.s.cu.host.State()
		if state == "sleeping" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("nobody watches, the screen is still captured: %s", state)
		}
	}
}

// Every viewer of the live view gets the whole screen first, one coming later too, then what
// changes as patches; the screen is captured no more once they all left.
func TestCULiveStream(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{245, 245, 245, 255}}, image.Point{}, draw.Src)
	scr := &liveTestScreen{img: img}
	l := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})
	var hosts []api.CUHostInfo
	l.want(200, "socket", "GET", "/v1/internal/cu/hosts", nil, &hosts)
	if len(hosts) == 0 || !hosts[0].Local || !hosts[0].Supported {
		t.Fatalf("expected local supported host, got %+v", hosts)
	}
	first, leaveFirst := openCUStream(t, l, "tier=mini")
	wantFullFrame(t, first)
	second, leaveSecond := openCUStream(t, l, "tier=mini")
	wantFullFrame(t, second)
	scr.setPatch(image.Rect(64, 64, 160, 128), color.RGBA{20, 120, 240, 255})
	l.s.cu.host.NotifyProducers()
	waitPatch(t, first)
	waitPatch(t, second)
	leaveFirst()
	leaveSecond()
	waitCUAsleep(t, l)
}

// The live view of a linked host is for a login that may use that host: refused once its right
// is taken.
func TestCULiveStreamLink(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{220, 235, 250, 255}}, image.Point{}, draw.Src)
	provider := startWith(t, cuDisplay(img))
	client := start(t)
	_, node := pairBoth(t, provider, client)
	query := "tier=mini&computer=" + place.At(place.Host, client.s.nodeName(node))
	packets, leave := openCUStream(t, client, query)
	wantFullFrame(t, packets)
	leave()
	waitCUAsleep(t, provider) // what is still given on to one who watches is given to a second too
	lid, _ := provider.s.links.Of(client.s.self)
	provider.want(200, "socket", "PUT", grantPath("link:"+lid, client.s.personID(client.s.meID())), api.MachineGrant{All: true, Harness: []string{"*"}}, nil)
	client.want(http.StatusForbidden, "web", "GET", "/v1/internal/cu/stream?"+query, nil, nil)
}

type inputTestInput struct {
	clicks *atomic.Int64
	lastPt *cu.FloatPoint
	mu     *sync.Mutex
}

func (i inputTestInput) Point(cu.FloatPoint, bool)                {}
func (i inputTestInput) Hold([]cu.Modifier)                       {}
func (i inputTestInput) Done()                                    {}
func (i inputTestInput) Move(cu.FloatPoint) error                 { return nil }
func (i inputTestInput) DragMove(cu.FloatPoint, cu.Button) error  { return nil }
func (i inputTestInput) Scroll(cu.FloatPoint, int, int) error     { return nil }
func (i inputTestInput) TypeText(string, bool) error              { return nil }
func (i inputTestInput) PressKey([]cu.Modifier, cu.KeyCode) error { return nil }
func (i inputTestInput) PinchZoom(cu.FloatPoint, int) error       { return nil }
func (i inputTestInput) MouseButton(pt cu.FloatPoint, _ cu.Button, down bool, _ int) error {
	if down {
		i.clicks.Add(1)
		i.mu.Lock()
		*i.lastPt = pt
		i.mu.Unlock()
	}
	return nil
}

type inputTestScreen struct {
	cuScreen
	clicks atomic.Int64
	mu     sync.Mutex
	lastPt cu.FloatPoint
}

func (b *inputTestScreen) Input(cu.Window, *cu.Cursor) (cu.Input, error) {
	return inputTestInput{clicks: &b.clicks, lastPt: &b.lastPt, mu: &b.mu}, nil
}

func TestCUInputLocalAndLink(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 1000, 600))
	scr := &inputTestScreen{cuScreen: cuScreen{img: img}}
	provider := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})
	client := start(t)
	_, node := pairBoth(t, provider, client)

	var localRes api.CUInputResult
	provider.want(200, "web", "POST", "/v1/internal/cu/input", api.CUInput{
		Kind: "click", X: 0.4, Y: 0.5, Button: "left", Count: 1,
	}, &localRes)
	if !localRes.OK || scr.clicks.Load() != 1 {
		t.Fatalf("local cu/input failed: %+v clicks=%d", localRes, scr.clicks.Load())
	}

	hostRef := place.At(place.Host, client.s.nodeName(node))
	var linkRes api.CUInputResult
	client.want(200, "web", "POST", "/v1/internal/cu/input", api.CUInput{
		Computer: hostRef, Kind: "click", X: 0.8, Y: 0.25, Button: "right", Count: 1,
	}, &linkRes)
	scr.mu.Lock()
	pt := scr.lastPt
	scr.mu.Unlock()
	if !linkRes.OK || scr.clicks.Load() != 2 || pt.X != 800 || pt.Y != 150 {
		t.Fatalf("linked cu/input failed: %+v clicks=%d pt=%v", linkRes, scr.clicks.Load(), pt)
	}
}

func pairBothNamed(t *testing.T, a, b *live, linkName, asName string) string {
	t.Helper()
	a.s.linkOrigin = a.base
	var made serverlink.View
	a.want(200, "socket", "POST", "/v1/internal/serverlinks", serverlink.NewLink{
		Name: linkName, URL: b.base, As: asName,
		Users: []api.MachineMember{{Who: b.s.self + "/*", All: true, Harness: []string{"*"}}},
	}, &made)
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ns api.Needs
		b.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns)
		i := slices.IndexFunc(ns.Pending, func(n api.Need) bool { return n.Kind == api.NeedAppJoin && n.Name == asName })
		if i >= 0 {
			b.want(200, "socket", "POST", "/v1/internal/needs/"+ns.Pending[i].ID, api.NeedAnswer{Allow: true}, nil)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no pairing need %q at B", asName)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for deadline = time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		bToA, bOk := b.s.linkc.Of(a.s.self)
		aToB, aOk := a.s.linkc.Of(b.s.self)
		if bOk && b.s.linkc.Online(bToA) && aOk && a.s.linkc.Online(aToB) && a.s.far.Remote(b.s.self).Online() {
			grant := store.Access{Admin: true, Bash: true, All: true, Harness: []string{"*"}}
			grantPeer := func(provider, peer *live) {
				lid, ok := provider.s.links.Of(peer.s.self)
				if !ok {
					return
				}
				for _, login := range []string{gate.HostID, peer.s.meID()} {
					if login == "" {
						continue
					}
					if err := provider.s.st.ChangeAccess("link:"+lid, peer.s.personID(login), "", &grant); err != nil {
						t.Fatal(err)
					}
				}
				provider.s.publishLinkAccess(lid)
			}
			grantPeer(a, b)
			grantPeer(b, a)
			return a.s.self
		}
	}
	t.Fatalf("timed out waiting for pair %q/%q to come online", linkName, asName)
	return ""
}

// The linked hosts offered for Computer Use are those that can: in the list, and in the words that
// tell an agent where it may go instead.
func TestCUHostsOfLinks(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	supported := startWith(t, cuDisplay(img))
	noScreen := func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(nil, func() bool { return false })
	}
	unsupported, client := startWith(t, noScreen), startWith(t, noScreen)
	supNode := pairBothNamed(t, supported, client, "SupPeer", "mac-node")
	unsupNode := pairBothNamed(t, unsupported, client, "UnsupPeer", "box-node")
	supName, unsupName := client.s.nodeName(supNode), client.s.nodeName(unsupNode)

	// Both have told the client that its login may use them.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var apps api.Apps
		client.want(200, "web", "GET", "/v1/internal/apps", nil, &apps)
		granted := 0
		for _, x := range apps.Apps {
			if (x.ID == supNode || x.ID == unsupNode) && x.LinkGrant != nil && x.LinkGrant.Bash {
				granted++
			}
		}
		if granted == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the grants did not arrive: %+v", apps.Apps)
		}
	}
	var hosts []api.CUHostInfo
	client.want(200, "web", "GET", "/v1/internal/cu/hosts", nil, &hosts)
	if len(hosts) != 1 || hosts[0].Name != supName || hosts[0].OS != runtime.GOOS || !hosts[0].Supported || hosts[0].Local {
		t.Fatalf("expected only supported link %q with os=%q, got %+v", supName, runtime.GOOS, hosts)
	}
	var e api.Error
	client.want(http.StatusNotImplemented, "web", "POST", cuEndpoint, api.CURun{Script: "status"}, &e)
	if !strings.Contains(e.Message, place.At(place.Host, supName)) || strings.Contains(e.Message, unsupName) {
		t.Fatalf("where it may go instead: %+v", e)
	}
}

func decodePatchRGB(t *testing.T, jpg []byte) color.RGBA {
	t.Helper()
	im, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	r, g, b, _ := im.At(im.Bounds().Min.X+10, im.Bounds().Min.Y+10).RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

// windowScreen is a screen with one window (77), red.
type windowScreen struct{ *liveTestScreen }

func (windowScreen) Windows() ([]cu.Window, error) {
	return []cu.Window{{ID: 77, LogicalW: 320, LogicalH: 200}}, nil
}

func (windowScreen) CaptureWindow(context.Context, cu.Window) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{240, 20, 20, 255}}, image.Point{}, draw.Src)
	return img, nil
}

// The live view of a linked host, for several here: each gets its frames, one leaving takes
// nothing from the others, and that host captures no more once all left. A computer named goes
// before the channel's own, with none of the channel's window; a linked Iridium's channel is
// seen there.
func TestCULiveStreamLinkViewers(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{20, 100, 230, 255}}, image.Point{}, draw.Src)
	scr := &liveTestScreen{img: img}
	provider := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return windowScreen{scr}, nil }, nil)
	})
	client := start(t)
	_, node := pairBoth(t, provider, client)
	hostRef := place.At(place.Host, client.s.nodeName(node))
	blue := func(c color.RGBA) bool { return c.B > 180 && c.R < 80 }

	// An agent of this channel worked in a window of the client's own host; the other has one of
	// that number too.
	if err := client.s.ch.Create(store.Channel{ID: "local-ch"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.s.ch.Join("local-ch", "local-agent", nil, "Agent", false); err != nil {
		t.Fatal(err)
	}
	client.s.recordCUActivity(caller{session: "local-agent"}, api.CURun{Script: "shot"}, place.At(place.Host, client.s.ownName()), api.CUResult{OK: true, WindowID: 77})
	first, leaveFirst := openCUStream(t, client, "channel=local-ch&computer="+hostRef+"&tier=mini")
	if hdr, c := wantFullFrame(t, first); !blue(c) || hdr.WindowID != 0 {
		t.Fatalf("not the linked host's screen: %+v %+v", hdr, c)
	}
	second, leaveSecond := openCUStream(t, client, "computer="+hostRef+"&tier=mini")
	wantFullFrame(t, second)

	scr.setPatch(image.Rect(64, 64, 160, 128), color.RGBA{20, 220, 80, 255})
	provider.s.cu.host.NotifyProducers()
	waitPatch(t, first)
	waitPatch(t, second)
	leaveFirst()
	scr.setPatch(image.Rect(192, 64, 288, 128), color.RGBA{240, 220, 20, 255})
	provider.s.cu.host.NotifyProducers()
	waitPatch(t, second)
	leaveSecond()
	waitCUAsleep(t, provider)

	far, _ := openCUStream(t, client, "channel="+node+"/ch-far&tier=mini")
	if _, c := wantFullFrame(t, far); !blue(c) {
		t.Fatalf("a linked Iridium's channel: %+v", c)
	}
}

// Who opens the live view of a linked host after more changes than are kept for it sees the
// screen as it is now.
func TestCULinkedLateViewer(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	scr := &liveTestScreen{img: img}
	provider := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})
	client := start(t)
	_, node := pairBoth(t, provider, client)
	query := "tier=mini&computer=" + place.At(place.Host, client.s.nodeName(node))
	corner := image.Rect(0, 0, 96, 64)
	first, _ := openCUStream(t, client, query)
	wantFullFrame(t, first)
	for i := range cuRelayMaxDeltas + 1 {
		scr.setPatch(corner, color.RGBA{uint8(255 * (i % 2)), 20, 20, 255})
		provider.s.cu.host.NotifyProducers()
		waitPatch(t, first)
	}
	scr.setPatch(corner, color.RGBA{20, 220, 80, 255})
	provider.s.cu.host.NotifyProducers()
	waitPatch(t, first)
	late, _ := openCUStream(t, client, query)
	if _, c := wantFullFrame(t, late); c.G < 160 || c.R > 80 {
		t.Fatalf("the late viewer sees an old screen: %+v", c)
	}
}

// The packets of a live view come over a Link cut anywhere: each is given on whole, one saying a
// header too large ends it.
func TestCUPacketParser(t *testing.T) {
	t.Parallel()
	fullWire, err := cuhost.EncodePacket(api.CUStreamHeader{Seq: 1, Kind: "full", MIME: "image/jpeg", W: 16, H: 16}, cu.DeltaPatch{X: 0, Y: 0, W: 16, H: 16, Data: []byte("abc")})
	if err != nil {
		t.Fatal(err)
	}
	patchWire, err := cuhost.EncodePacket(api.CUStreamHeader{Seq: 2, Kind: "patch", MIME: "image/jpeg", W: 16, H: 16}, cu.DeltaPatch{X: 0, Y: 0, W: 8, H: 8, Data: []byte("xy")})
	if err != nil {
		t.Fatal(err)
	}

	var parser cuPacketParser
	combined := append(append([]byte(nil), fullWire...), patchWire...)
	var got []cuRelayPacket
	for i := range combined {
		pkts, perr := parser.push(combined[i : i+1])
		if perr != nil {
			t.Fatal(perr)
		}
		got = append(got, pkts...)
	}
	if len(got) != 2 || got[0].kind != "full" || !bytes.Equal(got[0].wire, fullWire) || got[1].kind != "patch" || !bytes.Equal(got[1].wire, patchWire) {
		t.Fatalf("unexpected parsed packets: %+v", got)
	}

	bad := make([]byte, 4)
	binary.BigEndian.PutUint32(bad, cuRelayMaxHeaderBytes+1)
	if _, perr := parser.push(bad); perr == nil {
		t.Fatal("expected invalid header length error")
	}
}

type multiDisplayScreen struct {
	displays []cu.Display
	colors   map[uint32]color.RGBA
}

func (m *multiDisplayScreen) Permissions() cu.Permissions {
	return cu.Permissions{ScreenRecording: true, Accessibility: true}
}
func (m *multiDisplayScreen) Displays() ([]cu.Display, error) { return m.displays, nil }
func (m *multiDisplayScreen) Capture(_ context.Context, d cu.Display) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: m.colors[d.ID]}, image.Point{}, draw.Src)
	return img, nil
}
func (m *multiDisplayScreen) Input(cu.Window, *cu.Cursor) (cu.Input, error) {
	return nil, errors.New("unsupported")
}

func TestCUStreamInheritsChannelDisplayID(t *testing.T) {
	t.Parallel()
	scr := &multiDisplayScreen{
		displays: []cu.Display{
			{Index: 0, ID: 1, Main: true, LogicalW: 1440, LogicalH: 900, PixelW: 1440, PixelH: 900, Scale: 1},
			{Index: 1, ID: 42, Main: false, OriginX: 1440, LogicalW: 1600, LogicalH: 1000, PixelW: 1600, PixelH: 1000, Scale: 1},
		},
		colors: map[uint32]color.RGBA{
			1:  {R: 230, G: 30, B: 30, A: 255},
			42: {R: 30, G: 210, B: 70, A: 255},
		},
	}
	l := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})
	if err := l.s.ch.Create(store.Channel{ID: "ch-vd"}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.ch.Join("ch-vd", "sess-vd", nil, "Agent", false); err != nil {
		t.Fatal(err)
	}
	l.s.recordCUActivity(caller{session: "sess-vd"}, api.CURun{Script: "shot --vdisplay"}, place.At(place.Host, l.s.ownName()), api.CUResult{
		OK:        true,
		Target:    "Display 2",
		DisplayID: 42,
	})

	packets, _ := openCUStream(t, l, "channel=ch-vd&tier=large")
	if hdr, c := wantFullFrame(t, packets); hdr.DisplayID != 42 || c.G < 160 || c.R > 80 {
		t.Fatalf("not the agent's display: %+v %+v", hdr, c)
	}
}

// A call macOS turns down names the right that is missing, and the person at that computer is
// asked for it by the name of who called: an agent of a linked Iridium as that one names it, its
// face read through this one, whatever the call itself says; a person by theirs.
func TestCUMissingRight(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var by []api.CUBy
	provider, client := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return nil, errors.New(cu.NoScreenRight) }, nil)
		n := 0
		s.cu.host.Missing = func() []macright.Key { n++; return macright.Keys[n%2:] } // another each time: asked anew
		s.cu.host.Ask = func(b *api.CUBy, _ []macright.Key) bool {
			mu.Lock()
			defer mu.Unlock()
			by = append(by, *b)
			return true
		}
	}), start(t)
	_, node := pairBoth(t, provider, client)
	ch := client.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(client.work), Text: "first"})
	client.waitReply("web", ch, "ok: first")
	agent := client.agentOf(ch)
	var out api.CUResult
	req := api.CURun{Computer: place.At("", client.s.nodeName(node)), Script: "shot", By: &api.CUBy{Name: "someone else"}}
	client.want(200, "agent-in:"+agent, "POST", cuEndpoint, req, &out)
	if out.OK || !strings.Contains(out.Error, "Screen Recording") || !strings.Contains(out.Error, "now asks") {
		t.Fatalf("the error: %+v", out)
	}
	provider.want(200, "web", "POST", cuEndpoint, api.CURun{Script: "shot"}, &out)
	if len(by) != 2 {
		t.Fatalf("asked %d times: %+v", len(by), by)
	}
	if want := client.s.ch.Shown(agent); by[0].Name != want || by[0].Agent != api.AgentClaude || by[0].Node != client.s.ownName() {
		t.Errorf("a linked agent: %+v, not %q at %q", by[0], want, client.s.ownName())
	}
	if f := by[0].Face; f != "" && !strings.HasPrefix(f, "/v1/internal/nodes/") {
		t.Errorf("a linked agent's face is not had here: %q", f)
	}
	if by[1].Name == "" || by[1].Name == by[0].Name || by[1].Agent != "" {
		t.Errorf("a person: %+v", by[1])
	}
}

func paintTestFrame(img *image.RGBA, offset int) {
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

func paintWirePackets(t *testing.T, canvas *image.RGBA, wires [][]byte) *image.RGBA {
	t.Helper()
	for _, w := range wires {
		hdr, patches, err := parseCUPacket(w)
		if err != nil {
			t.Fatalf("parseCUPacket: %v", err)
		}
		if hdr.Kind != "full" && hdr.Kind != "patch" {
			continue
		}
		if hdr.Kind == "full" || canvas == nil || canvas.Bounds().Dx() != hdr.W || canvas.Bounds().Dy() != hdr.H {
			canvas = image.NewRGBA(image.Rect(0, 0, hdr.W, hdr.H))
		}
		for i, patch := range hdr.Patches {
			img, derr := jpeg.Decode(bytes.NewReader(patches[i]))
			if derr != nil {
				t.Fatalf("decode jpeg: %v", derr)
			}
			draw.Draw(canvas, image.Rect(patch.X, patch.Y, patch.X+patch.W, patch.Y+patch.H), img, img.Bounds().Min, draw.Src)
		}
	}
	return canvas
}

func encodeTestWire(t *testing.T, seq int64, img *image.RGBA, rect image.Rectangle, kind string, quality int) cuRelayPacket {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img.SubImage(rect), &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	wireBytes, err := cuhost.EncodePacket(api.CUStreamHeader{
		Seq:  seq,
		Kind: kind,
		MIME: "image/jpeg",
		W:    img.Bounds().Dx(),
		H:    img.Bounds().Dy(),
	}, cu.DeltaPatch{X: rect.Min.X, Y: rect.Min.Y, W: rect.Dx(), H: rect.Dy(), Data: buf.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	return cuRelayPacket{kind: kind, wire: wireBytes}
}

func TestCURelayZeroDecodeAndCompactionNoReconnect(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{20, 40, 60, 255}}, image.Point{}, draw.Src)
	scr := &liveTestScreen{img: img}
	provider := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})
	client := start(t)
	_, node := pairBoth(t, provider, client)
	query := "tier=high&computer=" + place.At(place.Host, client.s.nodeName(node))

	first, leaveFirst := openCUStream(t, client, query)
	defer leaveFirst()
	wantFullFrame(t, first)

	// Capture the active relay instance to inspect decode/encode/dial counters directly.
	client.s.cu.live.mu.Lock()
	var relay *cuRelay
	for _, r := range client.s.cu.live.relays {
		relay = r
	}
	client.s.cu.live.mu.Unlock()
	if relay == nil {
		t.Fatal("expected active cuRelay")
	}

	// Send 10 small typing patches across distinct regions: zero decodes, zero encodes, 1 dial.
	tileColors := make([]color.RGBA, 40)
	tileRect := func(i int) image.Rectangle {
		col := i % 8
		row := i / 8
		x0 := col * 48
		y0 := row * 40
		return image.Rect(x0, y0, x0+32, y0+24)
	}
	for i := range 10 {
		c := color.RGBA{uint8(20 + i*20), uint8(220 - i*15), uint8(40 + i*10), 255}
		tileColors[i] = c
		scr.setPatch(tileRect(i), c)
		provider.s.cu.host.NotifyProducers()
		waitPatch(t, first)
	}
	if d, e, dials := relay.hub.buf.decodeCount.Load(), relay.hub.buf.encodeCount.Load(), relay.dials.Load(); d != 0 || e != 0 || dials != 1 {
		t.Fatalf("fast path decoded or reconnected: decode=%d encode=%d dials=%d", d, e, dials)
	}

	// Mid-typing late joiner (#1973): initial batch must stay crisp, un-degraded, and zero-decode!
	sub2 := newCURelaySub()
	if !relay.hub.attach(sub2) {
		t.Fatal("attach sub2 failed")
	}
	defer relay.detach(sub2)
	replay := drainRelaySub(sub2)
	if len(replay) < 2 {
		t.Fatalf("expected full + typing patches for sub2, got %d packets", len(replay))
	}
	sub2.mu.Lock()
	s2Tier, s2Low := sub2.pace.QualityTier, sub2.pace.ShownLowQ
	sub2.mu.Unlock()
	if s2Tier != 0 || s2Low {
		t.Fatalf("mid-typing late joiner falsely degraded: tier=%d shownLow=%v", s2Tier, s2Low)
	}
	if d, e := relay.hub.buf.decodeCount.Load(), relay.hub.buf.encodeCount.Load(); d != 0 || e != 0 {
		t.Fatalf("mid-typing late join triggered decode/encode: decode=%d encode=%d", d, e)
	}
	canvas2 := paintWirePackets(t, nil, replay)
	for i := range 10 {
		r := tileRect(i)
		got := canvas2.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
		want := tileColors[i]
		if absDiff(got.R, want.R) > 16 || absDiff(got.G, want.G) > 16 || absDiff(got.B, want.B) > 16 {
			t.Fatalf("sub2 tile %d mismatch: got=%+v want=%+v", i, got, want)
		}
	}

	relay.detach(sub2)

	// Push 30 more distinct patches (40 total > cuRelayMaxDeltas=32): folds in memory, 0 reconnects, 0 encodes!
	for i := 10; i < 40; i++ {
		c := color.RGBA{uint8((i * 37) % 250), uint8((250 - i*19) % 250), uint8((i*53 + 20) % 250), 255}
		tileColors[i] = c
		scr.setPatch(tileRect(i), c)
		provider.s.cu.host.NotifyProducers()
		waitPatch(t, first)
	}
	if dials := relay.dials.Load(); dials != 1 {
		t.Fatalf("expected 0 upstream reconnects after 40 patches, got dials=%d", dials)
	}
	relay.hub.mu.Lock()
	auth := relay.hub.buf.canvasAuthoritative
	relay.hub.mu.Unlock()
	if !auth {
		t.Fatal("expected folded patches to mark canvasAuthoritative")
	}
	if e := relay.hub.buf.encodeCount.Load(); e != 0 {
		t.Fatalf("expected lazy fold without encode until needed, got encode=%d", e)
	}

	// Sub 3 joins after 40 patches: receives 1 compacted full frame with all 40 patches intact.
	sub3 := newCURelaySub()
	if !relay.hub.attach(sub3) {
		t.Fatal("attach sub3 failed")
	}
	defer relay.detach(sub3)
	replay3 := drainRelaySub(sub3)
	if len(replay3) != 1 {
		t.Fatalf("expected 1 compacted full frame for sub3, got %d", len(replay3))
	}
	if e := relay.hub.buf.encodeCount.Load(); e != 1 {
		t.Fatalf("expected exactly 1 encode for compacted late join, got %d", e)
	}
	canvas3 := paintWirePackets(t, nil, replay3)
	for i := range 40 {
		r := tileRect(i)
		got := canvas3.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
		want := tileColors[i]
		if absDiff(got.R, want.R) > 20 || absDiff(got.G, want.G) > 20 || absDiff(got.B, want.B) > 20 {
			t.Fatalf("sub3 tile %d mismatch: got=%+v want=%+v", i, got, want)
		}
	}

	relay.detach(sub3)
	relay.detach(sub2)
	leaveFirst()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && client.s.cu.live.relayCount() > 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if n := client.s.cu.live.relayCount(); n != 0 {
		t.Fatalf("relayCount = %d after all viewers left, want 0", n)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestCURelaySlowViewerCoalescesRecoversAndIsolatesFast(t *testing.T) {
	hub := newCUFrameHub(func() {})
	fast := newCURelaySub()
	slow := newCURelaySub()
	if !hub.attach(fast) || !hub.attach(slow) {
		t.Fatal("attach failed")
	}

	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	paintTestFrame(img, 0)
	initPkt := encodeTestWire(t, 1, img, img.Bounds(), "full", 72)
	hub.broadcast(initPkt)
	_ = drainRelaySub(fast)
	slowInit := drainRelaySub(slow)
	if len(slowInit) != 1 {
		t.Fatalf("expected 1 initial packet for slow, got %d", len(slowInit))
	}

	// Mark slow subscriber severely congested without touching fast subscriber.
	slow.reportWrite(360*time.Millisecond, len(slowInit[0]))

	var lastFast, lastSlow []byte
	for i := 2; i <= 11; i++ {
		paintTestFrame(img, i*5)
		pkt := encodeTestWire(t, int64(i), img, img.Bounds(), "full", 72)
		hub.broadcast(pkt)
		fpkts := drainRelaySub(fast)
		if len(fpkts) != 1 || len(fpkts[0]) != len(pkt.wire) {
			t.Fatalf("frame %d: fast viewer altered: got %d pkts", i, len(fpkts))
		}
		lastFast = fpkts[0]
		slow.mu.Lock()
		qlen := len(slow.queue)
		slow.mu.Unlock()
		if qlen != 1 {
			t.Fatalf("frame %d: expected coalesced slow queue len 1, got %d", i, qlen)
		}
		if i == 11 {
			spkts := drainRelaySub(slow)
			if len(spkts) != 1 {
				t.Fatalf("expected 1 latest coalesced packet for slow, got %d", len(spkts))
			}
			lastSlow = spkts[0]
			slow.reportWrite(360*time.Millisecond, len(lastSlow))
		} else {
			slow.reportWrite(260*time.Millisecond, len(lastFast))
		}
	}

	if len(lastSlow) >= len(lastFast) {
		t.Fatalf("expected degraded slow frame smaller than fast frame: slow=%d fast=%d", len(lastSlow), len(lastFast))
	}
	fast.mu.Lock()
	fTier, fLow := fast.pace.QualityTier, fast.pace.ShownLowQ
	fast.mu.Unlock()
	if fTier != 0 || fLow {
		t.Fatalf("fast viewer affected by slow viewer: tier=%d shownLow=%v", fTier, fLow)
	}

	// After stopping for >=450ms, tryRecover returns a crisp Q72 full frame.
	if _, ok := hub.tryRecover(slow); ok {
		t.Fatal("recovered too early before idle window elapsed")
	}
	time.Sleep(500 * time.Millisecond)
	rec, ok := hub.tryRecover(slow)
	if !ok || len(rec) <= len(lastSlow) {
		t.Fatalf("expected crisp recovery frame: ok=%v rec=%d slow=%d", ok, len(rec), len(lastSlow))
	}
	slow.mu.Lock()
	sTier, sLow := slow.pace.QualityTier, slow.pace.ShownLowQ
	slow.mu.Unlock()
	if sTier != 0 || sLow {
		t.Fatalf("slow viewer did not clear degraded state after recovery: tier=%d shownLow=%v", sTier, sLow)
	}
}

func TestCULiteBashSlowViewerPixelExactNoStaleTiles(t *testing.T) {
	hub := &remote.Hub{}
	s, cfg, work := setupWith(t, func(o *session.Options) { o.Remote = hub })
	provider := serveLive(t, s, cfg, work, func(s *Server, _ config.Config, _ string) {
		s.Remote = hub
		s.WatchMachines()
	})
	tok := provider.newComputer("winsov")
	provider.mine(tok.App.ID)

	base := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	paintTestFrame(base, 0)
	scr := &liveTestScreen{img: base}
	cuh := cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)

	exe, err := executor.New(executor.Options{
		URL:    "ws" + strings.TrimPrefix(provider.base, "http") + "/v1/internal/exec",
		Token:  tok.Token,
		State:  filepath.Join(t.TempDir(), "state"),
		Roots:  []string{t.TempDir()},
		Shell:  false,
		CU:     true,
		CUHost: cuh,
		Logf:   t.Logf,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = exe.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; exe.Close() })

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mc := hub.Machine(tok.App.ID); mc != nil && mc.Has(wire.CapCU) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	mc := hub.Machine(tok.App.ID)
	if mc == nil || !mc.Has(wire.CapCU) {
		t.Fatal("CapCU executor did not connect")
	}

	key := cuRemoteRelayKey{compID: tok.App.ID, byKey: "u1", tier: "high"}
	relay, fastSub := provider.s.cu.live.subscribeRemoteRelay(key, mc, &api.CUBy{Name: "u1"})
	defer relay.detach(fastSub)
	_, slowSub := provider.s.cu.live.subscribeRemoteRelay(key, mc, &api.CUBy{Name: "u1"})
	defer relay.detach(slowSub)

	select {
	case <-relay.hub.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("remote relay did not open")
	}
	if relay.hub.errStatus != 0 {
		t.Fatalf("remote relay open failed: status=%d msg=%s", relay.hub.errStatus, relay.hub.errMsg)
	}

	var fastMu, slowMu sync.Mutex
	var fastPkts, slowPkts [][]byte
	writerDone := make(chan struct{})
	defer close(writerDone)
	go func() {
		for {
			select {
			case <-writerDone:
				return
			case <-fastSub.notify:
				for _, w := range drainRelaySub(fastSub) {
					fastMu.Lock()
					fastPkts = append(fastPkts, w)
					fastMu.Unlock()
					fastSub.reportWrite(2*time.Millisecond, len(w))
				}
			}
		}
	}()
	go func() {
		for {
			select {
			case <-writerDone:
				return
			case <-slowSub.notify:
				for _, w := range drainRelaySub(slowSub) {
					slowMu.Lock()
					slowPkts = append(slowPkts, w)
					slowMu.Unlock()
					// Simulate ~1 Mbit/s link write delay.
					if len(w) >= 12*1024 {
						delay := max(180*time.Millisecond, time.Duration(len(w))*time.Second/(125*1024))
						time.Sleep(min(delay, 320*time.Millisecond))
						slowSub.reportWrite(delay, len(w))
					}
				}
			}
		}
	}()

	// Wait for initial full frame.
	waitFrames := func(mu *sync.Mutex, pkts *[][]byte, want int) {
		t.Helper()
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			mu.Lock()
			n := len(*pkts)
			mu.Unlock()
			if n >= want {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %d packets", want)
	}
	waitFrames(&fastMu, &fastPkts, 1)
	waitFrames(&slowMu, &slowPkts, 1)

	// Rapidly paint 30 distinct non-overlapping tiles across the 1280x800 canvas.
	tileRect := func(i int) image.Rectangle {
		col := i % 6
		row := i / 6
		x0 := 64 + col*192
		y0 := 64 + row*140
		return image.Rect(x0, y0, x0+96, y0+64)
	}
	colors := make([]color.RGBA, 30)
	for i := range 30 {
		c := color.RGBA{uint8(240 - i*7), uint8((30 + i*41) % 245), uint8((50 + i*67) % 245), 255}
		colors[i] = c
		scr.setPatch(tileRect(i), c)
		cuh.NotifyProducers()
		time.Sleep(35 * time.Millisecond)
	}

	// Snapshot ground truth and wait until fast viewer receives all 30 mutated tiles.
	scr.mu.Lock()
	truth := image.NewRGBA(scr.img.Bounds())
	copy(truth.Pix, scr.img.Pix)
	scr.mu.Unlock()

	wantLast := colors[29]
	lastR := tileRect(29)
	dl := time.Now().Add(6 * time.Second)
	for time.Now().Before(dl) {
		fastMu.Lock()
		fCopy := append([][]byte(nil), fastPkts...)
		fastMu.Unlock()
		fc := paintWirePackets(t, nil, fCopy)
		got := fc.RGBAAt(lastR.Min.X+lastR.Dx()/2, lastR.Min.Y+lastR.Dy()/2)
		if absDiff(got.R, wantLast.R) <= 24 && absDiff(got.G, wantLast.G) <= 24 && absDiff(got.B, wantLast.B) <= 24 {
			break
		}
		cuh.NotifyProducers()
		time.Sleep(40 * time.Millisecond)
	}

	// Wait for the slow writer to drain queued frames and finish any simulated write delay,
	// then run idle recovery if it ended in low-Q mode.
	var recovered []byte
	dl = time.Now().Add(6 * time.Second)
	for time.Now().Before(dl) {
		if wireBytes, ok := relay.hub.tryRecover(slowSub); ok {
			recovered = wireBytes
			break
		}
		slowSub.mu.Lock()
		qlen := len(slowSub.queue)
		shownLow := slowSub.pace.ShownLowQ
		slowSub.mu.Unlock()
		if !shownLow && qlen == 0 {
			time.Sleep(350 * time.Millisecond)
			if wireBytes, ok := relay.hub.tryRecover(slowSub); ok {
				recovered = wireBytes
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	slowMu.Lock()
	allSlow := append([][]byte(nil), slowPkts...)
	slowMu.Unlock()
	if len(recovered) > 0 {
		allSlow = append(allSlow, recovered)
	}
	if len(allSlow) == 0 {
		t.Fatal("slow viewer received 0 packets")
	}
	gotCanvas := paintWirePackets(t, nil, allSlow)

	// Verify zero stale tiles: every single one of the 30 mutated tiles matches ground truth.
	for i := range 30 {
		r := tileRect(i)
		var sr, sg, sb, cnt int
		for y := r.Min.Y + 8; y < r.Max.Y-8; y += 4 {
			for x := r.Min.X + 8; x < r.Max.X-8; x += 4 {
				c := gotCanvas.RGBAAt(x, y)
				sr += int(c.R)
				sg += int(c.G)
				sb += int(c.B)
				cnt++
			}
		}
		avgR, avgG, avgB := uint8(sr/cnt), uint8(sg/cnt), uint8(sb/cnt)
		want := colors[i]
		if absDiff(avgR, want.R) > 18 || absDiff(avgG, want.G) > 18 || absDiff(avgB, want.B) > 18 {
			t.Fatalf("stale or wrong tile %d on Lite Bash slow viewer: got=(%d,%d,%d) want=(%d,%d,%d)", i, avgR, avgG, avgB, want.R, want.G, want.B)
		}
	}

	// Verify overall pixel-level PSNR against a direct single JPEG Q72 encode of ground truth,
	// and check every 32x32 tile across the full canvas for stale un-updated blocks.
	var refBuf bytes.Buffer
	if err := jpeg.Encode(&refBuf, truth, &jpeg.Options{Quality: 72}); err != nil {
		t.Fatal(err)
	}
	refImg, err := jpeg.Decode(bytes.NewReader(refBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	calcPSNR := func(a, c image.Image) float64 {
		b := a.Bounds()
		var se float64
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				ar, ag, ab, _ := a.At(x, y).RGBA()
				cr, cg, cb, _ := c.At(x, y).RGBA()
				dr := float64(ar>>8) - float64(cr>>8)
				dg := float64(ag>>8) - float64(cg>>8)
				db := float64(ab>>8) - float64(cb>>8)
				se += dr*dr + dg*dg + db*db
			}
		}
		mse := se / float64(b.Dx()*b.Dy()*3)
		if mse == 0 {
			return 99.0
		}
		return 10 * math.Log10(255*255/mse)
	}
	gotPSNR := calcPSNR(truth, gotCanvas)
	refPSNR := calcPSNR(truth, refImg)
	refCmpPSNR := calcPSNR(refImg, gotCanvas)
	t.Logf("Lite Bash slow viewer packets=%d recovered=%dB gotPSNR=%.2fdB refQ72PSNR=%.2fdB gotVsRefQ72=%.2fdB", len(slowPkts), len(recovered), gotPSNR, refPSNR, refCmpPSNR)
	if gotPSNR < refPSNR-1.5 {
		t.Fatalf("Lite Bash slow viewer PSNR %.2f dB worse than ref Q72 %.2f dB (vs ref=%.2f dB)", gotPSNR, refPSNR, refCmpPSNR)
	}
	b := truth.Bounds()
	for ty := b.Min.Y; ty < b.Max.Y; ty += 32 {
		for tx := b.Min.X; tx < b.Max.X; tx += 32 {
			var sr, sg, sb, tr, tg, tb, cnt int
			for y := ty; y < min(ty+32, b.Max.Y); y += 2 {
				for x := tx; x < min(tx+32, b.Max.X); x += 2 {
					a := gotCanvas.RGBAAt(x, y)
					rr, rg, rb, _ := refImg.At(x, y).RGBA()
					sr += int(a.R)
					sg += int(a.G)
					sb += int(a.B)
					tr += int(rr >> 8)
					tg += int(rg >> 8)
					tb += int(rb >> 8)
					cnt++
				}
			}
			if absDiff(uint8(sr/cnt), uint8(tr/cnt)) > 16 || absDiff(uint8(sg/cnt), uint8(tg/cnt)) > 16 || absDiff(uint8(sb/cnt), uint8(tb/cnt)) > 16 {
				t.Fatalf("stale 32x32 block at (%d,%d): gotAvg=(%d,%d,%d) refAvg=(%d,%d,%d)", tx, ty, sr/cnt, sg/cnt, sb/cnt, tr/cnt, tg/cnt, tb/cnt)
			}
		}
	}

	fastSub.mu.Lock()
	fTier, fLow := fastSub.pace.QualityTier, fastSub.pace.ShownLowQ
	fastSub.mu.Unlock()
	if fTier != 0 || fLow {
		t.Fatalf("fast viewer affected by slow viewer on Lite Bash: tier=%d shownLow=%v", fTier, fLow)
	}

	relay.detach(slowSub)
	relay.detach(fastSub)
	dl = time.Now().Add(2 * time.Second)
	for time.Now().Before(dl) && (provider.s.cu.live.remoteRelayCount() > 0 || cuh.ProducerCount() > 0) {
		time.Sleep(20 * time.Millisecond)
	}
	if rc, pc := provider.s.cu.live.remoteRelayCount(), cuh.ProducerCount(); rc != 0 || pc != 0 {
		t.Fatalf("teardown leaked streams: remoteRelays=%d producers=%d", rc, pc)
	}
}

func TestCURelayActiveWriteAndLowat(t *testing.T) {
	hub := newCUFrameHub(func() {})
	sub := newCURelaySub()
	if !hub.attach(sub) {
		t.Fatal("attach failed")
	}
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	paintTestFrame(img, 0)
	full := encodeTestWire(t, 1, img, img.Bounds(), "full", 72)
	hub.broadcast(full)
	_ = drainRelaySub(sub)

	sub.mu.Lock()
	sub.pace.WriteStart = time.Now().Add(-360 * time.Millisecond)
	sub.pace.ShownLowQ = true
	sub.pace.LastCongested = time.Now().Add(-600 * time.Millisecond)
	sub.mu.Unlock()

	if _, ok := hub.tryRecover(sub); ok {
		t.Fatal("tryRecover fired while write was still active")
	}
	_, qTier, _, _ := sub.state(time.Now())
	if qTier != 2 {
		t.Fatalf("expected active slow write to escalate qualityTier to 2, got %d", qTier)
	}
	sub.replaceFull(full.wire, 0)
	sub.mu.Lock()
	keptTier := sub.pace.QualityTier
	sub.mu.Unlock()
	if keptTier != 2 {
		t.Fatalf("replaceFull(0) wiped active qualityTier: got %d, want 2", keptTier)
	}
	sub.endWrite(0)
}

func TestCURelayLateJoinNoLostPatchDeterministic(t *testing.T) {
	hub := newCUFrameHub(func() {})
	const w, h = 640, 400
	base := image.NewRGBA(image.Rect(0, 0, w, h))
	blue := color.RGBA{R: 16, G: 64, B: 200, A: 255}
	green := color.RGBA{R: 20, G: 220, B: 40, A: 255}
	draw.Draw(base, base.Bounds(), &image.Uniform{C: blue}, image.Point{}, draw.Src)
	hub.broadcast(encodeTestWire(t, 1, base, base.Bounds(), "full", 72))

	// Trigger compaction (>32 deltas) so late join replays from the canvas snapshot.
	seq := int64(2)
	red := color.RGBA{R: 220, G: 40, B: 30, A: 255}
	for i := 0; i < 35; i++ {
		x0 := (i * 16) % (w - 16)
		y0 := ((i * 16) / (w - 16)) * 16
		rect := image.Rect(x0, y0, x0+16, y0+16)
		draw.Draw(base, rect, &image.Uniform{C: red}, image.Point{}, draw.Src)
		hub.broadcast(encodeTestWire(t, seq, base, rect, "patch", 72))
		seq++
	}

	greenRect := image.Rect(200, 120, 264, 184)
	draw.Draw(base, greenRect, &image.Uniform{C: green}, image.Point{}, draw.Src)
	greenPatch := encodeTestWire(t, seq, base, greenRect, "patch", 72)

	patchDone := make(chan struct{})
	var unlockedBeforeSeed atomic.Bool
	hub.onReplayBuilt = func() {
		if hub.mu.TryLock() {
			hub.mu.Unlock()
			unlockedBeforeSeed.Store(true)
		}
		go func() {
			hub.broadcast(greenPatch)
			close(patchDone)
		}()
	}

	sub := newCURelaySub()
	if !hub.attach(sub) {
		t.Fatal("attach failed")
	}
	<-patchDone
	if unlockedBeforeSeed.Load() {
		t.Fatal("hub.mu was released before seedInitial finished")
	}

	pkts := drainRelaySub(sub)
	if len(pkts) == 0 {
		t.Fatal("late joiner received no packets")
	}
	canvas := paintWirePackets(t, nil, pkts)
	cb := canvas.RGBAAt(500, 320)
	if cb.B < 150 || cb.G > 100 || cb.R > 100 {
		t.Fatalf("missing blue base frame at (500,320): %+v", cb)
	}
	cr := canvas.RGBAAt(8, 8)
	if cr.R < 150 || cr.G > 100 || cr.B > 100 {
		t.Fatalf("missing compacted red patch at (8,8): %+v", cr)
	}
	cg := canvas.RGBAAt(232, 152)
	if cg.G < 150 || cg.R > 100 || cg.B > 100 {
		t.Fatalf("lost concurrent green patch at (232,152): %+v", cg)
	}
}

func TestCUStreamAckEndpointAndHeaders(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{40, 90, 180, 255}}, image.Point{}, draw.Src)
	scr := &liveTestScreen{img: img}
	srv := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})

	openHdr := func(tier string) (string, func()) {
		ctx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(ctx, "GET", srv.base+"/v1/internal/cu/stream?tier="+tier, nil)
		resp, err := srv.web.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		id := resp.Header.Get(cuStreamIDHeader)
		return id, func() { cancel(); _ = resp.Body.Close() }
	}

	highID, closeHigh := openHdr("high")
	defer closeHigh()
	if !strings.HasPrefix(highID, "cus_") || len(highID) < 36 {
		t.Fatalf("expected 128-bit X-Iridium-Stream on high tier, got %q", highID)
	}
	largeID, closeLarge := openHdr("large")
	defer closeLarge()
	if !strings.HasPrefix(largeID, "cus_") || len(largeID) < 36 {
		t.Fatalf("expected 128-bit X-Iridium-Stream on large tier, got %q", largeID)
	}
	miniID, closeMini := openHdr("mini")
	defer closeMini()
	if miniID != "" {
		t.Fatalf("expected no X-Iridium-Stream on mini tier, got %q", miniID)
	}

	srv.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: highID, Bytes: 0}, nil)
	srv.want(http.StatusNotFound, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: "cus_missing", Bytes: 0}, nil)
	srv.want(http.StatusNotFound, "socket", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: highID, Bytes: 0}, nil)
	srv.want(http.StatusBadRequest, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: highID, Bytes: -5}, nil)

	closeHigh()
	dl := time.Now().Add(2 * time.Second)
	for time.Now().Before(dl) {
		if code := srv.do("web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: highID, Bytes: 0}, nil); code == http.StatusNotFound {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("closed stream ID remained registered past 2s")
}

func TestCUStreamFlowRTTDeductionCongestionAndFallback(t *testing.T) {
	t0 := time.Now()
	f := newCUStreamFlow("owner")
	f.markHeadersSent(t0)

	// Zero acks received: always fall back to write timing.
	if active, hold, tier, rec := f.eval(t0.Add(500*time.Millisecond), true, false, false, 0); active || hold || tier != 0 || rec {
		t.Fatalf("no-ack mode should not activate/hold/degrade: active=%v hold=%v tier=%d rec=%v", active, hold, tier, rec)
	}

	// Immediate bytes:0 probe records clean 200ms propagation minRTT.
	f.onAck(0, t0.Add(200*time.Millisecond))
	if f.minRTT != 200*time.Millisecond {
		t.Fatalf("minRTT = %v, want 200ms", f.minRTT)
	}

	// Small typing patches (4 KB) at 200ms RTT stay tier=0 with zero holds and low byte volume never degrades.
	for i := range 20 {
		sentAt := t0.Add(time.Duration(200+i*100) * time.Millisecond)
		f.recordSent(4*1024, true, sentAt)
		if active, hold, tier, _ := f.eval(sentAt, true, false, true, 4*1024); !active || hold || tier != 0 {
			t.Fatalf("typing patch %d degraded/held: active=%v hold=%v tier=%d", i, active, hold, tier)
		}
		f.onAck(int64(i+1)*4*1024, sentAt.Add(380*time.Millisecond))
	}

	// Static idle of 4s or 10s with zero unacked frames must NEVER trigger dropout fallback or reset win/tier.
	if active, hold, tier, _ := f.eval(t0.Add(15*time.Second), true, false, false, 0); !active || hold || tier != 0 {
		t.Fatalf("static idle dropped ack mode: active=%v hold=%v tier=%d", active, hold, tier)
	}

	// Window holds when unackedFrameBytes + nextPendingBytes > win, and grows only after holding.
	fWin := newCUStreamFlow("owner")
	fWin.markHeadersSent(t0)
	fWin.onAck(0, t0.Add(100*time.Millisecond))
	fWin.recordSent(120*1024, true, t0.Add(100*time.Millisecond))
	if active, hold, tier, _ := fWin.eval(t0.Add(150*time.Millisecond), true, false, true, 120*1024); !active || !hold || tier != 0 {
		t.Fatalf("expected window hold at 120+120>160KB, got active=%v hold=%v tier=%d", active, hold, tier)
	}
	fWin.onAck(120*1024, t0.Add(220*time.Millisecond))
	fWin.mu.Lock()
	grownWin := fWin.win
	fWin.mu.Unlock()
	if grownWin <= cuAckInitWin {
		t.Fatalf("window did not grow after on-time ack following hold: win=%d", grownWin)
	}

	// Single transient stall with 2 pre-stall frames in flight: overdue eval holds without dropping quality,
	// both pre-stall late acks count as one stall, and an on-time post-stall frame clears lateMark.
	fStall := newCUStreamFlow("owner")
	fStall.markHeadersSent(t0)
	fStall.onAck(0, t0.Add(5*time.Millisecond))
	fStall.recordSent(40*1024, true, t0.Add(10*time.Millisecond))
	fStall.recordSent(40*1024, true, t0.Add(115*time.Millisecond))
	if active, hold, tier, _ := fStall.eval(t0.Add(400*time.Millisecond), true, false, true, 40*1024); !active || !hold || tier != 0 {
		t.Fatalf("overdue hold should keep tier=0, got active=%v hold=%v tier=%d", active, hold, tier)
	}
	fStall.onAck(40*1024, t0.Add(650*time.Millisecond)) // pre-watermark frame 1 late
	fStall.onAck(80*1024, t0.Add(750*time.Millisecond)) // pre-watermark frame 2 late
	fStall.mu.Lock()
	stallTier, stallWin, stallMark := fStall.tier, fStall.win, fStall.lateMark
	fStall.mu.Unlock()
	if stallTier != 0 || stallWin != cuAckInitWin || stallMark != 80*1024 {
		t.Fatalf("single transient stall degraded: tier=%d win=%d mark=%d", stallTier, stallWin, stallMark)
	}
	fStall.recordSent(40*1024, true, t0.Add(760*time.Millisecond))
	fStall.onAck(120*1024, t0.Add(820*time.Millisecond)) // post-watermark frame on time clears mark
	fStall.mu.Lock()
	clearedMark := fStall.lateMark
	fStall.mu.Unlock()
	if clearedMark != 0 {
		t.Fatalf("on-time post-stall frame did not clear lateMark: got %d", clearedMark)
	}

	// Sustained slowness: first late ack sets lateMark without degrading; newly sent frames arriving late
	// halve win and step quality down (severe lateness jumps straight to tier=2).
	fSlow := newCUStreamFlow("owner")
	fSlow.markHeadersSent(t0)
	fSlow.onAck(0, t0.Add(200*time.Millisecond))
	fSlow.recordSent(90*1024, true, t0.Add(200*time.Millisecond))
	fSlow.onAck(90*1024, t0.Add(1050*time.Millisecond)) // took=850ms, over=450ms, limit=550ms -> on-time
	fSlow.recordSent(90*1024, true, t0.Add(1100*time.Millisecond))
	fSlow.onAck(180*1024, t0.Add(2100*time.Millisecond)) // first late: mark only
	fSlow.mu.Lock()
	t0s, w0s, m0s := fSlow.tier, fSlow.win, fSlow.lateMark
	fSlow.mu.Unlock()
	if t0s != 0 || w0s != cuAckInitWin || m0s != 180*1024 {
		t.Fatalf("first late ack should only mark stall: tier=%d win=%d mark=%d", t0s, w0s, m0s)
	}
	fSlow.recordSent(90*1024, true, t0.Add(2150*time.Millisecond))
	fSlow.onAck(270*1024, t0.Add(3150*time.Millisecond)) // second late (fresh frame) -> tier=1, win halved
	fSlow.mu.Lock()
	t1, w1 := fSlow.tier, fSlow.win
	fSlow.mu.Unlock()
	if t1 != 1 || w1 != cuAckInitWin/2 {
		t.Fatalf("expected tier=1 and halved win on second late ack, got tier=%d win=%d", t1, w1)
	}
	fSlow.recordSent(90*1024, true, t0.Add(3200*time.Millisecond))
	fSlow.onAck(360*1024, t0.Add(4750*time.Millisecond)) // severe late (fresh frame) -> tier=2, win=minWin
	fSlow.mu.Lock()
	t2 := fSlow.tier
	fSlow.mu.Unlock()
	if t2 != 2 {
		t.Fatalf("expected tier=2 on severe fresh late ack, got %d", t2)
	}

	// Borderline on-time acks (over=480ms at 200ms RTT, limit=550ms) neither expand win
	// (requires over <= rtt+150ms = 350ms) nor clear lateMark (requires over*3 <= limit*2 = 1100ms).
	fEdge := newCUStreamFlow("owner")
	fEdge.markHeadersSent(t0)
	fEdge.onAck(0, t0.Add(200*time.Millisecond))
	fEdge.recordSent(90*1024, true, t0.Add(200*time.Millisecond))
	if _, hold, _, _ := fEdge.eval(t0.Add(220*time.Millisecond), true, false, true, 90*1024); !hold {
		t.Fatal("expected hold at 90+90>160KB")
	}
	fEdge.onAck(90*1024, t0.Add(1080*time.Millisecond)) // took=880ms, over=480ms
	fEdge.mu.Lock()
	edgeWin1 := fEdge.win
	fEdge.mu.Unlock()
	if edgeWin1 != cuAckInitWin {
		t.Fatalf("borderline over=480ms expanded win: got=%d want=%d", edgeWin1, cuAckInitWin)
	}
	fEdge.recordSent(90*1024, true, t0.Add(1100*time.Millisecond))
	fEdge.onAck(180*1024, t0.Add(2100*time.Millisecond)) // took=1000ms, over=600ms > 550ms -> mark only
	fEdge.recordSent(90*1024, true, t0.Add(2120*time.Millisecond))
	fEdge.onAck(270*1024, t0.Add(3000*time.Millisecond)) // took=880ms, over=480ms (borderline) -> mark stays armed
	fEdge.mu.Lock()
	edgeMark := fEdge.lateMark
	fEdge.mu.Unlock()
	if edgeMark == 0 {
		t.Fatal("borderline over=480ms cleared lateMark prematurely")
	}
	fEdge.recordSent(90*1024, true, t0.Add(3020*time.Millisecond))
	fEdge.onAck(360*1024, t0.Add(4000*time.Millisecond)) // took=980ms, over=580ms > 550ms -> halve win, tier=1
	fEdge.mu.Lock()
	edgeTier, edgeWin2 := fEdge.tier, fEdge.win
	fEdge.mu.Unlock()
	if edgeTier != 1 || edgeWin2 != cuAckInitWin/2 {
		t.Fatalf("expected tier=1 and halved win after borderline ack + late ack, got tier=%d win=%d", edgeTier, edgeWin2)
	}

	// Mid-stream ack dropout with an unacked frame: measured from waitingSince (oldestFrameAt/lastAckAt).
	fDrop := newCUStreamFlow("owner")
	fDrop.markHeadersSent(t0)
	fDrop.onAck(0, t0.Add(200*time.Millisecond))
	fDrop.recordSent(90*1024, true, t0.Add(5000*time.Millisecond)) // after 4.8s static idle: still active!
	if active, hold, tier, _ := fDrop.eval(t0.Add(5100*time.Millisecond), true, false, true, 90*1024); !active || !hold || tier != 0 {
		t.Fatalf("frame sent after 4.8s idle should stay active in ack mode: active=%v hold=%v tier=%d", active, hold, tier)
	}
	// In-flight overdue past 3*rtt+350ms (950ms) holds at current tier=0 and records lateMark.
	if active, hold, tier, _ := fDrop.eval(t0.Add(6000*time.Millisecond), true, false, true, 90*1024); !active || !hold || tier != 0 {
		t.Fatalf("expected overdue tier=0 hold at +1.0s, got active=%v hold=%v tier=%d", active, hold, tier)
	}
	// Past maxHold (1.1s) releases 1 Q26 frame so stream never freezes.
	if active, hold, tier, _ := fDrop.eval(t0.Add(6200*time.Millisecond), true, true, true, 90*1024); !active || hold || tier != 2 {
		t.Fatalf("expected maxHold Q26 release at +1.2s, got active=%v hold=%v tier=%d", active, hold, tier)
	}
	// Past dropoutDur (4s) falls back cleanly to write timing.
	if active, hold, tier, _ := fDrop.eval(t0.Add(9100*time.Millisecond), true, true, true, 90*1024); active || hold || tier != 0 {
		t.Fatalf("expected dropout fallback at +4.1s, got active=%v hold=%v tier=%d", active, hold, tier)
	}

	// Initial 1s ack-discovery window and active ack mode suppress ViewerPace write-timing & overwrites.
	var pace cuhost.ViewerPace
	pace.SetAckExpectedLocked(t0.Add(time.Second))
	pace.ReportWriteLocked(t0.Add(400*time.Millisecond), 450*time.Millisecond, 100*1024)
	pace.RecordOverwriteLocked(t0.Add(450*time.Millisecond), true, false)
	pace.RecordOverwriteLocked(t0.Add(500*time.Millisecond), true, false)
	if pace.QualityTier != 0 {
		t.Fatalf("1s ack-discovery window failed to suppress write timing/overwrite: tier=%d", pace.QualityTier)
	}
	pace.SetAckStateLocked(t0.Add(1200*time.Millisecond), true, 0, false)
	pace.ReportWriteLocked(t0.Add(1500*time.Millisecond), 500*time.Millisecond, 100*1024)
	if pace.QualityTier != 0 {
		t.Fatalf("active ack mode failed to suppress write timing: tier=%d", pace.QualityTier)
	}

	// Post-stop crisp Q72 recovery once unackedFrames==0, !hasPending, and idle >=350ms.
	fRec := newCUStreamFlow("owner")
	fRec.markHeadersSent(t0)
	fRec.onAck(0, t0.Add(200*time.Millisecond))
	fRec.recordSent(40*1024, true, t0.Add(200*time.Millisecond))
	fRec.onAck(40*1024, t0.Add(250*time.Millisecond))
	if _, _, _, rec := fRec.eval(t0.Add(700*time.Millisecond), true, true, true, 40*1024); rec {
		t.Fatal("unexpected crisp recovery while pending frames remain")
	}
	if _, _, _, rec := fRec.eval(t0.Add(700*time.Millisecond), true, true, false, 0); !rec {
		t.Fatal("expected crisp recovery once unackedFrames==0, !hasPending, and idle >=350ms")
	}

	// After >=1s static idle with no unacked frames, win resets down to cuAckInitWin (never raises a smaller win)
	// while keeping hasAck, tier, and minRTT intact.
	fWin.recordSent(120*1024, true, t0.Add(2200*time.Millisecond))
	fWin.mu.Lock()
	resetWin, resetActive, resetRTT := fWin.win, fWin.hasAck, fWin.minRTT
	fWin.mu.Unlock()
	if resetWin != cuAckInitWin || !resetActive || resetRTT != 100*time.Millisecond {
		t.Fatalf("idle window reset failed: win=%d want=%d active=%v rtt=%v", resetWin, cuAckInitWin, resetActive, resetRTT)
	}
	fSlow.recordSent(40*1024, true, t0.Add(6000*time.Millisecond))
	fSlow.mu.Lock()
	smallWin := fSlow.win
	fSlow.mu.Unlock()
	if smallWin != cuAckMinWin {
		t.Fatalf("idle reset raised smaller win: got=%d want=%d", smallWin, cuAckMinWin)
	}

	// Bogus future byte count (> totalSent) is ignored.
	fRec.onAck(99999999, t0.Add(800*time.Millisecond))
	fRec.mu.Lock()
	acked := fRec.ackedBytes
	fRec.mu.Unlock()
	if acked != 40*1024 {
		t.Fatalf("bogus future ack mutated ackedBytes to %d", acked)
	}
}

func drainRelaySub(sub *cuRelaySub) [][]byte {
	var out [][]byte
	for {
		raw, ok := sub.takeOne()
		if !ok {
			return out
		}
		out = append(out, raw)
	}
}

type gatedCURelayWriter struct {
	hdr     http.Header
	code    atomic.Int64
	chunks  chan []byte
	stream  chan string
	armNext atomic.Bool
	entered chan struct{}
	release chan struct{}
	done    <-chan struct{}
}

func newGatedCURelayWriter(done <-chan struct{}) *gatedCURelayWriter {
	return &gatedCURelayWriter{
		hdr:     make(http.Header),
		chunks:  make(chan []byte, 64),
		stream:  make(chan string, 1),
		entered: make(chan struct{}, 1),
		release: make(chan struct{}),
		done:    done,
	}
}

func (g *gatedCURelayWriter) Header() http.Header { return g.hdr }
func (g *gatedCURelayWriter) WriteHeader(code int) {
	g.code.Store(int64(code))
	if id := g.hdr.Get(cuStreamIDHeader); id != "" {
		select {
		case g.stream <- id:
		default:
		}
	}
}
func (g *gatedCURelayWriter) Flush() {}
func (g *gatedCURelayWriter) Write(p []byte) (int, error) {
	cp := make([]byte, len(p))
	copy(cp, p)
	select {
	case g.chunks <- cp:
	case <-g.done:
		return 0, context.Canceled
	}
	if g.armNext.CompareAndSwap(true, false) {
		select {
		case g.entered <- struct{}{}:
		default:
		}
		select {
		case <-g.release:
		case <-g.done:
			return 0, context.Canceled
		}
	}
	return len(p), nil
}

func TestCURelayAckHoldMidBatchPreservesTrailingPatches(t *testing.T) {
	const w, h = 1600, 1000
	srv := startWith(t, nil)
	hub := newCUFrameHub(func() {})
	hub.markReadyOK()
	sub := newCURelaySub()
	if !hub.attach(sub) {
		t.Fatal("attach failed")
	}
	defer hub.detach(sub)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := caller{Identity: gate.Identity{App: "test-app", Login: "test-user"}}
	req := httptest.NewRequest("GET", "/v1/internal/cu/stream?tier=high", nil).WithContext(context.WithValue(ctx, callerKey{}, c))
	gw := newGatedCURelayWriter(ctx.Done())

	streamDone := make(chan struct{})
	go func() {
		defer close(streamDone)
		srv.s.serveCUHubStream(gw, req, c, "high", hub, sub)
	}()
	defer func() {
		cancel()
		<-streamDone
	}()

	var streamID string
	select {
	case streamID = <-gw.stream:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for X-Iridium-Stream header")
	}

	postAck := func(n int64) {
		t.Helper()
		body, _ := json.Marshal(api.CUStreamAck{Stream: streamID, Bytes: n})
		ackReq := httptest.NewRequest("POST", "/v1/internal/cu/stream/ack", bytes.NewReader(body))
		ackReq = ackReq.WithContext(context.WithValue(ackReq.Context(), callerKey{}, c))
		rr := httptest.NewRecorder()
		srv.s.cuStreamAck(rr, ackReq)
		if rr.Code != http.StatusNoContent {
			t.Fatalf("ack(%d) status = %d, want 204", n, rr.Code)
		}
	}

	base := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(base, base.Bounds(), &image.Uniform{C: color.RGBA{20, 40, 80, 255}}, image.Point{}, draw.Src)
	baseFull := encodeTestWire(t, 1, base, base.Bounds(), "full", 72)
	hub.broadcast(baseFull)

	var totalBytes int64
	readChunk := func(timeout time.Duration) ([]byte, api.CUStreamHeader) {
		t.Helper()
		dl := time.NewTimer(timeout)
		defer dl.Stop()
		for {
			select {
			case raw := <-gw.chunks:
				totalBytes += int64(len(raw))
				hdr, _, err := parseCUPacket(raw)
				if err != nil {
					t.Fatalf("parse packet: %v", err)
				}
				if hdr.Kind == "keepalive" {
					continue
				}
				return raw, hdr
			case <-dl.C:
				t.Fatalf("timed out waiting for stream packet after %v", timeout)
			}
		}
	}

	baseRaw, baseHdr := readChunk(3 * time.Second)
	if baseHdr.Kind != "full" {
		t.Fatalf("expected initial full frame, got %q", baseHdr.Kind)
	}
	// Activate byte-ack mode with clean 160 KB window and 0 unacked bytes.
	postAck(totalBytes)

	// Build 5 non-overlapping high-entropy patches staying within cuRelayFastQueueMax (1 in Write + 4 queued).
	// patch[0] (~90 KB) + patch[1] (~45 KB) <= 160 KB < patch[0]+patch[1]+patch[2] (~180 KB),
	// so the real serveCUHubStream flushPending loop holds mid-batch leaving patches 2..4 queued.
	rng := rand.New(rand.NewSource(42))
	makeNoisyPatch := func(r image.Rectangle, swatch color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255})
			}
		}
		cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
		draw.Draw(img, image.Rect(cx-16, cy-16, cx+16, cy+16), &image.Uniform{C: swatch}, image.Point{}, draw.Src)
		return img
	}
	rects := [5]image.Rectangle{
		image.Rect(0, 0, 448, 360),
		image.Rect(480, 0, 768, 288),
		image.Rect(800, 0, 1088, 288),
		image.Rect(1120, 0, 1408, 288),
		image.Rect(480, 320, 768, 608),
	}
	colors := [5]color.RGBA{
		{235, 45, 45, 255},
		{40, 215, 70, 255},
		{45, 110, 245, 255},
		{240, 200, 30, 255},
		{215, 55, 220, 255},
	}
	var patches [5]cuRelayPacket
	for i := range 5 {
		img := makeNoisyPatch(rects[i], colors[i])
		patches[i] = encodeTestWire(t, int64(2+i), img, rects[i], "patch", 72)
	}
	firstTwo := len(patches[0].wire) + len(patches[1].wire)
	firstThree := firstTwo + len(patches[2].wire)
	if firstTwo > cuAckInitWin || firstThree <= cuAckInitWin {
		t.Fatalf("patch sizes did not split 160KB window mid-batch: p0=%d p1=%d p2=%d firstTwo=%d firstThree=%d",
			len(patches[0].wire), len(patches[1].wire), len(patches[2].wire), firstTwo, firstThree)
	}

	// Gate patch[0] inside w.Write so patches 1..4 accumulate together in sub.queue.
	gw.armNext.Store(true)
	hub.broadcast(patches[0])
	select {
	case <-gw.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for patch[0] to enter Write")
	}
	for i := 1; i < 5; i++ {
		hub.broadcast(patches[i])
	}
	sub.mu.Lock()
	queued := len(sub.queue)
	sub.mu.Unlock()
	if queued != 4 {
		t.Fatalf("expected 4 trailing patches queued during gated write, got %d (decode=%d)", queued, hub.buf.decodeCount.Load())
	}
	close(gw.release)

	// Drain all 5 patches by acknowledging each received batch via the real cuStreamAck handler;
	// zero further packets are broadcast upstream.
	received := [][]byte{baseRaw}
	gotPatches := 0
	dl := time.NewTimer(2 * time.Second)
	defer dl.Stop()
	for gotPatches < 5 {
		select {
		case raw := <-gw.chunks:
			totalBytes += int64(len(raw))
			hdr, _, err := parseCUPacket(raw)
			if err != nil {
				t.Fatalf("parse packet: %v", err)
			}
			if hdr.Kind == "keepalive" {
				continue
			}
			received = append(received, raw)
			if hdr.Kind == "patch" {
				gotPatches++
			} else if hdr.Kind == "full" {
				gotPatches = 5
			}
			postAck(totalBytes)
		case <-dl.C:
			t.Fatalf("only received %d/5 patches after mid-batch hold (trailing patches dropped)", gotPatches)
		}
	}

	canvas := paintWirePackets(t, nil, received)
	for i := range 5 {
		cx, cy := (rects[i].Min.X+rects[i].Max.X)/2, (rects[i].Min.Y+rects[i].Max.Y)/2
		got := canvas.RGBAAt(cx, cy)
		want := colors[i]
		abs := func(a, b uint8) int {
			if a > b {
				return int(a - b)
			}
			return int(b - a)
		}
		if abs(got.R, want.R) > 12 || abs(got.G, want.G) > 12 || abs(got.B, want.B) > 12 {
			t.Fatalf("patch %d lost or mismatched: got %+v want %+v", i, got, want)
		}
	}
}
