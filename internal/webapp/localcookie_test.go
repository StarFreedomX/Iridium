package webapp

import (
	"net/http"
	"testing"
)

// A local login's token is this machine's alone: sent as a browser's session cookie to the
// public origin it is no login (it would pass the Passkey gate for 180 days), and it allows no
// device.
func TestLocalTokenNoBrowserLogin(t *testing.T) {
	h := newHarness(t, testOrigin)
	wantStatus(t, h.join(nil, h.setupToken(), ptr("kumo")), http.StatusOK)
	me, code := h.whoami()
	if code != http.StatusOK || me.Login == "" {
		t.Fatalf("whoami: %d %+v", code, me)
	}
	tok, s, err := h.w.LocalDevice(me.Login, "here")
	if err != nil {
		t.Fatal(err)
	}
	if s.approves() {
		t.Error("a local login allows devices")
	}
	h.cookie = tok
	if got, code := h.whoami(); code == http.StatusOK && got.Web {
		t.Fatalf("a local login's token logged in from the public origin: %+v", got)
	}
	if _, ok := h.w.LocalSession(tok); !ok {
		t.Error("the local login itself went")
	}
}
