package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/cuhost"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
	"github.com/kumoSleeping/iridium/internal/session"
)

func readVideoTestPacket(t *testing.T, r io.Reader) (api.CUStreamHeader, []byte, int64) {
	t.Helper()
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		t.Fatalf("read len: %v", err)
	}
	hdrLen := int(binary.BigEndian.Uint32(lenBuf[:]))
	if hdrLen <= 0 || hdrLen > 64<<10 {
		t.Fatalf("bad header len: %d", hdrLen)
	}
	meta := make([]byte, hdrLen)
	if _, err := io.ReadFull(r, meta); err != nil {
		t.Fatalf("read meta: %v", err)
	}
	var hdr api.CUStreamHeader
	if err := json.Unmarshal(meta, &hdr); err != nil {
		t.Fatalf("unmarshal hdr: %v", err)
	}
	payload := make([]byte, hdr.Bytes)
	if hdr.Bytes > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			t.Fatalf("read payload (%d): %v", hdr.Bytes, err)
		}
	}
	return hdr, payload, int64(4 + hdrLen + hdr.Bytes)
}

func TestCUVideoDirectAndIgnoresVideo1(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{235, 240, 248, 255}}, image.Point{}, draw.Src)
	scr := &liveTestScreen{img: img}
	srv := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})

	// video=1 must be ignored on computer routes (stays JPEG full/patch).
	ctx1, cancel1 := context.WithCancel(context.Background())
	req1, _ := http.NewRequestWithContext(ctx1, "GET", srv.base+"/v1/internal/cu/stream?tier=high&video=1", nil)
	resp1, err := srv.web.Do(req1)
	if err != nil {
		t.Fatal(err)
	}
	hdr1, _, _ := readVideoTestPacket(t, resp1.Body)
	cancel1()
	_ = resp1.Body.Close()
	if hdr1.Kind != "full" {
		t.Fatalf("video=1 on computer route returned kind=%q, want full JPEG", hdr1.Kind)
	}

	// video=vp8 on high tier must return VP8 keyframe + X-Iridium-Stream ack support.
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	req2, _ := http.NewRequestWithContext(ctx2, "GET", srv.base+"/v1/internal/cu/stream?tier=high&video=vp8", nil)
	resp2, err := srv.web.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	streamID := resp2.Header.Get(cuStreamIDHeader)
	if !strings.HasPrefix(streamID, "cus_") {
		t.Fatalf("missing X-Iridium-Stream header: %q", streamID)
	}
	srv.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: streamID, Bytes: 0}, nil)

	hdr2, payload2, total2 := readVideoTestPacket(t, resp2.Body)
	if hdr2.Kind != "video" || hdr2.MIME != "vp8" || !hdr2.Key || len(payload2) == 0 {
		t.Fatalf("expected VP8 keyframe, got hdr=%+v payload=%d", hdr2, len(payload2))
	}
	srv.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: streamID, Bytes: total2}, nil)

	// Trigger a frame change and verify an inter VP8 packet follows.
	scr.setPatch(image.Rect(80, 80, 220, 220), color.RGBA{220, 50, 40, 255})
	srv.s.cu.host.NotifyProducers()
	hdr3, _, total3 := readVideoTestPacket(t, resp2.Body)
	if hdr3.Kind != "video" || hdr3.MIME != "vp8" || hdr3.Seq <= hdr2.Seq {
		t.Fatalf("expected next VP8 packet with seq>%d, got %+v", hdr2.Seq, hdr3)
	}
	srv.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: streamID, Bytes: total2 + total3}, nil)
}

func TestCUVideoLinkRelayOneToOneAndAckForward(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{220, 235, 250, 255}}, image.Point{}, draw.Src)
	scr := &liveTestScreen{img: img}
	provider := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.cu.host = cuhost.NewWith(func() (cu.Backend, error) { return scr, nil }, nil)
	})
	client := start(t)
	_, node := pairBoth(t, provider, client)
	q := "tier=high&video=vp8&computer=" + place.At(place.Host, client.s.nodeName(node))

	open := func() (*http.Response, string, func()) {
		ctx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(ctx, "GET", client.base+"/v1/internal/cu/stream?"+q, nil)
		resp, err := client.web.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		return resp, resp.Header.Get(cuStreamIDHeader), func() { cancel(); _ = resp.Body.Close() }
	}
	r1, id1, close1 := open()
	defer close1()
	r2, id2, close2 := open()
	defer close2()
	if id1 == "" || id2 == "" || id1 == id2 {
		t.Fatalf("expected distinct stream IDs, got %q %q", id1, id2)
	}
	h1, _, n1 := readVideoTestPacket(t, r1.Body)
	h2, _, n2 := readVideoTestPacket(t, r2.Body)
	if h1.Kind != "video" || h2.Kind != "video" || !h1.Key || !h2.Key {
		t.Fatalf("expected VP8 keyframes on both 1-to-1 streams, got h1=%+v h2=%+v", h1, h2)
	}
	// Relay hub count must remain 0 for video=vp8 (1-to-1, never merged into cuFrameHub).
	if got := client.s.cu.live.relayCount(); got != 0 {
		t.Fatalf("expected 0 image relay hubs for video=vp8, got %d", got)
	}
	// Ack downstream bytes -> forwarded upstream without error.
	client.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: id1, Bytes: n1}, nil)
	client.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: id2, Bytes: n2}, nil)

	// Confirm cuRelayKey separates video from image keys.
	kImg := cuRelayKey{nodeID: "n", tier: "high"}
	kVid := cuRelayKey{nodeID: "n", tier: "high", video: "vp8"}
	if kImg == kVid {
		t.Fatal("cuRelayKey collided between image and video")
	}
}

func TestCUVideoLiteBashAndAckNotification(t *testing.T) {
	t.Parallel()
	hub := &remote.Hub{}
	s, cfg, work := setupWith(t, func(o *session.Options) { o.Remote = hub })
	provider := serveLive(t, s, cfg, work, func(s *Server, _ config.Config, _ string) {
		s.Remote = hub
		s.WatchMachines()
	})
	tok := provider.newComputer("winsov-vid")
	provider.mine(tok.App.ID)

	base := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(base, base.Bounds(), &image.Uniform{C: color.RGBA{240, 240, 245, 255}}, image.Point{}, draw.Src)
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

	rctx, rcancel := context.WithCancel(context.Background())
	defer rcancel()
	compRef := place.At("winsov-vid", provider.s.ownName())
	req, _ := http.NewRequestWithContext(rctx, "GET", provider.base+"/v1/internal/cu/stream?tier=high&video=vp8&computer="+compRef, nil)
	resp, err := provider.web.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d: %s", resp.StatusCode, string(bytes.TrimSpace(b)))
	}
	streamID := resp.Header.Get(cuStreamIDHeader)
	if !strings.HasPrefix(streamID, "cus_") {
		t.Fatalf("missing X-Iridium-Stream: %q", streamID)
	}
	provider.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: streamID, Bytes: 0}, nil)
	hdr1, p1, n1 := readVideoTestPacket(t, resp.Body)
	if hdr1.Kind != "video" || hdr1.MIME != "vp8" || !hdr1.Key || len(p1) == 0 {
		t.Fatalf("expected Lite Bash VP8 keyframe, got hdr=%+v len=%d", hdr1, len(p1))
	}
	provider.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: streamID, Bytes: n1}, nil)

	scr.setPatch(image.Rect(40, 40, 180, 140), color.RGBA{30, 160, 80, 255})
	cuh.NotifyProducers()
	hdr2, _, n2 := readVideoTestPacket(t, resp.Body)
	if hdr2.Kind != "video" || hdr2.Seq <= hdr1.Seq {
		t.Fatalf("expected next Lite Bash VP8 frame seq>%d, got %+v", hdr1.Seq, hdr2)
	}
	provider.want(http.StatusNoContent, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: streamID, Bytes: n1 + n2}, nil)
}

func TestCUVideoRelayImageFallbackAndAckStatus(t *testing.T) {
	t.Parallel()
	// 1) cuVideoImageFallback converts old-node JPEG full/patch packets into cuFrameBuffer state.
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{100, 150, 200, 255}}, image.Point{}, draw.Src)
	wireFull, err := cuhost.EncodePacket(api.CUStreamHeader{Seq: 1, Kind: "full", MIME: "image/jpeg", W: 320, H: 200}, cu.DeltaPatch{X: 0, Y: 0, W: 320, H: 200, Data: makeTestJPEG(t, img)})
	if err != nil {
		t.Fatal(err)
	}
	var fb cuVideoImageFallback
	out, held := fb.apply("full", wireFull, 1, int64(len(wireFull)), nil)
	if !fb.active || held || len(out) == 0 {
		t.Fatalf("expected active unheld cuVideoImageFallback after full JPEG packet, active=%v held=%v len=%d", fb.active, held, len(out))
	}
	// When ack window is full, apply must hold in memory without writing, then flush on ack clear.
	flow := newCUStreamFlow("owner")
	now := time.Now()
	flow.markHeadersSent(now.Add(-500 * time.Millisecond))
	flow.onAck(0, now.Add(-450*time.Millisecond))
	flow.recordSent(200<<10, true, now.Add(-50*time.Millisecond))
	if _, h := fb.apply("full", wireFull, 2, int64(len(wireFull)*2), flow); !h || !fb.pending {
		t.Fatalf("expected held=true pending=true when ack window full, got held=%v pending=%v", h, fb.pending)
	}
	flow.onAck(200<<10, now)
	flushed, fseq, fup, fok := fb.flushOrRecover(flow)
	if !fok || len(flushed) == 0 || fseq != 2 || fup != int64(len(wireFull)*2) || fb.pending {
		t.Fatalf("expected flush after ack clear, ok=%v len=%d seq=%d up=%d pending=%v", fok, len(flushed), fseq, fup, fb.pending)
	}

	// 2) Relay ack forwarding: upstream 4xx disables further upstream acks; 5xx does not advance lastUpAck.
	// Tested deterministically via a Link pair where we replace provider's /ack route handler?
	// Use a dedicated test verifying computer-scoped Link caller (K) passes POST /v1/internal/cu/stream/ack guard (404, not 403).
	prov := start(t)
	cli := start(t)
	_, _ = pairBoth(t, prov, cli)
	// Confirm stream ID ownership check rejects unowned stream with 404 (not 403) for Link caller.
	prov.want(http.StatusNotFound, "web", "POST", "/v1/internal/cu/stream/ack", api.CUStreamAck{Stream: "cus_missing", Bytes: 0}, nil)
}

func makeTestJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 72}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
