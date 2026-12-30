package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/remote"
)

type byteMapEntry struct {
	downEnd int64
	upEnd   int64
}

// serveLinkedCUVideoStream forwards a high-tier video=vp8 stream 1-to-1 over Link
// with zero merging, zero JPEG decode, and zero silent packet drops. Browser
// cumulative-byte acks are translated from downstream bytes to upstream bytes and
// forwarded coalesced (at most 1 POST in flight) to the upstream node.
// If the upstream node is older and returns JPEG full/patch packets, it falls back
// to the image stream's lossless cuFrameBuffer coalescer with true hold and ack-wake flushing.
func (s *Server) serveLinkedCUVideoStream(
	w http.ResponseWriter,
	r *http.Request,
	c caller,
	appID string,
	linkID string,
	as serverlink.Login,
	query url.Values,
) {
	path := "/v1/internal/cu/stream"
	if q := query.Encode(); q != "" {
		path += "?" + q
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, path, http.NoBody)
	if err != nil {
		s.error(w, r, err)
		return
	}
	resp, err := s.linkc.Send(r.Context(), linkID, &as, req)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if errors.Is(err, serverlink.ErrOffline) {
			down := s.nodeDown(appID)
			refuse(w, fault.Of(down), down.Error())
			return
		}
		refuse(w, fault.Upstream, err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		status := resp.StatusCode
		if status == http.StatusUnauthorized {
			status = http.StatusForbidden
		}
		ct := cmp.Or(resp.Header.Get("Content-Type"), "application/json")
		body, _ := io.ReadAll(io.LimitReader(resp.Body, cuRelayErrorBodyLimit))
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}

	setTCPNotSentLowat(connFromContext(r.Context()), cuStreamTCPNotSentLowat)
	upStreamID := resp.Header.Get(cuStreamIDHeader)
	fl, _ := w.(http.Flusher)

	ackCtx, cancelAck := context.WithCancel(r.Context())
	defer cancelAck()

	var (
		mapMu         sync.Mutex
		downTotal     int64
		upTotal       int64
		byteMap       []byteMapEntry
		pendingUp     int64 = -1
		sendingUp     bool
		lastUpAck     int64 = -1
		upAckDisabled bool
	)

	sendUpAck := func(upBytes int64) {
		if upStreamID == "" || upBytes < 0 {
			return
		}
		mapMu.Lock()
		if upAckDisabled || upBytes <= lastUpAck || upBytes <= pendingUp {
			mapMu.Unlock()
			return
		}
		pendingUp = upBytes
		if sendingUp {
			mapMu.Unlock()
			return
		}
		sendingUp = true
		mapMu.Unlock()

		go func() {
			for {
				mapMu.Lock()
				next := pendingUp
				if upAckDisabled || next <= lastUpAck {
					sendingUp = false
					mapMu.Unlock()
					return
				}
				mapMu.Unlock()

				body, err := json.Marshal(api.CUStreamAck{Stream: upStreamID, Bytes: next})
				if err != nil {
					mapMu.Lock()
					sendingUp = false
					mapMu.Unlock()
					return
				}
				pctx, pcancel := context.WithTimeout(ackCtx, 5*time.Second)
				areq, aerr := http.NewRequestWithContext(pctx, http.MethodPost, "/v1/internal/cu/stream/ack", bytes.NewReader(body))
				var statusCode int
				var rerr error
				if aerr == nil {
					areq.Header.Set("Content-Type", "application/json")
					aresp, sendErr := s.linkc.Send(pctx, linkID, &as, areq)
					rerr = sendErr
					if sendErr == nil && aresp != nil {
						statusCode = aresp.StatusCode
						_, _ = io.Copy(io.Discard, aresp.Body)
						_ = aresp.Body.Close()
					}
				}
				pcancel()
				if statusCode >= 400 && statusCode < 500 {
					mapMu.Lock()
					upAckDisabled = true
					sendingUp = false
					mapMu.Unlock()
					return
				}
				if statusCode >= 200 && statusCode < 300 {
					mapMu.Lock()
					lastUpAck = next
					mapMu.Unlock()
				}
				if aerr != nil || rerr != nil || statusCode < 200 || statusCode >= 300 {
					mapMu.Lock()
					sendingUp = false
					mapMu.Unlock()
					return
				}
			}
		}()
	}

	var onByteAck func(int64)
	if upStreamID != "" {
		onByteAck = func(downAcked int64) {
			if downAcked == 0 {
				sendUpAck(0)
				return
			}
			mapMu.Lock()
			var upAcked int64 = -1
			cut := 0
			for cut < len(byteMap) && byteMap[cut].downEnd <= downAcked {
				upAcked = byteMap[cut].upEnd
				cut++
			}
			if cut > 0 {
				copy(byteMap, byteMap[cut:])
				byteMap = byteMap[:len(byteMap)-cut]
			}
			mapMu.Unlock()
			if upAcked > 0 {
				sendUpAck(upAcked)
			}
		}
	}
	flow, unreg := s.beginCUStreamWithAckCallbacks(w, c, query.Get("tier"), nil, onByteAck)
	defer unreg()

	var (
		writeMu   sync.Mutex
		fb        cuVideoImageFallback
		watchDone = make(chan struct{})
	)
	writePacket := func(raw []byte, isFrame bool, upEnd int64) error {
		downLen := int64(len(raw))
		t0 := time.Now()
		mapMu.Lock()
		downTotal += downLen
		if isFrame && upStreamID != "" {
			if len(byteMap) >= cuAckLedgerCap {
				copy(byteMap, byteMap[1:])
				byteMap = byteMap[:cuAckLedgerCap-1]
			}
			byteMap = append(byteMap, byteMapEntry{downEnd: downTotal, upEnd: upEnd})
		}
		mapMu.Unlock()
		if flow != nil {
			flow.recordSent(len(raw), isFrame, t0)
		}
		if _, werr := w.Write(raw); werr != nil {
			return werr
		}
		if fl != nil {
			fl.Flush()
		}
		return nil
	}
	if flow != nil {
		go func() {
			defer close(watchDone)
			var timer *time.Timer
			defer func() {
				if timer != nil {
					timer.Stop()
				}
			}()
			for {
				var tickC <-chan time.Time
				writeMu.Lock()
				needPoll := fb.needsPoll()
				writeMu.Unlock()
				if needPoll {
					if timer == nil {
						timer = time.NewTimer(cuAckHoldPoll)
					} else {
						if !timer.Stop() {
							select {
							case <-timer.C:
							default:
							}
						}
						timer.Reset(cuAckHoldPoll)
					}
					tickC = timer.C
				}
				select {
				case <-ackCtx.Done():
					return
				case <-flow.wake:
				case <-tickC:
				}
				writeMu.Lock()
				out, _, upEnd, ok := fb.flushOrRecover(flow)
				var werr error
				if ok {
					werr = writePacket(out, true, upEnd)
				}
				writeMu.Unlock()
				if werr != nil {
					cancelAck()
					return
				}
			}
		}()
	} else {
		close(watchDone)
	}
	defer func() {
		cancelAck()
		<-watchDone
	}()

	var parser cuPacketParser
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			pkts, perr := parser.push(buf[:n])
			if perr != nil {
				return
			}
			for _, pkt := range pkts {
				isFrame := pkt.kind == "full" || pkt.kind == "patch" || pkt.kind == "video"
				writeMu.Lock()
				mapMu.Lock()
				upTotal += int64(len(pkt.wire))
				curUp := upTotal
				mapMu.Unlock()
				raw, held := fb.apply(pkt.kind, pkt.wire, 0, curUp, flow)
				var werr error
				if !held {
					werr = writePacket(raw, isFrame, curUp)
				}
				writeMu.Unlock()
				if werr != nil {
					return
				}
			}
		}
		if rerr != nil {
			return
		}
	}
}

// serveRemoteCUVideoStream bridges a Lite Bash executor opened with video="vp8".
// Video packets forward 1-to-1 with zero drops while browser byte acks translate
// into cu.stream.ack {stream, seq} notifications back to the executor.
// If an older executor ignores video="vp8" and returns JPEG full/patch packets,
// it seamlessly falls back to the image stream's lossless cuFrameBuffer coalescer with true hold
// and ack-wake flushing.
func (s *Server) serveRemoteCUVideoStream(
	w http.ResponseWriter,
	r *http.Request,
	c caller,
	compID string,
	mc *remote.Machine,
	windowID, displayID uint32,
	tier string,
	by *api.CUBy,
) {
	watchCtx, cancelWatch := context.WithCancel(r.Context())
	var (
		flow          *cuStreamFlow
		unreg         = func() {}
		fl, _         = w.(http.Flusher)
		opened        bool
		writeMu       sync.Mutex
		fb            cuVideoImageFallback
		watchStarted  bool
		watchDone     = make(chan struct{})
		sendAckFn     func(seq int64)
		ackMu         sync.Mutex
		headersSentAt time.Time
		hasAnyAck     bool
	)
	defer func() {
		cancelWatch()
		if watchStarted {
			<-watchDone
		}
		unreg()
	}()

	ensureHeaders := func() {
		if opened {
			return
		}
		opened = true
		setTCPNotSentLowat(connFromContext(r.Context()), cuStreamTCPNotSentLowat)
		flow, unreg = s.beginCUStreamWithAckCallbacks(w, c, tier, func(seq int64, _ time.Duration) {
			ackMu.Lock()
			hasAnyAck = true
			fn := sendAckFn
			ackMu.Unlock()
			if fn != nil {
				fn(seq)
			}
		}, nil)
		if flow != nil {
			headersSentAt = flow.headersAt
			watchStarted = true
			go func() {
				defer close(watchDone)
				var timer *time.Timer
				defer func() {
					if timer != nil {
						timer.Stop()
					}
				}()
				for {
					var tickC <-chan time.Time
					writeMu.Lock()
					needPoll := fb.needsPoll()
					writeMu.Unlock()
					if needPoll {
						if timer == nil {
							timer = time.NewTimer(cuAckHoldPoll)
						} else {
							if !timer.Stop() {
								select {
								case <-timer.C:
								default:
								}
							}
							timer.Reset(cuAckHoldPoll)
						}
						tickC = timer.C
					}
					select {
					case <-watchCtx.Done():
						return
					case <-flow.wake:
					case <-tickC:
					}
					writeMu.Lock()
					out, seq, _, ok := fb.flushOrRecover(flow)
					var werr error
					if ok {
						flow.recordSentSeq(len(out), seq, true, time.Now())
						_, werr = w.Write(out)
						if werr == nil && fl != nil {
							fl.Flush()
						}
					}
					writeMu.Unlock()
					if werr != nil {
						cancelWatch()
						return
					}
				}
			}()
		}
	}

	err := mc.StreamCUVideo(r.Context(), windowID, displayID, tier, by, func(sendAck func(seq int64)) {
		ensureHeaders()
		ackMu.Lock()
		sendAckFn = sendAck
		ackMu.Unlock()
	}, func(raw []byte) error {
		ensureHeaders()
		hdr, _, perr := parseCUPacket(raw)
		if perr != nil {
			return perr
		}
		isFrame := hdr.Kind == "video" || hdr.Kind == "full" || hdr.Kind == "patch"
		writeMu.Lock()
		out, held := fb.apply(hdr.Kind, raw, hdr.Seq, 0, flow)
		var werr error
		if !held {
			t0 := time.Now()
			if flow != nil {
				flow.recordSentSeq(len(out), hdr.Seq, isFrame, t0)
			}
			_, werr = w.Write(out)
			if werr == nil && fl != nil {
				fl.Flush()
			}
		}
		writeMu.Unlock()
		if werr != nil {
			return werr
		}
		// Fallback for older non-browser clients that never send HTTP byte acks.
		if hdr.Kind == "video" {
			ackMu.Lock()
			acked := hasAnyAck
			fn := sendAckFn
			hs := headersSentAt
			ackMu.Unlock()
			if !acked && fn != nil && !hs.IsZero() && time.Since(hs) > time.Second {
				fn(hdr.Seq)
			}
		}
		return nil
	})
	if !opened && err != nil {
		if r.Context().Err() != nil {
			return
		}
		s.error(w, r, err)
	}
}

type cuVideoImageFallback struct {
	active    bool
	buf       cuFrameBuffer
	bufInit   bool
	lastFull  []byte
	tier      int
	shownLowQ bool
	pending   bool
	lastSeq   int64
	holdUpEnd int64
}

func (f *cuVideoImageFallback) needsPoll() bool {
	return f.active && (f.pending || f.shownLowQ || f.tier > 0)
}

func (f *cuVideoImageFallback) apply(kind string, raw []byte, seq int64, upEnd int64, flow *cuStreamFlow) (out []byte, held bool) {
	if kind == "full" || kind == "patch" {
		f.active = true
	}
	if !f.active || (kind != "full" && kind != "patch") {
		return raw, false
	}
	if !f.bufInit {
		f.buf = newCUFrameBuffer()
		f.bufInit = true
	}
	if flow != nil {
		flow.mu.Lock()
		flow.onVideoAck = nil
		flow.mu.Unlock()
	}
	f.buf.applyWireLocked(raw)
	if kind == "full" {
		f.lastFull = raw
	}
	if flow == nil {
		return raw, false
	}
	_, hold, ackTier, recoverNow := flow.eval(time.Now(), true, f.shownLowQ, true, len(raw))
	if recoverNow {
		if full, ok := f.buf.fullPacketAtLocked(0, f.lastFull); ok {
			f.shownLowQ = false
			f.tier = 0
			f.pending = false
			return full, false
		}
	}
	if hold {
		f.pending = true
		f.tier = ackTier
		f.lastSeq = seq
		f.holdUpEnd = upEnd
		return nil, true
	}
	if ackTier > 0 {
		f.tier = ackTier
		if full, ok := f.buf.fullPacketAtLocked(ackTier, f.lastFull); ok {
			f.shownLowQ = true
			f.pending = false
			return full, false
		}
	} else if f.tier > 0 || f.shownLowQ || f.pending {
		f.tier = 0
		if full, ok := f.buf.fullPacketAtLocked(0, f.lastFull); ok {
			f.shownLowQ = false
			f.pending = false
			return full, false
		}
	}
	f.pending = false
	return raw, false
}

func (f *cuVideoImageFallback) flushOrRecover(flow *cuStreamFlow) (out []byte, seq int64, upEnd int64, ok bool) {
	if !f.active || flow == nil || (!f.pending && !f.shownLowQ && f.tier == 0) {
		return nil, 0, 0, false
	}
	_, hold, ackTier, recoverNow := flow.eval(time.Now(), true, f.shownLowQ, f.pending, 0)
	if recoverNow {
		if full, fok := f.buf.fullPacketAtLocked(0, f.lastFull); fok {
			f.shownLowQ = false
			f.tier = 0
			f.pending = false
			return full, f.lastSeq, f.holdUpEnd, true
		}
		return nil, 0, 0, false
	}
	if !f.pending || hold {
		return nil, 0, 0, false
	}
	f.tier = ackTier
	if full, fok := f.buf.fullPacketAtLocked(ackTier, f.lastFull); fok {
		f.shownLowQ = ackTier > 0
		f.pending = false
		return full, f.lastSeq, f.holdUpEnd, true
	}
	return nil, 0, 0, false
}
