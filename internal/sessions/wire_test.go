package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/kumoSleeping/iridium/internal/hub"
	"github.com/kumoSleeping/iridium/internal/version"
)

// slowConn writes at most rate bytes a second, as a slow uplink sends.
type slowConn struct {
	net.Conn
	rate int
}

func (c slowConn) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		k := min(len(p), 4<<10)
		time.Sleep(time.Duration(k) * time.Second / time.Duration(c.rate))
		m, err := c.Conn.Write(p[:k])
		n += m
		if err != nil {
			return n, err
		}
		p = p[k:]
	}
	return n, nil
}

// oneConn is a listener of the one connection c, there already.
type oneConn struct {
	c    chan net.Conn
	done chan struct{}
}

func (l oneConn) Accept() (net.Conn, error) {
	select {
	case c := <-l.c:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l oneConn) Close() error   { close(l.done); return nil }
func (l oneConn) Addr() net.Addr { return &net.TCPAddr{} }

// A big message goes in frames (docs/link.md): a ping goes out between two of them, not after the
// whole message, which on a slow uplink takes longer than websocket gives a ping or a pong to be
// written (5 s). The seconds here are synctest's.
func TestWSPingBetweenFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		near, far := net.Pipe()
		got := make(chan int, 1)
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer ws.CloseNow()
			ws.SetReadLimit(64 << 20)
			for {
				_, b, err := ws.Read(r.Context())
				if err != nil {
					return
				}
				got <- len(b)
			}
		})}
		ln := oneConn{c: make(chan net.Conn, 1), done: make(chan struct{})}
		ln.c <- far
		go srv.Serve(ln)
		defer srv.Close()
		const rate = 64 << 10
		hc := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
			return slowConn{Conn: near, rate: rate}, nil
		}}}
		ctx := t.Context()
		c, _, err := websocket.Dial(ctx, "ws://peer/", &websocket.DialOptions{HTTPClient: hc})
		if err != nil {
			t.Fatal(err)
		}
		defer c.CloseNow()
		go func() { _, _, _ = c.Read(ctx) }() // a pong is read by a Read going on
		w := &WS{C: c}

		big := json.RawMessage(`"` + strings.Repeat("x", 20*rate) + `"`) // twenty seconds to send
		wrote := make(chan error, 1)
		go func() { wrote <- w.Write(ctx, Msg{M: "UploadPart", A: []json.RawMessage{big}}) }()
		time.Sleep(time.Second)
		if err := w.Ping(ctx); err != nil {
			t.Fatalf("a ping while a message was being written: %v", err)
		}
		select {
		case err := <-wrote:
			t.Fatalf("the ping waited for the whole message (%v)", err)
		default:
		}
		if err := <-wrote; err != nil {
			t.Fatal(err)
		}
		if n := <-got; n < len(big) {
			t.Fatalf("%d bytes came of a message of %d", n, len(big))
		}
	})
}

// An Iridium refused as older (B's Attach: ErrPeerOld) is told B's hello first, its release
// (同步更新), then reads why as the connection closes: ErrHereOld, which its link dials again less
// often for (link's driveSessions).
func TestWSRefusedOld(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		_ = NewRemote("an app with a rather long name that goes on and on").Attach(r.Context(), &WS{C: ws})
	}))
	defer srv.Close()
	ctx := t.Context()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	a := &WS{C: c}
	if err := a.Write(ctx, Msg{Hello: &Hello{Methods: Methods(), Node: "node-a"}}); err != nil { // no Wire: older
		t.Fatal(err)
	}
	if m, err := a.Read(ctx); err != nil || m.Hello == nil || m.Hello.Version != version.Version {
		t.Fatalf("B's hello: %+v %v", m, err)
	}
	if _, err := a.Read(ctx); !errors.Is(err, ErrHereOld) {
		t.Fatalf("refused as older: %v", err)
	}
}

// The same file RPCs, including the checksum on upload, work across both
// a negotiated socket and an older endpoint that only speaks JSON.
func TestFileRPCWire(t *testing.T) {
	for _, protocol := range []string{"", BinaryProtocol} {
		t.Run("protocol="+protocol, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			data := bytes.Repeat([]byte{0, 255, 128, 1, 2}, 24001)
			local := &mem{file: data}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var opts websocket.AcceptOptions
				if protocol != "" {
					opts.Subprotocols = []string{protocol}
				}
				conn, err := websocket.Accept(w, r, &opts)
				if err != nil {
					return
				}
				defer conn.CloseNow()
				conn.SetReadLimit(64 << 20)
				_ = Serve(ctx, NewWS(conn), local, NewFeed(&fake{}), hub.New(), peer{owns: map[string]bool{"s1": true}}, nodeA, t.Logf)
			}))
			defer srv.Close()
			conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), &websocket.DialOptions{Subprotocols: []string{BinaryProtocol}})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.CloseNow()
			conn.SetReadLimit(64 << 20)
			if conn.Subprotocol() != protocol {
				t.Fatal("unexpected protocol", conn.Subprotocol())
			}
			remote := NewRemote("app")
			remote.Node = nodeB
			ready := make(chan struct{})
			remote.OnConnect = func() { close(ready) }
			done := make(chan error, 1)
			go func() { done <- remote.Attach(ctx, NewWS(conn)) }()
			select {
			case err := <-done:
				t.Fatal(err)
			case <-ready:
			}
			_, got, err := remote.FileRead(ctx, "s1", "r", 0, MaxFolderRead)
			if err != nil || !bytes.Equal(data, got) {
				t.Fatalf("read %d bytes: %v", len(got), err)
			}
			f, err := PutFile(ctx, remote, "s1", "copy", bytes.NewReader(got), int64(len(got)))
			if err != nil || f.Size != int64(len(data)) {
				t.Fatalf("write: %+v %v", f, err)
			}
			cancel()
			<-done
		})
	}
}
