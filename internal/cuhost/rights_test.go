package cuhost

import (
	"strings"
	"testing"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/macright"
)

// A call that fails for a right names all that are missing and asks this computer's person once,
// not at each frame of a live view; another error stays as it is.
func TestReason(t *testing.T) {
	h := NewWith(nil, nil)
	miss := macright.Keys
	h.Missing = func() []macright.Key { return miss }
	asked := 0
	h.Ask = func(by *api.CUBy, rights []macright.Key) bool {
		asked++
		if by == nil || by.Name != "千早" {
			t.Errorf("asked for %+v", by)
		}
		return true
	}
	by := &api.CUBy{Name: "千早"}
	if got := h.reason(by, "no such window"); got != "no such window" || asked != 0 {
		t.Fatalf("another error: %q, asked %d times", got, asked)
	}
	for range 3 {
		got := h.reason(by, "shot: "+cu.NoScreenRight+"; allow …")
		if !strings.Contains(got, "Screen Recording") || !strings.Contains(got, "Accessibility") || !strings.Contains(got, "now asks") {
			t.Fatalf("%q", got)
		}
	}
	if asked != 1 {
		t.Fatalf("asked %d times", asked)
	}
	miss = miss[:1]
	h.reason(by, cu.NoAccessRight)
	if asked != 2 {
		t.Fatalf("another right missing: asked %d times", asked)
	}
	h.Ask = nil
	miss = macright.Keys
	if got := h.reason(by, cu.NoScreenRight); strings.Contains(got, "now asks") {
		t.Fatalf("no one asked: %q", got)
	}
}
