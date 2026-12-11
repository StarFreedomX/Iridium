package link

import (
	"net"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

// Of two connections with an Iridium, the one dialed by the smaller node ID is kept, whichever
// came first; one dialed again by the same side takes the place of its last.
func TestPeerOneConnection(t *testing.T) {
	m, err := New("", fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	attach := func(dialer string) *yamux.Session {
		here, there := net.Pipe()
		other, err := yamux.Client(there, yamuxConfig(t.Logf))
		if err != nil {
			t.Fatal(err)
		}
		go func() { _ = m.AttachPeer("peer", dialer, here, false) }()
		return other
	}
	kept := func() string {
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			m.peers.mu.Lock()
			pc := m.peers.conns["peer"]
			m.peers.mu.Unlock()
			if pc != nil && !pc.s.IsClosed() {
				return pc.dialer
			}
			if time.Now().After(end) {
				t.Fatal("no connection")
			}
		}
	}
	gone := func(s *yamux.Session) {
		t.Helper()
		select {
		case <-s.CloseChan():
		case <-time.After(5 * time.Second):
			t.Fatal("not closed")
		}
	}
	b := attach("bbbb")
	if kept() != "bbbb" {
		t.Fatal("the first")
	}
	c := attach("cccc") // dialed by a larger ID: goes
	gone(c)
	if kept() != "bbbb" || !m.PeerUp("peer") {
		t.Fatal("bbbb not kept over cccc")
	}
	a := attach("aaaa") // a smaller one: takes its place
	gone(b)
	if kept() != "aaaa" {
		t.Fatal("aaaa not kept")
	}
	again := attach("aaaa") // the same side again: the new one
	gone(a)
	again.Close()
	for end := time.Now().Add(5 * time.Second); m.PeerUp("peer"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still up, its connection gone")
		}
	}
}
