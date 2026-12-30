package icu

import (
	"context"
	"image"
	"sync"
	"time"
)

const (
	winWGCRetryCooldown = 30 * time.Second
	wgcSessionMaxIdle   = 1800 * time.Millisecond
)

type captureNotBeforeKey struct{}

// withCaptureNotBefore marks a capture (or settle watch loop) so its first WGC
// frame comes from a session opened at or after t, while subsequent polls in
// the same watch loop reuse that warm session.
func withCaptureNotBefore(ctx context.Context, t time.Time) context.Context {
	return context.WithValue(ctx, captureNotBeforeKey{}, t)
}

func captureNotBefore(ctx context.Context) time.Time {
	if ctx == nil {
		return time.Time{}
	}
	t, _ := ctx.Value(captureNotBeforeKey{}).(time.Time)
	return t
}

// isDXGIDeviceLostHR reports whether an HRESULT indicates the D3D11/DXGI device
// itself was removed, hung, reset, or hit a driver internal error.
func isDXGIDeviceLostHR(hr uintptr) bool {
	switch uint32(hr) {
	case 0x887A0005, // DXGI_ERROR_DEVICE_REMOVED
		0x887A0006, // DXGI_ERROR_DEVICE_HUNG
		0x887A0007, // DXGI_ERROR_DEVICE_RESET
		0x887A0020: // DXGI_ERROR_DRIVER_INTERNAL_ERROR
		return true
	}
	return false
}

// winWGCCropRect returns the crop rectangle to extract a window's visible DWM
// frame from a WGC capture. WGC already omits invisible resize borders on
// Windows 10/11 (returning visW x visH); only crop when the image matches the
// outer window rect (fullW x fullH) instead of the visible rect.
func winWGCCropRect(imgW, imgH int, fullLeft, fullTop, fullRight, fullBottom, visLeft, visTop, visRight, visBottom int32) image.Rectangle {
	imgBounds := image.Rect(0, 0, imgW, imgH)
	if imgW <= 0 || imgH <= 0 {
		return imgBounds
	}
	visW, visH := int(visRight-visLeft), int(visBottom-visTop)
	fullW, fullH := int(fullRight-fullLeft), int(fullBottom-fullTop)
	if visW > 0 && visH > 0 && absInt(imgW-visW) <= 1 && absInt(imgH-visH) <= 1 && !(fullW != visW && imgW == fullW && imgH == fullH) {
		return imgBounds
	}
	if (fullW > visW || fullH > visH) && visW > 0 && visH > 0 && absInt(imgW-fullW) <= 1 && absInt(imgH-fullH) <= 1 {
		crop := image.Rect(int(visLeft-fullLeft), int(visTop-fullTop), int(visRight-fullLeft), int(visBottom-fullTop)).Intersect(imgBounds)
		if !crop.Empty() {
			return crop
		}
	}
	return imgBounds
}

// shouldReopenWGCSession reports whether a window capture must open/reopen its
// WGC capture session (reusing the cached D3D11 device) rather than reading
// from the warm drained session.
func shouldReopenWGCSession(hasSession, sameTarget, sameSize, staleForCall, hasPending, verifyFinalOnIdle bool, idleDur time.Duration) bool {
	if !hasSession || !sameTarget || !sameSize || staleForCall || idleDur >= wgcSessionMaxIdle {
		return true
	}
	return !hasPending && verifyFinalOnIdle
}

// wgcPoolTracker models occupancy across WGC's 2-slot frame pool so any moment
// where both slots were filled (including a frame currently held by readFrame)
// arms verifyFinalOnIdle and guarantees a final static reopen once motion stops.
type wgcPoolTracker struct {
	hasPending        bool
	reading           bool
	poolSaturated     bool
	verifyFinalOnIdle bool
}

func (p *wgcPoolTracker) onDrain(got int) {
	occupied := 0
	if p.hasPending {
		occupied++
	}
	if p.reading {
		occupied++
	}
	if got > 0 {
		p.hasPending = true
	}
	if occupied+got >= 2 {
		p.poolSaturated = true
	}
}

func (p *wgcPoolTracker) beginOpenRead(preDrained int) {
	p.reading = true
	if preDrained >= 2 {
		p.poolSaturated = true
	}
}

func (p *wgcPoolTracker) finishOpenRead(gotDuringRead int) {
	p.onDrain(gotDuringRead)
	p.reading = false
	if p.poolSaturated && !p.hasPending {
		p.verifyFinalOnIdle = true
		p.poolSaturated = false
	}
}

func (p *wgcPoolTracker) beginWarmRead() (wasSaturated bool) {
	wasSaturated = p.poolSaturated
	p.poolSaturated = false
	p.hasPending = false
	p.reading = true
	return wasSaturated
}

func (p *wgcPoolTracker) finishWarmRead(wasSaturated bool, gotDuringRead int) {
	p.onDrain(gotDuringRead)
	p.reading = false
	p.verifyFinalOnIdle = wasSaturated || (!p.hasPending && p.poolSaturated)
	if !p.hasPending {
		p.poolSaturated = false
	}
}

// winWGCBackoff skips retrying WGC for winWGCRetryCooldown per window after a
// failure so fallback PrintWindow calls avoid the ~0.4s D3D11 retry cost and
// log spam.
type winWGCBackoff struct {
	mu    sync.Mutex
	until map[uint32]time.Time
}

func (b *winWGCBackoff) Allow(winID uint32, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	exp, ok := b.until[winID]
	if !ok {
		return true
	}
	if !now.Before(exp) {
		delete(b.until, winID)
		return true
	}
	return false
}

// RecordFailure starts or extends the cooldown for winID and returns true when
// the caller should emit a log line (first failure or after cooldown expired).
func (b *winWGCBackoff) RecordFailure(winID uint32, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.until == nil {
		b.until = map[uint32]time.Time{}
	}
	prev, had := b.until[winID]
	shouldLog := !had || !now.Before(prev)
	b.until[winID] = now.Add(winWGCRetryCooldown)
	if len(b.until) > 64 {
		for id, exp := range b.until {
			if !now.Before(exp) {
				delete(b.until, id)
			}
		}
	}
	return shouldLog
}

func (b *winWGCBackoff) RecordSuccess(winID uint32) {
	b.mu.Lock()
	delete(b.until, winID)
	b.mu.Unlock()
}

func (b *winWGCBackoff) Reset() {
	b.mu.Lock()
	b.until = nil
	b.mu.Unlock()
}

var globalWGCBackoff winWGCBackoff
