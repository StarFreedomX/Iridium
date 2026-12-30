//go:build !race

package webm

import "testing"

func TestLiveEncoderZeroAlloc(t *testing.T) {
	const w, h = 1280, 800
	imA := syntheticDenseTextFrame(w, h, 0)
	imB := syntheticDenseTextFrame(w, h, 48)
	le := NewLiveEncoder(w, h)
	le.Encode(imA, 40, true)
	le.Encode(imB, 40, false)
	allocs := testing.AllocsPerRun(10, func() {
		le.Encode(imA, 40, false)
		le.Encode(imB, 40, false)
	})
	t.Logf("steady-state allocs per 2 encodes: %.1f", allocs)
	if allocs > 0 {
		t.Fatalf("expected 0 steady-state allocs, got %.1f", allocs)
	}
}
