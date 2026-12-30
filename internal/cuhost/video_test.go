package cuhost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"sync"
	"testing"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/macright"
)

type videoMockBackend struct {
	mu    sync.Mutex
	img   *image.RGBA
	count int
}

func (m *videoMockBackend) Permissions() cu.Permissions {
	return cu.Permissions{ScreenRecording: true, Accessibility: true}
}
func (m *videoMockBackend) Displays() ([]cu.Display, error) {
	return []cu.Display{{Index: 0, ID: 1, Main: true, PixelW: 1280, PixelH: 800, LogicalW: 1280, LogicalH: 800, Scale: 1}}, nil
}
func (m *videoMockBackend) Capture(_ context.Context, _ cu.Display) (image.Image, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.count++
	return m.img, nil
}
func (m *videoMockBackend) Input(_ cu.Window, _ *cu.Cursor) (cu.Input, error) { return nil, nil }
func (m *videoMockBackend) Close() error                                      { return nil }

func makeTestFrame(w, h, shift int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{240, 242, 246, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(shift%200, 100, shift%200+160, 260), image.NewUniform(color.RGBA{40, 90, 200, 255}), image.Point{}, draw.Src)
	return img
}

func parseHeader(t *testing.T, wire []byte) api.CUStreamHeader {
	t.Helper()
	if len(wire) < 4 {
		t.Fatalf("wire too short: %d", len(wire))
	}
	n := binary.BigEndian.Uint32(wire[:4])
	var h api.CUStreamHeader
	if err := json.Unmarshal(wire[4:4+n], &h); err != nil {
		t.Fatalf("unmarshal hdr: %v", err)
	}
	return h
}

func TestVideoSubAckLateRuleAndSharedMonotonicSeq(t *testing.T) {
	v := newVideoSubState()
	t0 := time.Now()
	v.headersAt = t0
	// Base RTT ack (seq 0) establishes minRTT = 50ms.
	v.reportAckLocked(0, 50*time.Millisecond, t0.Add(50*time.Millisecond))
	if v.minRTT != 50*time.Millisecond {
		t.Fatalf("minRTT = %v, want 50ms", v.minRTT)
	}

	// Enqueue & pop 3 frames (seq 1..3), simulate 1 single late ack (over > limit=250ms).
	for seq := int64(1); seq <= 3; seq++ {
		p := &EncodedPacket{Seq: seq, Key: seq == 1, IsVideo: true, Wire: make([]byte, 20<<10)}
		if !v.enqueueLocked(p) {
			t.Fatalf("enqueue seq=%d failed", seq)
		}
		if got := v.popLocked(t0.Add(time.Duration(seq*60) * time.Millisecond)); got == nil {
			t.Fatalf("pop seq=%d nil", seq)
		}
	}
	// First late ack (took=600ms, over=350ms > limit=250ms): MUST NOT halve win or raise tier.
	initWin := v.win
	v.reportAckLocked(1, 600*time.Millisecond, t0.Add(660*time.Millisecond))
	if v.win != initWin || v.tier != 0 || v.confirmedSlow || v.lateMark == 0 {
		t.Fatalf("first late ack degraded prematurely: win=%d tier=%d slow=%v lateMark=%d", v.win, v.tier, v.confirmedSlow, v.lateMark)
	}

	// Packet already in flight (seq 2 <= lateMark) arriving late must STILL not degrade.
	v.reportAckLocked(2, 620*time.Millisecond, t0.Add(740*time.Millisecond))
	if v.win != initWin || v.tier != 0 || v.confirmedSlow {
		t.Fatalf("in-flight frame at watermark degraded prematurely: win=%d tier=%d slow=%v", v.win, v.tier, v.confirmedSlow)
	}

	// New frame encoded AFTER lateMark arriving late MUST halve win & step tier up & confirm slow.
	p4 := &EncodedPacket{Seq: 4, IsVideo: true, Wire: make([]byte, 20<<10)}
	if !v.enqueueLocked(p4) {
		t.Fatal("enqueue seq=4 failed")
	}
	v.popLocked(t0.Add(800 * time.Millisecond))
	v.reportAckLocked(4, 650*time.Millisecond, t0.Add(1450*time.Millisecond))
	wantWin := max(int64(videoAckMinWin), min(initWin/2, int64(36<<10)))
	if v.win != wantWin || v.tier != 1 || !v.confirmedSlow {
		t.Fatalf("confirmed second late ack did not adapt: win=%d (want %d) tier=%d slow=%v", v.win, wantWin, v.tier, v.confirmedSlow)
	}

	// Monotonicity guard: stale seq <= lastEnqueuedSeq rejected; after waitingKey, non-key rejected.
	v.waitingKey = true
	if v.enqueueLocked(&EncodedPacket{Seq: 3, Key: true, IsVideo: true, Wire: make([]byte, 16)}) {
		t.Fatal("stale seq accepted")
	}
	if v.enqueueLocked(&EncodedPacket{Seq: 5, Key: false, IsVideo: true, Wire: make([]byte, 16)}) {
		t.Fatal("non-key accepted while waitingKey")
	}
	if !v.enqueueLocked(&EncodedPacket{Seq: 6, Key: true, IsVideo: true, Wire: make([]byte, 16)}) {
		t.Fatal("fresh keyframe rejected")
	}
	if v.waitingKey || v.lastEnqueuedSeq != 6 {
		t.Fatalf("unexpected state after keyframe: waitingKey=%v lastSeq=%d", v.waitingKey, v.lastEnqueuedSeq)
	}
}

func TestVideoProducerKeyframeResizeAndMaxTwoEncoders(t *testing.T) {
	mb := &videoMockBackend{img: makeTestFrame(640, 400, 0)}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, nil)
	spec := Tier("high")
	spec.Video = "vp8"

	sub1, un1 := h.Subscribe("pc", 0, 0, spec, nil)
	defer un1()
	<-sub1.Notify()
	p1 := sub1.Take()
	if p1 == nil || !p1.Key || !p1.IsVideo {
		t.Fatalf("first packet must be video keyframe, got %+v", p1)
	}
	h1 := parseHeader(t, p1.Wire)
	if h1.Kind != "video" || h1.MIME != "vp8" || !h1.Key || h1.W != 640 || h1.H != 400 {
		t.Fatalf("unexpected header: %+v", h1)
	}
	sub1.ReportAck(h1.Seq, 10*time.Millisecond)

	// 2nd & 3rd subscribers joining mid-stream must get fresh keyframes and never exceed 2 encoders.
	sub2, un2 := h.Subscribe("pc", 0, 0, spec, nil)
	defer un2()
	sub3, un3 := h.Subscribe("pc", 0, 0, spec, nil)
	defer un3()
	waitKey := func(s *StreamSub) api.CUStreamHeader {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case <-s.Notify():
				p := s.Take()
				if p != nil && p.Key {
					return parseHeader(t, p.Wire)
				}
			case <-deadline:
				t.Fatal("timed out waiting for keyframe")
			}
		}
	}
	h2 := waitKey(sub2)
	h3 := waitKey(sub3)
	if h2.Seq <= h1.Seq || h3.Seq <= h1.Seq {
		t.Fatalf("non-monotonic join seqs: h1=%d h2=%d h3=%d", h1.Seq, h2.Seq, h3.Seq)
	}

	h.stateMu.Lock()
	var encCnt int
	for _, p := range h.producers {
		if p.video != nil {
			encCnt = p.video.encoderCount()
		}
	}
	h.stateMu.Unlock()
	if encCnt > 2 {
		t.Fatalf("encoder count = %d, want <= 2", encCnt)
	}

	// Resize target window -> next frame must automatically emit keyframe at new dimensions.
	mb.mu.Lock()
	mb.img = makeTestFrame(480, 320, 40)
	mb.mu.Unlock()
	h.NotifyProducers()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case <-sub1.Notify():
			p := sub1.Take()
			if p == nil {
				continue
			}
			hr := parseHeader(t, p.Wire)
			sub1.ReportAck(hr.Seq, 10*time.Millisecond)
			if hr.W == 480 && hr.H == 320 {
				if !hr.Key {
					t.Fatalf("resize frame must be keyframe: %+v", hr)
				}
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for resized keyframe")
		}
	}
}

func TestVideoDualLaneIsolationAndMonotonicSeq(t *testing.T) {
	mb := &videoMockBackend{img: makeTestFrame(640, 400, 0)}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, nil)
	spec := Tier("high")
	spec.Video = "vp8"

	fast, unFast := h.Subscribe("pc", 0, 0, spec, nil)
	defer unFast()
	slow, unSlow := h.Subscribe("pc", 0, 0, spec, nil)

	// Base RTT acks.
	fast.ReportAck(0, 10*time.Millisecond)
	slow.ReportAck(0, 10*time.Millisecond)

	drain := func(s *StreamSub, ackRTT time.Duration) (got []api.CUStreamHeader) {
		for {
			p := s.Take()
			if p == nil {
				break
			}
			hdr := parseHeader(t, p.Wire)
			got = append(got, hdr)
			if ackRTT > 0 {
				s.ReportAck(hdr.Seq, ackRTT)
			}
		}
		return got
	}

	// Drive initial keyframe and confirm slow viewer with two fresh late acks after watermark.
	var prevSlowSeq int64
	var prevFastSeq int64
	deadline := time.Now().Add(4 * time.Second)
	shift := 10
	for time.Now().Before(deadline) {
		mb.mu.Lock()
		mb.img = makeTestFrame(640, 400, shift)
		mb.mu.Unlock()
		shift += 16
		h.NotifyProducers()

		select {
		case <-fast.Notify():
			for _, hdr := range drain(fast, 10*time.Millisecond) {
				if hdr.Seq <= prevFastSeq {
					t.Fatalf("fast seq regressed: %d <= %d", hdr.Seq, prevFastSeq)
				}
				prevFastSeq = hdr.Seq
			}
		case <-time.After(30 * time.Millisecond):
		}
		for _, hdr := range drain(slow, 800*time.Millisecond) {
			if hdr.Seq <= prevSlowSeq {
				t.Fatalf("slow seq regressed across lane switch: %d <= %d", hdr.Seq, prevSlowSeq)
			}
			prevSlowSeq = hdr.Seq
		}
		if slow.VideoLane() == videoLaneSlow && prevSlowSeq > 0 {
			// Wait for one keyframe on slow lane after switch.
			select {
			case <-slow.Notify():
				for _, hdr := range drain(slow, 800*time.Millisecond) {
					if hdr.Seq <= prevSlowSeq {
						t.Fatalf("slow post-switch seq regressed: %d <= %d", hdr.Seq, prevSlowSeq)
					}
					prevSlowSeq = hdr.Seq
				}
			case <-time.After(150 * time.Millisecond):
			}
			break
		}
	}
	if slow.VideoLane() != videoLaneSlow {
		t.Fatalf("slow viewer never moved to slow lane (tier=%d)", slow.VideoTier())
	}
	if fast.VideoLane() != videoLaneNormal || fast.VideoTier() != 0 {
		t.Fatalf("fast viewer impacted: lane=%d tier=%d", fast.VideoLane(), fast.VideoTier())
	}
	// Closing slow viewer must free slow encoder (encoder count drops to 1).
	unSlow()
	mb.mu.Lock()
	mb.img = makeTestFrame(640, 400, shift+16)
	mb.mu.Unlock()
	h.NotifyProducers()
	select {
	case <-fast.Notify():
		drain(fast, 10*time.Millisecond)
	case <-time.After(500 * time.Millisecond):
		t.Fatal("fast viewer stalled after slow unsub")
	}
	freeDL := time.Now().Add(time.Second)
	encCnt := 0
	for time.Now().Before(freeDL) {
		h.stateMu.Lock()
		for _, p := range h.producers {
			if p.video != nil {
				encCnt = p.video.encoderCount()
			}
		}
		h.stateMu.Unlock()
		if encCnt == 1 {
			break
		}
		mb.mu.Lock()
		mb.img = makeTestFrame(640, 400, shift+32)
		mb.mu.Unlock()
		h.NotifyProducers()
		time.Sleep(15 * time.Millisecond)
	}
	if encCnt != 1 {
		t.Fatalf("expected slow encoder freed (count=1), got %d", encCnt)
	}
}

func TestVideoDirtyUnencodedBlocksSharpRefresh(t *testing.T) {
	v := newVideoSubState()
	now := time.Now()
	v.headersAt = now
	v.reportAckLocked(0, 100*time.Millisecond, now)
	// Confirm congestion drops win below initWin and raises tier; slow win should stay tight on moderate over.
	p1 := &EncodedPacket{Seq: 1, Key: true, IsVideo: true, Wire: make([]byte, 80<<10)}
	v.enqueueLocked(p1)
	v.popLocked(now)
	v.reportAckLocked(1, 900*time.Millisecond, now.Add(900*time.Millisecond)) // sets lateMark=80KB
	p2 := &EncodedPacket{Seq: 2, IsVideo: true, Wire: make([]byte, 60<<10)}
	v.enqueueLocked(p2)
	v.popLocked(now.Add(900 * time.Millisecond))
	v.reportAckLocked(2, 950*time.Millisecond, now.Add(1850*time.Millisecond)) // fresh late ack -> congested
	if v.win >= videoAckInitWin || v.tier == 0 {
		t.Fatalf("expected congested state after 2 fresh late acks: win=%d tier=%d", v.win, v.tier)
	}
	winAfter := v.win
	p3 := &EncodedPacket{Seq: 3, IsVideo: true, Wire: make([]byte, 24<<10)}
	v.enqueueLocked(p3)
	v.popLocked(now.Add(1900 * time.Millisecond))
	v.full = true
	v.reportAckLocked(3, 500*time.Millisecond, now.Add(2400*time.Millisecond)) // over=200ms > 120ms
	if v.win > winAfter {
		t.Fatalf("expected slow win not to expand at over=200ms: %d -> %d", winAfter, v.win)
	}

	// While the subscriber window holds a frame and the screen changes, no sharp-refresh packet may be emitted.
	mb := &videoMockBackend{img: makeTestFrame(640, 400, 0)}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, nil)
	spec := Tier("high")
	spec.Video = "vp8"
	sub, unsub := h.Subscribe("pc", 0, 0, spec, nil)
	defer unsub()
	sub.MarkVideoHeadersSent(time.Now())
	var first *EncodedPacket
	select {
	case <-sub.Notify():
		first = sub.Take()
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for keyframe")
	}
	if first == nil || !first.Key {
		t.Fatalf("expected initial keyframe, got %v", first)
	}
	sub.mu.Lock()
	sub.vid.win = 1
	sub.mu.Unlock()
	sub.MarkVideoWriteStart(first.Seq)
	mb.mu.Lock()
	mb.img = makeTestFrame(640, 400, 40)
	mb.mu.Unlock()
	h.NotifyProducers()
	select {
	case <-sub.Notify():
		if pkt := sub.Take(); pkt != nil {
			t.Fatalf("unexpected packet emitted while held with un-encoded screen change: seq=%d key=%v", pkt.Seq, pkt.Key)
		}
	case <-time.After(videoSharpDelay + 150*time.Millisecond):
	}
}

func TestVideoSharedLaneFastViewerUnblockedAndRaceFree(t *testing.T) {
	mb := &videoMockBackend{img: makeTestFrame(640, 400, 0)}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, nil)
	spec := Tier("high")
	spec.Video = "vp8"

	fast, unFast := h.Subscribe("pc", 0, 0, spec, nil)
	defer unFast()
	held, unHeld := h.Subscribe("pc", 0, 0, spec, nil)
	defer unHeld()
	fast.ReportAck(0, 5*time.Millisecond)
	held.ReportAck(0, 5*time.Millisecond)

	waitPkt := func(sub *StreamSub) *EncodedPacket {
		t.Helper()
		dl := time.Now().Add(2 * time.Second)
		for time.Now().Before(dl) {
			if p := sub.Take(); p != nil {
				return p
			}
			select {
			case <-sub.Notify():
			case <-time.After(20 * time.Millisecond):
			}
		}
		t.Fatal("timeout waiting for packet")
		return nil
	}
	fk := waitPkt(fast)
	fast.ReportAck(fk.Seq, 5*time.Millisecond)
	hk := waitPkt(held)
	held.mu.Lock()
	held.vid.win = 1
	held.mu.Unlock()
	held.MarkVideoWriteStart(hk.Seq)

	doneSub := make(chan struct{})
	go func() {
		defer close(doneSub)
		for range 8 {
			s3, u3 := h.Subscribe("pc", 0, 0, spec, nil)
			time.Sleep(10 * time.Millisecond)
			_ = s3.Take()
			u3()
		}
	}()

	var lastSeq int64 = fk.Seq
	for i := 1; i <= 4; i++ {
		mb.mu.Lock()
		mb.img = makeTestFrame(640, 400, i*24)
		mb.mu.Unlock()
		h.NotifyProducers()
		p := waitPkt(fast)
		if p.Seq <= lastSeq {
			t.Fatalf("fast seq not monotonic: %d <= %d", p.Seq, lastSeq)
		}
		lastSeq = p.Seq
		fast.ReportAck(p.Seq, 5*time.Millisecond)
	}
	held.mu.Lock()
	wk := held.vid.waitingKey
	held.vid.win = videoAckInitWin
	held.mu.Unlock()
	if !wk {
		t.Fatal("expected held viewer to be marked waitingKey")
	}
	held.ReportAck(hk.Seq, 20*time.Millisecond)
	mb.mu.Lock()
	mb.img = makeTestFrame(640, 400, 140)
	mb.mu.Unlock()
	h.NotifyProducers()
	hp := waitPkt(held)
	if !hp.Key {
		t.Fatalf("expected held viewer to resync on fresh keyframe, got seq=%d key=%v", hp.Seq, hp.Key)
	}
	<-doneSub
	h.stateMu.Lock()
	for _, pr := range h.producers {
		if pr.video != nil && pr.video.encoderCount() > 2 {
			t.Fatalf("encoderCount=%d > 2", pr.video.encoderCount())
		}
	}
	h.stateMu.Unlock()
}

func TestVideoFastJoinerStaysOnNormalLane(t *testing.T) {
	mb := &videoMockBackend{img: makeTestFrame(640, 400, 0)}
	h := NewWith(func() (cu.Backend, error) { return mb, nil }, nil)
	spec := Tier("high")
	spec.Video = "vp8"

	fast, unFast := h.Subscribe("pc", 0, 0, spec, nil)
	defer unFast()
	fast.ReportAck(0, 5*time.Millisecond)

	waitPkt := func(sub *StreamSub) *EncodedPacket {
		t.Helper()
		dl := time.Now().Add(2 * time.Second)
		for time.Now().Before(dl) {
			if p := sub.Take(); p != nil {
				return p
			}
			select {
			case <-sub.Notify():
			case <-time.After(15 * time.Millisecond):
			}
		}
		t.Fatal("timeout waiting for packet")
		return nil
	}

	fk := waitPkt(fast)
	fast.ReportAck(fk.Seq, 5*time.Millisecond)

	// Fast 3rd viewer joins mid-scroll and waits 200ms (normal browser ack timer, 0 late acks) after its keyframe.
	third, unThird := h.Subscribe("pc", 0, 0, spec, nil)
	defer unThird()
	third.ReportAck(0, 5*time.Millisecond)

	mb.mu.Lock()
	mb.img = makeTestFrame(640, 400, 20)
	mb.mu.Unlock()
	h.NotifyProducers()

	tk := waitPkt(third)
	_ = waitPkt(fast)
	fast.ReportAck(fast.lastSeq, 5*time.Millisecond)

	// Advance fast viewer several ticks while third has NOT yet acked tk (still waiting on normal 200ms timer).
	for i := 2; i <= 4; i++ {
		time.Sleep(35 * time.Millisecond)
		mb.mu.Lock()
		mb.img = makeTestFrame(640, 400, i*24)
		mb.mu.Unlock()
		h.NotifyProducers()
		p := waitPkt(fast)
		fast.ReportAck(p.Seq, 5*time.Millisecond)
	}
	if third.VideoLane() != videoLaneNormal {
		t.Fatalf("healthy fast joiner was falsely demoted to lane %d (want normal=%d)", third.VideoLane(), videoLaneNormal)
	}
	// Acking tk promptly keeps third on normal lane and lets it resync cleanly.
	third.ReportAck(tk.Seq, 20*time.Millisecond)
	mb.mu.Lock()
	mb.img = makeTestFrame(640, 400, 140)
	mb.mu.Unlock()
	h.NotifyProducers()
	resync := waitPkt(third)
	if !resync.Key {
		t.Fatalf("expected resync keyframe for held joiner, got key=%v seq=%d", resync.Key, resync.Seq)
	}
	if third.VideoLane() != videoLaneNormal {
		t.Fatalf("third left normal lane after resync: lane=%d", third.VideoLane())
	}
}

type videoWinMockBackend struct {
	mu     sync.Mutex
	img    *image.RGBA
	capErr error
}

func (m *videoWinMockBackend) Permissions() cu.Permissions {
	return cu.Permissions{ScreenRecording: true, Accessibility: true}
}
func (m *videoWinMockBackend) Displays() ([]cu.Display, error) {
	return []cu.Display{{Index: 0, ID: 1, Main: true, PixelW: 1280, PixelH: 800, LogicalW: 1280, LogicalH: 800, Scale: 1}}, nil
}
func (m *videoWinMockBackend) Windows() ([]cu.Window, error) {
	return []cu.Window{{ID: 77, App: "Notes", Title: "Doc", LogicalW: 640, LogicalH: 400, PixelW: 640, PixelH: 400, Scale: 1}}, nil
}
func (m *videoWinMockBackend) CaptureWindow(_ context.Context, _ cu.Window) (image.Image, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.capErr != nil {
		return nil, m.capErr
	}
	return m.img, nil
}
func (m *videoWinMockBackend) Capture(_ context.Context, _ cu.Display) (image.Image, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.capErr != nil {
		return nil, m.capErr
	}
	return m.img, nil
}
func (m *videoWinMockBackend) Input(_ cu.Window, _ *cu.Cursor) (cu.Input, error) { return nil, nil }
func (m *videoWinMockBackend) Close() error                                      { return nil }

func TestVideoRecoveryAfterOpenAndCaptureFailure(t *testing.T) {
	frame := makeTestFrame(640, 400, 12)
	mb := &videoWinMockBackend{img: frame}
	var openMu sync.Mutex
	failOpen := true
	var askCalled sync.Mutex
	var asks int
	h := NewWith(func() (cu.Backend, error) {
		openMu.Lock()
		defer openMu.Unlock()
		if failOpen {
			return nil, errors.New(cu.NoScreenRight)
		}
		return mb, nil
	}, nil)
	h.Missing = func() []macright.Key { return []macright.Key{macright.Screen} }
	h.Ask = func(_ *api.CUBy, rights []macright.Key) bool {
		askCalled.Lock()
		asks++
		askCalled.Unlock()
		return len(rights) == 1 && rights[0] == macright.Screen
	}

	spec := Tier("high")
	spec.Video = "vp8"
	sub1, un1 := h.Subscribe("pc", 77, 0, spec, nil)
	defer un1()
	sub1.MarkVideoHeadersSent(time.Now())
	sub1.ReportAck(0, 10*time.Millisecond)

	waitPkt := func(sub *StreamSub, label string, timeout time.Duration) *EncodedPacket {
		t.Helper()
		dl := time.After(timeout)
		for {
			select {
			case <-sub.Notify():
				if p := sub.Take(); p != nil {
					return p
				}
			case <-dl:
				t.Fatalf("timeout waiting for %s", label)
			}
		}
	}

	err1 := waitPkt(sub1, "initial open error", time.Second)
	if !err1.DeltaErr {
		t.Fatalf("expected DeltaErr on open failure, got %+v", err1)
	}
	askCalled.Lock()
	gotAsks := asks
	askCalled.Unlock()
	if gotAsks == 0 {
		t.Fatal("expected Host.Ask to be invoked on missing screen recording right")
	}

	// Clear open failure; shared producer loop must retry after 2s and deliver a keyframe.
	openMu.Lock()
	failOpen = false
	openMu.Unlock()
	k1 := waitPkt(sub1, "recovered initial keyframe", 3500*time.Millisecond)
	if k1.DeltaErr || !k1.Key || k1.Seq <= err1.Seq {
		t.Fatalf("expected keyframe after open recovery with seq > %d, got seq=%d key=%v err=%v", err1.Seq, k1.Seq, k1.Key, k1.DeltaErr)
	}
	sub1.ReportAck(k1.Seq, 10*time.Millisecond)
	h.stateMu.Lock()
	gotTarget := h.lastTarget
	gotPx := h.winPixels[77]
	h.stateMu.Unlock()
	if gotTarget == "" || gotPx.W != 640 || gotPx.H != 400 {
		t.Fatalf("expected target and winPixels recorded, got target=%q px=%+v", gotTarget, gotPx)
	}

	// Second viewer also receives a keyframe.
	sub2, un2 := h.Subscribe("pc", 77, 0, spec, nil)
	defer un2()
	sub2.MarkVideoHeadersSent(time.Now())
	sub2.ReportAck(0, 10*time.Millisecond)
	k2 := waitPkt(sub2, "viewer2 keyframe", time.Second)
	if k2.DeltaErr || !k2.Key {
		t.Fatalf("expected keyframe for viewer2, got seq=%d key=%v err=%v", k2.Seq, k2.Key, k2.DeltaErr)
	}
	sub2.ReportAck(k2.Seq, 10*time.Millisecond)

	// Inject mid-stream capture error, then recover to the exact same pixels.
	mb.mu.Lock()
	mb.capErr = errors.New("temporary capture failure")
	mb.mu.Unlock()
	h.NotifyProducers()
	waitErr := func(sub *StreamSub, label string) *EncodedPacket {
		t.Helper()
		for {
			pkt := waitPkt(sub, label, time.Second)
			if pkt.DeltaErr {
				return pkt
			}
			sub.ReportAck(pkt.Seq, 10*time.Millisecond)
		}
	}
	e1 := waitErr(sub1, "sub1 mid-stream error")
	e2 := waitErr(sub2, "sub2 mid-stream error")

	mb.mu.Lock()
	mb.capErr = nil
	mb.img = frame // identical image to pre-error frame
	mb.mu.Unlock()
	r1 := waitPkt(sub1, "sub1 recovery keyframe", 3500*time.Millisecond)
	r2 := waitPkt(sub2, "sub2 recovery keyframe", 3500*time.Millisecond)
	if r1.DeltaErr || !r1.Key || r1.Seq <= e1.Seq {
		t.Fatalf("sub1 expected keyframe with seq > %d, got seq=%d key=%v err=%v", e1.Seq, r1.Seq, r1.Key, r1.DeltaErr)
	}
	if r2.DeltaErr || !r2.Key || r2.Seq <= e2.Seq {
		t.Fatalf("sub2 expected keyframe with seq > %d, got seq=%d key=%v err=%v", e2.Seq, r2.Seq, r2.Key, r2.DeltaErr)
	}

	// Image mode must also deliver its very first open error immediately (registered before goroutine launch).
	hImg := NewWith(func() (cu.Backend, error) { return nil, errors.New(cu.NoScreenRight) }, nil)
	imgSpec := Tier("high")
	imgSpec.Video = ""
	imgSub, imgUnsub := hImg.Subscribe("pc", 77, 0, imgSpec, nil)
	defer imgUnsub()
	imgErr := waitPkt(imgSub, "image-mode initial open error", 500*time.Millisecond)
	if !imgErr.DeltaErr {
		t.Fatalf("expected DeltaErr on image-mode open failure, got %+v", imgErr)
	}
}

func TestVideoNoAckWaitReleasesAfterOneSecond(t *testing.T) {
	t0 := time.Unix(1700000000, 0)
	makeKey := func(seq int64, size int) *EncodedPacket {
		return &EncodedPacket{Seq: seq, Key: seq == 1, IsVideo: true, Wire: make([]byte, size)}
	}

	// Case 1: fast first keyframe, never any ack -> held during 1s wait, released at 1s, then sends consecutively.
	v := newVideoSubState()
	v.ackExpectedUntil = t0.Add(time.Second)
	if !v.enqueueLocked(makeKey(1, 32<<10)) {
		t.Fatal("enqueue frame 1 failed")
	}
	v.popLocked(t0)
	v.markWriteStartLocked(1, t0)
	v.reportWriteLocked(t0.Add(20*time.Millisecond), 20*time.Millisecond, 32<<10)

	if res := v.evalLocked(t0.Add(999*time.Millisecond), 20<<10); res.canSend {
		t.Fatal("expected frame 2 held before 1s ack wait expires")
	}
	if res := v.evalLocked(t0.Add(time.Second), 20<<10); !res.canSend {
		t.Fatal("expected frame 2 released immediately once 1s ack wait expires")
	}
	if !v.ackExpectedUntil.IsZero() || len(v.ledger) != 0 {
		t.Fatalf("expected wait deadline and ledger cleared after reset: wait=%v ledger=%d", v.ackExpectedUntil, len(v.ledger))
	}
	for seq := int64(2); seq <= 5; seq++ {
		at := t0.Add(time.Second + time.Duration(seq-2)*70*time.Millisecond)
		if !v.enqueueLocked(makeKey(seq, 24<<10)) {
			t.Fatalf("enqueue frame %d failed", seq)
		}
		v.popLocked(at)
		v.markWriteStartLocked(seq, at)
		v.reportWriteLocked(at.Add(15*time.Millisecond), 15*time.Millisecond, 24<<10)
		if res := v.evalLocked(at.Add(20*time.Millisecond), 24<<10); !res.canSend {
			t.Fatalf("expected frame %d to keep sending without acks", seq+1)
		}
	}

	// Case 2: slow first keyframe still writing past 1s must not clear ledger or wipe write-based degradation.
	v2 := newVideoSubState()
	v2.ackExpectedUntil = t0.Add(time.Second)
	v2.enqueueLocked(makeKey(1, 64<<10))
	v2.popLocked(t0)
	v2.markWriteStartLocked(1, t0)
	if res := v2.evalLocked(t0.Add(1100*time.Millisecond), 24<<10); res.canSend || len(v2.ledger) != 1 {
		t.Fatalf("expected active slow write past 1s to keep ledger intact: canSend=%v ledger=%d", res.canSend, len(v2.ledger))
	}
	v2.reportWriteLocked(t0.Add(1500*time.Millisecond), 1500*time.Millisecond, 64<<10)
	if v2.tier == 0 || !v2.ackExpectedUntil.IsZero() {
		t.Fatalf("expected slow write completion to degrade tier and clear wait deadline: tier=%d wait=%v", v2.tier, v2.ackExpectedUntil)
	}
	tierAfter := v2.tier
	winAfter := v2.win
	v2.enqueueLocked(makeKey(2, 24<<10))
	v2.popLocked(t0.Add(1600 * time.Millisecond))
	v2.evalLocked(t0.Add(1700*time.Millisecond), 24<<10)
	if v2.tier != tierAfter || v2.win != winAfter {
		t.Fatalf("expected no second reset after slow write: tier %d->%d win %d->%d", tierAfter, v2.tier, winAfter, v2.win)
	}
}

func TestVideoProbeDoesNotBacklogQueueWhileStalled(t *testing.T) {
	t0 := time.Unix(1700000000, 0)
	v := newVideoSubState()
	v.headersAt = t0
	v.reportAckLocked(0, 20*time.Millisecond, t0.Add(20*time.Millisecond))
	// Send initial keyframe and stall past maxHold without any further acks.
	p1 := &EncodedPacket{Seq: 1, Key: true, IsVideo: true, Wire: make([]byte, 32<<10)}
	if !v.enqueueLocked(p1) {
		t.Fatal("enqueue frame 1 failed")
	}
	v.popLocked(t0.Add(50 * time.Millisecond))
	v.markWriteStartLocked(1, t0.Add(50*time.Millisecond))

	// First tick past 1.1s emits at most 1 probe frame into the empty queue.
	now := t0.Add(1500 * time.Millisecond)
	res1 := v.evalLocked(now, 24<<10)
	if !res1.probeNow || !res1.canSend {
		t.Fatalf("expected initial probe when queue is empty, got %+v", res1)
	}
	if !v.enqueueLocked(&EncodedPacket{Seq: 2, IsVideo: true, Wire: make([]byte, 16<<10)}) {
		t.Fatal("enqueue probe frame failed")
	}

	// Subsequent ticks while still stalled must not queue more frames (no backlog past 1).
	for i := 3; i <= 15; i++ {
		now = t0.Add(time.Duration(1500+i*100) * time.Millisecond)
		res := v.evalLocked(now, 24<<10)
		if res.canSend || res.probeNow {
			t.Fatalf("tick %d allowed backlog while stalled (queue=%d): %+v", i, len(v.queue), res)
		}
	}
	if len(v.queue) != 1 {
		t.Fatalf("expected queue length capped at 1 while stalled, got %d", len(v.queue))
	}
}

func TestVideoDuplicateAckPausesProbeThenExpires(t *testing.T) {
	t0 := time.Unix(1700000000, 0)
	v := newVideoSubState()
	v.headersAt = t0
	v.reportAckLocked(0, 20*time.Millisecond, t0.Add(20*time.Millisecond))
	if !v.enqueueLocked(&EncodedPacket{Seq: 1, Key: true, IsVideo: true, Wire: make([]byte, 32<<10)}) {
		t.Fatal("enqueue frame 1 failed")
	}
	v.popLocked(t0.Add(50 * time.Millisecond))
	v.markWriteStartLocked(1, t0.Add(50*time.Millisecond))
	v.reportWriteLocked(t0.Add(60*time.Millisecond), 10*time.Millisecond, 32<<10)

	origRTT, origWin, origTier := v.minRTT, v.win, v.tier
	dupAt := t0.Add(2500 * time.Millisecond)
	if v.reportAckLocked(0, 5*time.Second, dupAt) {
		t.Fatal("duplicate ack should not unblock as a newly acked frame")
	}
	if v.minRTT != origRTT || v.win != origWin || v.tier != origTier {
		t.Fatalf("duplicate ack mutated state: rtt=%v->%v win=%d->%d tier=%d->%d", origRTT, v.minRTT, origWin, v.win, origTier, v.tier)
	}

	// While within the 1.5s down-blocked hold: no probe, marked stalled for the slow lane.
	res := v.evalLocked(dupAt.Add(time.Second), 16<<10)
	if !v.hasAck || res.canSend || res.probeNow || !res.stalled {
		t.Fatalf("expected paused and stalled during duplicate ack hold, hasAck=%v res=%+v", v.hasAck, res)
	}
	// After the 1.5s hold expires (still < 4s since dupAt): probe resumes.
	res = v.evalLocked(dupAt.Add(1600*time.Millisecond), 16<<10)
	if !v.hasAck || !res.probeNow || !res.canSend {
		t.Fatalf("expected probe to resume after hold expires, hasAck=%v res=%+v", v.hasAck, res)
	}
	// A new-frame ack clears the hold immediately and wakes the producer.
	v.reportAckLocked(0, 0, dupAt.Add(1700*time.Millisecond))
	if !v.reportAckLocked(1, 25*time.Millisecond, dupAt.Add(1800*time.Millisecond)) {
		t.Fatal("expected new-frame ack to clear down-blocked hold and wake producer")
	}
	if !v.downBlockedUntil.IsZero() {
		t.Fatalf("expected downBlockedUntil cleared, got %v", v.downBlockedUntil)
	}
	// With all frames already acked, a duplicate ack must not pause sending.
	v.reportAckLocked(1, 0, dupAt.Add(1820*time.Millisecond))
	if !v.downBlockedUntil.IsZero() {
		t.Fatalf("expected no down-blocked hold with empty ledger, got %v", v.downBlockedUntil)
	}
	if res = v.evalLocked(dupAt.Add(1820*time.Millisecond), 16<<10); !res.canSend || res.stalled {
		t.Fatalf("expected immediate send with empty ledger after duplicate ack, got %+v", res)
	}
	// Re-enter hold and verify 4s dropout reset still fires once duplicate acks stop.
	if !v.enqueueLocked(&EncodedPacket{Seq: 2, IsVideo: true, Wire: make([]byte, 16<<10)}) {
		t.Fatal("enqueue frame 2 failed")
	}
	v.popLocked(dupAt.Add(1850 * time.Millisecond))
	v.markWriteStartLocked(2, dupAt.Add(1850*time.Millisecond))
	v.reportWriteLocked(dupAt.Add(1860*time.Millisecond), 10*time.Millisecond, 16<<10)
	lastDup := dupAt.Add(2000 * time.Millisecond)
	v.reportAckLocked(1, 0, lastDup)
	v.evalLocked(lastDup.Add(4100*time.Millisecond), 16<<10)
	if v.hasAck {
		t.Fatal("expected 4s dropout reset after duplicate acks stop")
	}
}
