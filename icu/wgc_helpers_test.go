package icu

import (
	"context"
	"image"
	"testing"
	"time"
)

func TestWinWGCCropRect(t *testing.T) {
	cases := []struct {
		name                           string
		imgW, imgH                     int
		fL, fT, fR, fB, vL, vT, vR, vB int32
		want                           image.Rectangle
	}{
		{
			name: "overlapped visible-sized WGC omits 9px left border",
			imgW: 1632, imgH: 1191,
			fL: 100, fT: 50, fR: 1750, fB: 1250,
			vL: 109, vT: 50, vR: 1741, vB: 1241,
			want: image.Rect(0, 0, 1632, 1191),
		},
		{
			name: "outer-sized WGC crops invisible border",
			imgW: 1650, imgH: 1200,
			fL: 100, fT: 50, fR: 1750, fB: 1250,
			vL: 109, vT: 50, vR: 1741, vB: 1241,
			want: image.Rect(9, 0, 1641, 1191),
		},
		{
			name: "visible-sized within 1px DPI rounding stays uncropped",
			imgW: 1631, imgH: 1192,
			fL: 100, fT: 50, fR: 1750, fB: 1250,
			vL: 109, vT: 50, vR: 1741, vB: 1241,
			want: image.Rect(0, 0, 1631, 1192),
		},
		{
			name: "maximized negative outer origin with visible-sized WGC",
			imgW: 1920, imgH: 1032,
			fL: -8, fT: -8, fR: 1928, fB: 1040,
			vL: 0, vT: 0, vR: 1920, vB: 1032,
			want: image.Rect(0, 0, 1920, 1032),
		},
		{
			name: "maximized negative outer origin with outer-sized WGC",
			imgW: 1936, imgH: 1048,
			fL: -8, fT: -8, fR: 1928, fB: 1040,
			vL: 0, vT: 0, vR: 1920, vB: 1032,
			want: image.Rect(8, 8, 1928, 1040),
		},
		{
			name: "frameless full equals visible",
			imgW: 800, imgH: 600,
			fL: 0, fT: 0, fR: 800, fB: 600,
			vL: 0, vT: 0, vR: 800, vB: 600,
			want: image.Rect(0, 0, 800, 600),
		},
		{
			name: "mid-resize mismatch returns full image bounds",
			imgW: 1200, imgH: 900,
			fL: 100, fT: 50, fR: 1750, fB: 1250,
			vL: 109, vT: 50, vR: 1741, vB: 1241,
			want: image.Rect(0, 0, 1200, 900),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := winWGCCropRect(tc.imgW, tc.imgH, tc.fL, tc.fT, tc.fR, tc.fB, tc.vL, tc.vT, tc.vR, tc.vB)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsDXGIDeviceLostHR(t *testing.T) {
	cases := []struct {
		hr   uintptr
		want bool
	}{
		{0, false},
		{0x80070005, false}, // E_ACCESSDENIED (window-specific)
		{0x80070057, false}, // E_INVALIDARG
		{0x887A0005, true},  // DXGI_ERROR_DEVICE_REMOVED
		{0x887A0006, true},  // DXGI_ERROR_DEVICE_HUNG
		{0x887A0007, true},  // DXGI_ERROR_DEVICE_RESET
		{0x887A0020, true},  // DXGI_ERROR_DRIVER_INTERNAL_ERROR
	}
	for _, tc := range cases {
		if got := isDXGIDeviceLostHR(tc.hr); got != tc.want {
			t.Fatalf("isDXGIDeviceLostHR(%#x) = %v, want %v", tc.hr, got, tc.want)
		}
	}
}

func TestWinWGCBackoff(t *testing.T) {
	var b winWGCBackoff
	t0 := time.Unix(1000, 0)

	if !b.Allow(1, t0) {
		t.Fatal("initial Allow(1) should be true")
	}
	if !b.RecordFailure(1, t0) {
		t.Fatal("first failure should request logging")
	}
	if b.Allow(1, t0.Add(29*time.Second)) {
		t.Fatal("Allow(1) should be blocked before 30s")
	}
	if !b.Allow(2, t0.Add(5*time.Second)) {
		t.Fatal("failure on window 1 must not block window 2")
	}
	if b.RecordFailure(1, t0.Add(10*time.Second)) {
		t.Fatal("failure during active cooldown should not repeat log")
	}
	if !b.Allow(1, t0.Add(40*time.Second)) {
		t.Fatal("Allow(1) should recover after extended cooldown expires")
	}
	if !b.RecordFailure(1, t0.Add(40*time.Second)) {
		t.Fatal("failure after cooldown expired should log again")
	}
	b.RecordSuccess(1)
	if !b.Allow(1, t0.Add(41*time.Second)) {
		t.Fatal("RecordSuccess should clear cooldown")
	}

	for i := uint32(10); i < 90; i++ {
		b.RecordFailure(i, t0)
	}
	if !b.Allow(10, t0.Add(winWGCRetryCooldown)) {
		t.Fatal("expected expired entry 10 to be allowed")
	}
	b.RecordFailure(100, t0.Add(winWGCRetryCooldown+time.Second))
	b.mu.Lock()
	left := len(b.until)
	b.mu.Unlock()
	if left != 1 {
		t.Fatalf("expected expired entries pruned down to 1, got %d", left)
	}

	b.RecordFailure(200, t0)
	b.Reset()
	if !b.Allow(200, t0.Add(time.Second)) {
		t.Fatal("Reset should clear all cooldown entries")
	}
}

func TestShouldReopenWGCSession(t *testing.T) {
	cases := []struct {
		name              string
		hasSession        bool
		sameTarget        bool
		sameSize          bool
		staleForCall      bool
		hasPending        bool
		verifyFinalOnIdle bool
		idleDur           time.Duration
		want              bool
	}{
		{name: "cold start", hasSession: false, want: true},
		{name: "target changed", hasSession: true, sameTarget: false, sameSize: true, want: true},
		{name: "window resized", hasSession: true, sameTarget: true, sameSize: false, want: true},
		{name: "opened before call mark", hasSession: true, sameTarget: true, sameSize: true, staleForCall: true, want: true},
		{name: "idle reaches 1.8s", hasSession: true, sameTarget: true, sameSize: true, idleDur: wgcSessionMaxIdle, want: true},
		{name: "motion stopped after pool saturation", hasSession: true, sameTarget: true, sameSize: true, hasPending: false, verifyFinalOnIdle: true, idleDur: 100 * time.Millisecond, want: true},
		{name: "saturated but newer frame still pending", hasSession: true, sameTarget: true, sameSize: true, hasPending: true, verifyFinalOnIdle: true, idleDur: 100 * time.Millisecond, want: false},
		{name: "warm active stream tick", hasSession: true, sameTarget: true, sameSize: true, hasPending: true, idleDur: 105 * time.Millisecond, want: false},
		{name: "warm static stream tick at 1.4s", hasSession: true, sameTarget: true, sameSize: true, hasPending: false, idleDur: 1400 * time.Millisecond, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldReopenWGCSession(tc.hasSession, tc.sameTarget, tc.sameSize, tc.staleForCall, tc.hasPending, tc.verifyFinalOnIdle, tc.idleDur)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	if !captureNotBefore(context.Background()).IsZero() {
		t.Fatal("plain context should not carry captureNotBefore")
	}
	mark := time.Unix(2000, 0)
	ctx := withCaptureNotBefore(context.Background(), mark)
	if got := captureNotBefore(ctx); !got.Equal(mark) {
		t.Fatalf("captureNotBefore = %v, want %v", got, mark)
	}
	if !shouldReopenWGCSession(true, true, true, mark.Add(-time.Millisecond).Before(mark), true, false, 80*time.Millisecond) {
		t.Fatal("session opened before notBefore must reopen")
	}
	if shouldReopenWGCSession(true, true, true, mark.Before(mark), true, false, 80*time.Millisecond) {
		t.Fatal("session opened at notBefore should be reused for subsequent settle polls")
	}
}

func TestWGCTwoSlotPoolNeverMissesFinalFrame(t *testing.T) {
	// Simulate DWM's 2-slot capture pool deterministically (no sleep).
	// Whenever (poolLen + heldPending + heldReading) >= 2, DWM drops incoming frames.
	simulate := func(hz float64, immediateStop bool, trial int) bool {
		framePeriod := 1000.0 / hz
		readDur := 13.0 + float64(trial%9) // 13..21 ms
		drainPeriod := 12.0
		grabPeriod := 105.0
		stopAt := 380.0 + float64((trial*7)%120)
		if immediateStop {
			stopAt = readDur*0.5 + float64(trial%30)
		}
		phase := float64((trial*13)%int(framePeriod*10)) / 10.0

		var pool []int
		var pendingVal int
		var lastShown int
		var ps wgcPoolTracker
		latestProduced := 1

		heldSlots := func() int {
			n := len(pool)
			if ps.hasPending {
				n++
			}
			if ps.reading {
				n++
			}
			return n
		}
		produce := func() {
			latestProduced++
			if heldSlots() < 2 {
				pool = append(pool, latestProduced)
			}
		}
		drain := func() int {
			got := len(pool)
			if got > 0 {
				pendingVal = pool[got-1]
				pool = pool[:0]
			}
			return got
		}

		// Initial open produces frame 1 and reads it over [0, readDur].
		pool = []int{1}
		pre := len(pool)
		firstVal := pool[pre-1]
		pool = pool[:0]
		ps.beginOpenRead(pre)

		nextProd := phase
		if nextProd <= 0 {
			nextProd += framePeriod
		}
		// Advance time in 0.5ms steps through readFrame(first).
		for tMs := 0.5; tMs <= readDur; tMs += 0.5 {
			if tMs >= nextProd && tMs <= stopAt {
				produce()
				nextProd += framePeriod
			}
		}
		got := drain()
		ps.finishOpenRead(got)
		lastShown = firstVal

		nextDrain := readDur + drainPeriod
		nextGrab := readDur + grabPeriod
		readingVal := 0
		readEnd := -1.0
		wasSat := false

		for tMs := readDur + 0.5; tMs <= stopAt+400; tMs += 0.5 {
			if tMs >= nextProd && tMs <= stopAt {
				produce()
				nextProd += framePeriod
			}
			if tMs >= nextDrain {
				if g := drain(); g > 0 {
					ps.onDrain(g)
				}
				nextDrain += drainPeriod
			}
			if ps.reading && tMs >= readEnd {
				g := drain()
				ps.finishWarmRead(wasSat, g)
				lastShown = readingVal
				readEnd = -1
			}
			if !ps.reading && tMs >= nextGrab {
				if g := drain(); g > 0 {
					ps.onDrain(g)
				}
				if shouldReopenWGCSession(true, true, true, false, ps.hasPending, ps.verifyFinalOnIdle, time.Duration(grabPeriod*float64(time.Millisecond))) {
					// Reopening on the same device fetches the current DWM final frame.
					lastShown = latestProduced
					ps = wgcPoolTracker{}
				} else if ps.hasPending {
					readingVal = pendingVal
					wasSat = ps.beginWarmRead()
					readEnd = tMs + readDur
				}
				nextGrab += grabPeriod
			}
		}
		return lastShown == latestProduced
	}

	for _, hz := range []float64{60, 144} {
		for _, imm := range []bool{false, true} {
			missed := 0
			for trial := range 5000 {
				if !simulate(hz, imm, trial) {
					missed++
				}
			}
			if missed != 0 {
				t.Fatalf("hz=%.0f immediateStop=%v missed final frame %d/5000 times", hz, imm, missed)
			}
		}
	}
}
