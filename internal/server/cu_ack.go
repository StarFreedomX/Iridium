package server

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
)

const (
	cuStreamIDHeader   = "X-Iridium-Stream"
	cuAckInterval      = 200 * time.Millisecond
	cuAckInitWin       = 160 << 10
	cuAckMinWin        = 48 << 10
	cuAckMaxWin        = 2 << 20
	cuAckMaxHold       = 1100 * time.Millisecond
	cuAckDropoutBase   = 4 * time.Second
	cuAckRecoverIdle   = 350 * time.Millisecond
	cuAckHoldPoll      = 100 * time.Millisecond
	cuAckMinRTTClampLo = time.Millisecond
	cuAckMinRTTClampHi = 2 * time.Second
	cuAckLedgerCap     = 1024
)

var cuAckEstFrameBytes = [3]int64{126 << 10, 76 << 10, 50 << 10}

type cuLedgerEntry struct {
	endBytes int64
	seq      int64
	bytes    int
	sentAt   time.Time
	isFrame  bool
}

// cuStreamFlow bounds unacknowledged in-flight frame bytes on one live preview
// HTTP response and adjusts quality purely from ack lateness after deducting
// minRTT and the 200ms browser ack interval. Low byte volume and static idle
// periods never trigger degradation or dropout fallback.
type cuStreamFlow struct {
	id    string
	owner string
	wake  chan struct{}

	mu               sync.Mutex
	headersAt        time.Time
	totalSent        int64
	ackedBytes       int64
	hasAck           bool
	lastAckAt        time.Time
	lastFrameWriteAt time.Time
	minRTT           time.Duration
	ledger           []cuLedgerEntry
	win              int64
	tier             int
	full             bool
	lastLate         time.Time
	lateMark         int64 // totalSent watermark recorded on the first late ack or overdue hold; 0 = none
	onVideoAck       func(seq int64, rtt time.Duration)
	onByteAck        func(acked int64)
}

func newCUStreamFlow(owner string) *cuStreamFlow {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	return &cuStreamFlow{
		id:    "cus_" + hex.EncodeToString(raw[:]),
		owner: owner,
		wake:  make(chan struct{}, 1),
		win:   cuAckInitWin,
	}
}

func cuCallerOwnerKey(c caller) string {
	return c.App + "\x00" + c.Login + "\x00" + c.session + "\x00" + c.linkFor + "\x00" + strconv.FormatBool(c.socket)
}

func (f *cuStreamFlow) signal() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

func (f *cuStreamFlow) markHeadersSent(now time.Time) {
	f.mu.Lock()
	f.headersAt = now
	f.mu.Unlock()
}

func (f *cuStreamFlow) suppressUntil() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.headersAt.IsZero() {
		return time.Time{}
	}
	return f.headersAt.Add(time.Second)
}

func (f *cuStreamFlow) recordSent(n int, isFrame bool, now time.Time) {
	f.recordSentSeq(n, 0, isFrame, now)
}

func (f *cuStreamFlow) recordSentSeq(n int, seq int64, isFrame bool, now time.Time) {
	if n <= 0 {
		return
	}
	f.mu.Lock()
	f.totalSent += int64(n)
	if isFrame {
		hasUnackedFrame := false
		for _, e := range f.ledger {
			if e.isFrame {
				hasUnackedFrame = true
				break
			}
		}
		// Match TCP slow-start-after-idle so a stale multi-frame window does not dump a burst after >=1s idle.
		if !hasUnackedFrame && !f.lastFrameWriteAt.IsZero() && now.Sub(f.lastFrameWriteAt) >= time.Second && f.win > cuAckInitWin {
			f.win = cuAckInitWin
		}
		f.lastFrameWriteAt = now
	}
	if len(f.ledger) >= cuAckLedgerCap {
		copy(f.ledger, f.ledger[1:])
		f.ledger = f.ledger[:cuAckLedgerCap-1]
	}
	f.ledger = append(f.ledger, cuLedgerEntry{
		endBytes: f.totalSent,
		seq:      seq,
		bytes:    n,
		sentAt:   now,
		isFrame:  isFrame,
	})
	f.mu.Unlock()
}

func clampRTT(d time.Duration) time.Duration {
	if d < cuAckMinRTTClampLo {
		return cuAckMinRTTClampLo
	}
	if d > cuAckMinRTTClampHi {
		return cuAckMinRTTClampHi
	}
	return d
}

func (f *cuStreamFlow) onAck(acked int64, now time.Time) {
	f.mu.Lock()
	if acked < f.ackedBytes || acked > f.totalSent {
		f.mu.Unlock()
		return
	}
	if !f.hasAck && acked == 0 {
		f.hasAck = true
		f.lastAckAt = now
		var sample time.Duration
		if !f.headersAt.IsZero() {
			sample = clampRTT(now.Sub(f.headersAt))
			if f.minRTT == 0 || sample < f.minRTT {
				f.minRTT = sample
			}
		}
		vcb, bcb := f.onVideoAck, f.onByteAck
		f.mu.Unlock()
		if vcb != nil {
			vcb(0, sample)
		}
		if bcb != nil {
			bcb(0)
		}
		f.signal()
		return
	}

	var lastFrame cuLedgerEntry
	hasFrame := false
	cut := 0
	for cut < len(f.ledger) && f.ledger[cut].endBytes <= acked {
		if f.ledger[cut].isFrame {
			lastFrame = f.ledger[cut]
			hasFrame = true
		}
		cut++
	}
	if cut > 0 {
		copy(f.ledger, f.ledger[cut:])
		f.ledger = f.ledger[:len(f.ledger)-cut]
	}
	got := acked - f.ackedBytes
	wasAcked := f.hasAck
	f.ackedBytes = acked
	f.lastAckAt = now
	f.hasAck = true

	vcb, bcb := f.onVideoAck, f.onByteAck
	if vcb != nil || bcb != nil {
		var took time.Duration
		if hasFrame {
			took = clampRTT(now.Sub(lastFrame.sentAt))
			if f.minRTT == 0 || took < f.minRTT {
				f.minRTT = took
			}
		}
		if vcb != nil {
			// Video congestion control lives in cuhost.videoSubState (or upstream).
			f.mu.Unlock()
			if hasFrame {
				vcb(lastFrame.seq, took)
			} else if got == 0 && wasAcked {
				vcb(0, 0)
			}
			if bcb != nil {
				bcb(acked)
			}
			f.signal()
			return
		}
	}
	if hasFrame {
		took := clampRTT(now.Sub(lastFrame.sentAt))
		if f.minRTT == 0 || took < f.minRTT {
			f.minRTT = took
		}
		rtt := cmp.Or(f.minRTT, 50*time.Millisecond)
		over := max(time.Duration(0), took-rtt-cuAckInterval)
		limit := 2*rtt + 150*time.Millisecond
		fresh := f.lateMark > 0 && lastFrame.endBytes > f.lateMark
		switch {
		case over <= limit:
			if f.full && over <= rtt+150*time.Millisecond {
				f.win = min(cuAckMaxWin, f.win+got)
			}
			if fresh && over*3 <= limit*2 {
				f.lateMark = 0
			}
			if f.tier > 0 && over*5/2 < limit && (f.lastLate.IsZero() || now.Sub(f.lastLate) > time.Second) {
				f.tier--
				f.lastLate = now
			}
		case f.lateMark == 0:
			// One late ack only marks a stall watermark; win and quality stay unchanged.
			f.lateMark = f.totalSent
		case fresh:
			f.win = max(cuAckMinWin, f.win/2)
			f.tier = min(2, f.tier+1)
			if over > 2*limit {
				f.tier = 2
			}
			f.lastLate = now
			f.lateMark = f.totalSent
		}
		f.full = false
	}

	f.mu.Unlock()
	if bcb != nil {
		bcb(acked)
	}
	f.signal()
}

// eval returns whether ack control is active, whether to hold the next frame in memory,
// the active quality tier (0 = full, 1 = medium Q44, 2 = low Q26), and whether to emit
// a crisp recovery frame. Static idle time never counts toward dropout or max-hold.
func (f *cuStreamFlow) eval(now time.Time, writeFast bool, shownLowQ bool, hasPending bool, nextPendingBytes int) (active bool, hold bool, tier int, recoverNow bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.hasAck {
		return false, false, 0, false
	}

	unackedFrames := 0
	var unackedFrameBytes int64
	var oldestFrameAt time.Time
	for _, e := range f.ledger {
		if !e.isFrame {
			continue
		}
		if oldestFrameAt.IsZero() {
			oldestFrameAt = e.sentAt
		}
		unackedFrames++
		unackedFrameBytes += int64(e.bytes)
	}

	rtt := cmp.Or(f.minRTT, 50*time.Millisecond)
	if unackedFrames > 0 {
		waitingSince := oldestFrameAt
		if f.lastAckAt.After(waitingSince) {
			waitingSince = f.lastAckAt
		}
		dropoutDur := max(cuAckDropoutBase, 6*rtt+time.Second)
		if now.Sub(waitingSince) >= dropoutDur && writeFast {
			f.hasAck = false
			f.tier = 0
			f.win = cuAckInitWin
			f.full = false
			f.lateMark = 0
			f.ledger = nil
			f.ackedBytes = f.totalSent
			return false, false, 0, false
		}
		maxHold := max(cuAckMaxHold, 3*rtt+500*time.Millisecond)
		if now.Sub(oldestFrameAt) >= maxHold && !f.lastFrameWriteAt.IsZero() && now.Sub(f.lastFrameWriteAt) >= cuAckMaxHold {
			f.tier = 2
			f.lastLate = now
			f.win = max(cuAckMinWin, min(f.win, unackedFrameBytes))
			if f.lateMark == 0 {
				f.lateMark = f.totalSent
			}
			return true, false, 2, false
		}
		if now.Sub(oldestFrameAt) > 3*rtt+350*time.Millisecond {
			if f.lateMark == 0 {
				f.lateMark = f.totalSent
			}
			return true, true, f.tier, false
		}
	}

	if unackedFrames == 0 && !hasPending && (f.tier > 0 || shownLowQ) && !f.lastFrameWriteAt.IsZero() && now.Sub(f.lastFrameWriteAt) >= cuAckRecoverIdle {
		f.tier = 0
		f.full = false
		if shownLowQ {
			return true, false, 0, true
		}
		return true, false, 0, false
	}

	if unackedFrames == 0 {
		return true, false, f.tier, false
	}
	est := cuAckEstFrameBytes[min(2, max(0, f.tier))]
	if nextPendingBytes > 0 {
		est = int64(nextPendingBytes)
	}
	if hasPending && unackedFrameBytes+est > f.win {
		f.full = true
		return true, true, f.tier, false
	}
	return true, false, f.tier, false
}

func (l *cuLive) registerStream(owner string) (*cuStreamFlow, func()) {
	flow := newCUStreamFlow(owner)
	l.mu.Lock()
	l.ensureInitLocked()
	l.streams[flow.id] = flow
	l.mu.Unlock()
	return flow, func() {
		l.mu.Lock()
		delete(l.streams, flow.id)
		l.mu.Unlock()
	}
}

func (l *cuLive) ackStream(owner, streamID string, acked int64, now time.Time) (bool, error) {
	if acked < 0 {
		return false, errors.New("bytes must be non-negative")
	}
	if streamID == "" {
		return false, nil
	}
	l.mu.Lock()
	flow := l.streams[streamID]
	l.mu.Unlock()
	if flow == nil || flow.owner != owner {
		return false, nil
	}
	flow.onAck(acked, now)
	return true, nil
}

func (s *Server) cuStreamAck(w http.ResponseWriter, r *http.Request) {
	var req api.CUStreamAck
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		refuse(w, fault.BadRequest, "invalid ack body")
		return
	}
	ok, err := s.cu.live.ackStream(cuCallerOwnerKey(callerOf(r)), req.Stream, req.Bytes, time.Now())
	if err != nil {
		refuse(w, fault.BadRequest, err.Error())
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) beginCUStreamWithAck(w http.ResponseWriter, c caller, tierName string) (*cuStreamFlow, func()) {
	return s.beginCUStreamWithAckCallbacks(w, c, tierName, nil, nil)
}

func (s *Server) beginCUStreamWithAckCallbacks(
	w http.ResponseWriter,
	c caller,
	tierName string,
	onVideoAck func(seq int64, rtt time.Duration),
	onByteAck func(acked int64),
) (*cuStreamFlow, func()) {
	if tierName != "high" && tierName != "large" {
		s.beginCUStreamHeaders(w)
		return nil, func() {}
	}
	flow, unreg := s.cu.live.registerStream(cuCallerOwnerKey(c))
	flow.mu.Lock()
	flow.onVideoAck = onVideoAck
	flow.onByteAck = onByteAck
	flow.mu.Unlock()
	w.Header().Set(cuStreamIDHeader, flow.id)
	s.beginCUStreamHeaders(w)
	flow.markHeadersSent(time.Now())
	return flow, unreg
}
