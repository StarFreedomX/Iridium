package remote

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

const cuSinkMaxPendingBytes = 32 << 20

type cuSink struct {
	mu           sync.Mutex
	pending      [][]byte
	pendingBytes int
	overflow     bool
	closed       bool
	wake         chan struct{}
}

func newCUSink() *cuSink {
	return &cuSink{wake: make(chan struct{}, 1)}
}

func cuWireKind(data []byte) string {
	if len(data) < 4 {
		return ""
	}
	hdrLen := int(binary.BigEndian.Uint32(data[:4]))
	if hdrLen <= 0 || len(data) < 4+hdrLen {
		return ""
	}
	var meta struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(data[4:4+hdrLen], &meta) != nil {
		return ""
	}
	return meta.Kind
}

func (s *cuSink) push(data []byte) {
	kind := cuWireKind(data)
	s.mu.Lock()
	if s.closed || s.overflow {
		s.mu.Unlock()
		return
	}
	// A new full frame supersedes any older queued frames without losing pixels;
	// patches are never dropped silently.
	if kind == "full" {
		s.pending = s.pending[:0]
		s.pendingBytes = 0
	}
	if s.pendingBytes+len(data) > cuSinkMaxPendingBytes {
		s.overflow = true
		s.pending = nil
		s.pendingBytes = 0
		s.mu.Unlock()
		select {
		case s.wake <- struct{}{}:
		default:
		}
		return
	}
	s.pending = append(s.pending, data)
	s.pendingBytes += len(data)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *cuSink) drain() (pkts [][]byte, overflow bool) {
	s.mu.Lock()
	overflow = s.overflow
	if len(s.pending) > 0 {
		pkts = make([][]byte, len(s.pending))
		copy(pkts, s.pending)
		s.pending = s.pending[:0]
		s.pendingBytes = 0
	}
	s.mu.Unlock()
	return pkts, overflow
}

func (s *cuSink) close() {
	s.mu.Lock()
	s.closed = true
	s.pending = nil
	s.pendingBytes = 0
	s.mu.Unlock()
}

// RunCU executes an ICU script on a connected executor advertising wire.CapCU.
func (m *Machine) RunCU(ctx context.Context, req api.CURun) (api.CUResult, error) {
	if !m.Has(wire.CapCU) {
		return api.CUResult{}, &wire.Error{Code: wire.CodeUnsupported, Message: "computer does not have Computer Use enabled"}
	}
	c, err := m.Conn()
	if err != nil {
		return api.CUResult{}, err
	}
	var out api.CUResult
	if err := c.Call(ctx, "cu.run", req, &out); err != nil {
		return api.CUResult{}, err
	}
	return out, nil
}

// InputCU executes one low-latency interactive input or clipboard action on an executor advertising wire.CapCU.
func (m *Machine) InputCU(ctx context.Context, req api.CUInput) (api.CUInputResult, error) {
	if !m.Has(wire.CapCU) {
		return api.CUInputResult{}, &wire.Error{Code: wire.CodeUnsupported, Message: "computer does not have Computer Use enabled"}
	}
	c, err := m.Conn()
	if err != nil {
		return api.CUInputResult{}, err
	}
	var out api.CUInputResult
	if err := c.Call(ctx, "cu.input", req, &out); err != nil {
		return api.CUInputResult{}, err
	}
	return out, nil
}

// StreamCURaw subscribes without dropping delta patches on the wire read loop.
// onOpen runs after cu.stream.open succeeds; onFrame runs on this goroutine in
// arrival order while onCUFrame appends into a decoupled in-memory queue.
// StreamCUVideo subscribes with video="vp8" for high-tier live preview streams.
// onOpen receives sendAck(seq) to forward coalesced cu.stream.ack notifications
// to the executor without blocking the caller's HTTP ack handler.
func (m *Machine) StreamCUVideo(ctx context.Context, windowID, displayID uint32, tier string, by *api.CUBy, onOpen func(sendAck func(seq int64)), onFrame func([]byte) error) error {
	return m.streamCU(ctx, windowID, displayID, tier, "vp8", by, onOpen, onFrame)
}

func (m *Machine) StreamCURaw(ctx context.Context, windowID, displayID uint32, tier string, by *api.CUBy, onOpen func(), onFrame func([]byte) error) error {
	var wrap func(func(int64))
	if onOpen != nil {
		wrap = func(func(int64)) { onOpen() }
	}
	return m.streamCU(ctx, windowID, displayID, tier, "", by, wrap, onFrame)
}

func (m *Machine) streamCU(ctx context.Context, windowID, displayID uint32, tier, video string, by *api.CUBy, onOpen func(sendAck func(seq int64)), onFrame func([]byte) error) error {
	if !m.Has(wire.CapCU) {
		return &wire.Error{Code: wire.CodeUnsupported, Message: "computer does not have Computer Use enabled"}
	}
	c, err := m.Conn()
	if err != nil {
		return err
	}
	var rawID [12]byte
	_, _ = rand.Read(rawID[:])
	streamID := "cus_" + hex.EncodeToString(rawID[:])

	sink := newCUSink()
	m.mu.Lock()
	if m.cuSinks == nil {
		m.cuSinks = map[string]*cuSink{}
	}
	m.cuSinks[streamID] = sink
	m.mu.Unlock()

	defer func() {
		sink.close()
		m.mu.Lock()
		delete(m.cuSinks, streamID)
		m.mu.Unlock()
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = c.Call(cctx, "cu.stream.close", wire.CUStreamClose{Stream: streamID}, nil)
	}()

	if err := c.Call(ctx, "cu.stream.open", wire.CUStreamOpen{
		Stream:    streamID,
		WindowID:  windowID,
		DisplayID: displayID,
		Tier:      tier,
		Video:     video,
		By:        by,
	}, nil); err != nil {
		return err
	}
	var ackMu sync.Mutex
	var ackSeq int64 = -1
	var ackSending bool
	var ackForce bool
	sendAck := func(seq int64) {
		if seq < 0 {
			return
		}
		ackMu.Lock()
		if seq < ackSeq {
			ackMu.Unlock()
			return
		}
		ackSeq = seq
		ackForce = true
		if ackSending {
			ackMu.Unlock()
			return
		}
		ackSending = true
		ackMu.Unlock()
		go func() {
			var sent int64 = -1
			for {
				ackMu.Lock()
				next := ackSeq
				force := ackForce
				if ctx.Err() != nil || (next <= sent && !force) {
					ackForce = false
					ackSending = false
					ackMu.Unlock()
					return
				}
				ackForce = false
				ackMu.Unlock()
				actx, cancel := context.WithTimeout(ctx, 2*time.Second)
				err := c.Notify(actx, wire.EventCUStreamAck, wire.CUStreamAck{Stream: streamID, Seq: next})
				cancel()
				sent = next
				if err != nil {
					ackMu.Lock()
					ackSending = false
					ackMu.Unlock()
					return
				}
			}
		}()
	}
	if onOpen != nil {
		onOpen(sendAck)
	}

	m.mu.Lock()
	gone := m.change
	cur := m.conn
	m.mu.Unlock()
	if cur != c {
		return wire.ErrOffline
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-gone:
			return fmt.Errorf("executor disconnected")
		case <-sink.wake:
			pkts, overflow := sink.drain()
			if overflow {
				return errors.New("cu stream buffer exceeded limit")
			}
			for _, pkt := range pkts {
				if err := onFrame(pkt); err != nil {
					return err
				}
			}
		}
	}
}

func (m *Machine) onCUFrame(params json.RawMessage) {
	var ev wire.CUFrameEvent
	if json.Unmarshal(params, &ev) != nil || ev.Stream == "" || len(ev.Wire) == 0 {
		return
	}
	m.mu.Lock()
	sink := m.cuSinks[ev.Stream]
	m.mu.Unlock()
	if sink == nil {
		return
	}
	sink.push(ev.Wire)
}
