package prochost

import (
	"context"
	"strings"
	"sync"
)

const defaultSelfLogBytes = 128 << 10 // 128 KB bounded in-memory ring for daemon self logs

// LogRing is a bounded, thread-safe in-memory log buffer supporting tail reads and live SSE follow.
// Used for the Iridium daemon's own logs ("iridium" self entry) with zero disk growth.
type LogRing struct {
	mu      sync.Mutex
	maxByte int
	buf     []byte
	subs    map[chan string]struct{}
}

// SelfLog captures the Iridium daemon's own log stream when wired at startup (cmd/iridium/main.go).
var SelfLog = NewLogRing(defaultSelfLogBytes)

// NewLogRing constructs a LogRing capped to maxBytes.
func NewLogRing(maxBytes int) *LogRing {
	if maxBytes <= 0 {
		maxBytes = defaultSelfLogBytes
	}
	return &LogRing{
		maxByte: maxBytes,
		subs:    make(map[chan string]struct{}),
	}
}

// Write appends p into the bounded ring and notifies active followers without blocking.
func (r *LogRing) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	text := string(p)
	r.mu.Lock()
	if len(p) >= r.maxByte {
		r.buf = append(r.buf[:0], p[len(p)-r.maxByte:]...)
	} else {
		if over := len(r.buf) + len(p) - r.maxByte; over > 0 {
			// Advance past the next newline when trimming so lines stay intact.
			cut := over
			if nl := strings.IndexByte(string(r.buf[cut:]), '\n'); nl >= 0 && cut+nl+1 <= len(r.buf) {
				cut += nl + 1
			}
			r.buf = append(r.buf[:0], r.buf[cut:]...)
		}
		r.buf = append(r.buf, p...)
	}
	for ch := range r.subs {
		select {
		case ch <- text:
		default:
			// Slow consumer: drop chunk rather than stalling daemon logging.
		}
	}
	r.mu.Unlock()
	return len(p), nil
}

// Tail returns the last n lines currently buffered in the ring.
func (r *LogRing) Tail(lines int) string {
	r.mu.Lock()
	raw := string(r.buf)
	r.mu.Unlock()
	if raw == "" || lines <= 0 {
		return raw
	}
	parts := strings.Split(raw, "\n")
	if len(parts) > lines+1 {
		parts = parts[len(parts)-(lines+1):]
	}
	return strings.Join(parts, "\n")
}

// Follow emits the current tail and then streams newly written chunks until ctx is canceled.
func (r *LogRing) Follow(ctx context.Context, tailLines int, emit func(LogChunk) bool) error {
	if tailLines <= 0 {
		tailLines = 200
	}
	ch := make(chan string, 64)
	r.mu.Lock()
	raw := string(r.buf)
	r.subs[ch] = struct{}{}
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		delete(r.subs, ch)
		r.mu.Unlock()
	}()

	if raw != "" {
		parts := strings.Split(raw, "\n")
		if len(parts) > tailLines+1 {
			parts = parts[len(parts)-(tailLines+1):]
		}
		if initText := strings.Join(parts, "\n"); initText != "" {
			if !emit(LogChunk{Stream: "out", Text: initText}) {
				return nil
			}
		}
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case chunk := <-ch:
			if chunk != "" && !emit(LogChunk{Stream: "out", Text: chunk}) {
				return nil
			}
		}
	}
}
