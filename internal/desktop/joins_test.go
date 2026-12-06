package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A join whose name the Iridium has (409 name_taken) says so and asks no more; its name changed
// here, it asks again by the new one.
func TestJoinNameTaken(t *testing.T) {
	// Its TOKENs and state in a directory of its own, on any system (join.BaseDir).
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("IR_APP_CONFIG", t.TempDir()+"/app.json")
	var posts atomic.Int32
	var asked atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m api.PairRequest
		_ = json.NewDecoder(r.Body).Decode(&m)
		posts.Add(1)
		asked.Store(m.Name)
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(api.Error{Code: "name_taken", NameError: "taken"})
	}))
	defer srv.Close()
	j := &Joins{}
	defer j.Stop()
	until := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: status %q, %d asks", what, j.Status(srv.URL), posts.Load())
			}
		}
	}
	j.Sync(Config{Servers: []Server{{URL: srv.URL, Card: true, Computer: "box"}}})
	until("taken", func() bool { return j.Status(srv.URL) == "名字已被占用" })
	time.Sleep(200 * time.Millisecond)
	j.Sync(Config{Servers: []Server{{URL: srv.URL, Card: true, Computer: "box"}}})
	time.Sleep(200 * time.Millisecond)
	if n := posts.Load(); n != 1 || asked.Load() != "box" {
		t.Fatalf("asked %d times, by %v", n, asked.Load())
	}
	j.Sync(Config{Servers: []Server{{URL: srv.URL, Card: true, Computer: "box2"}}})
	until("asked by the new name", func() bool { return posts.Load() == 2 && asked.Load() == "box2" })
}

// A join declined there stops asking, the card off in the settings; asked for again (Join, as
// iridium computer join does; Rejoin, as an agent's POST internal/joined), it asks again.
func TestJoinDeniedAskedAgain(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("IR_APP_CONFIG", t.TempDir()+"/app.json")
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			json.NewEncoder(w).Encode(api.Pairing{Code: "1234", Request: "r1"})
			return
		}
		json.NewEncoder(w).Encode(api.PairState{Status: "denied"})
	}))
	defer srv.Close()
	j := &Joins{Settings: true}
	defer j.Stop()
	sync := func() {
		c, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		j.Sync(joinsOf(c))
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: status %q, %d asks", what, j.Status(srv.URL), posts.Load())
			}
		}
	}
	if err := Join(Terms{Addrs: []string{srv.URL}, Card: true}); err != nil {
		t.Fatal(err)
	}
	sync()
	until("denied", func() bool { return j.Status(srv.URL) == "配对被拒绝" })
	until("the card off", func() bool { c, _ := loadConfig(); return !c.server(srv.URL).Card })
	sync()
	time.Sleep(200 * time.Millisecond)
	if posts.Load() != 1 || j.Status(srv.URL) != "配对被拒绝" {
		t.Fatalf("asked again by itself: %d, %q", posts.Load(), j.Status(srv.URL))
	}
	if err := Join(Terms{Addrs: []string{srv.URL}, Card: true}); err != nil {
		t.Fatal(err)
	}
	sync()
	until("asked again", func() bool { return posts.Load() == 2 })
	until("denied again", func() bool { return j.Status(srv.URL) == "配对被拒绝" })
	if err := Rejoin(srv.URL); err != nil {
		t.Fatal(err)
	}
	sync()
	until("asked a third time", func() bool { return posts.Load() == 3 })
}

// A service of before following the joins says so in its record: a runtime that never starts
// this computer's Iridium (the window turning it on starts the runtime, not waits on this one).
func TestRunJoinsRecord(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", t.TempDir()+"/app.json")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { RunJoins(ctx, false, t.Logf); close(done) }()
	defer func() { cancel(); <-done }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if r, ok := RuntimeRecord(); ok {
			if !r.JoinsOnly {
				t.Fatalf("record %+v", r)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no record")
		}
	}
}

// This computer's own Iridium is never joined to itself: refused, said why (test instance,
// 2026-12-07: joined at its own address, it said only 未接入).
func TestJoinOwnRefused(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("IR_APP_CONFIG", t.TempDir()+"/app.json")
	cfg := filepath.Join(home, "config.json")
	if err := os.WriteFile(cfg, []byte(`{"listen":"127.0.0.1:7899"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IRIDIUM_CONFIG", cfg)
	if err := Join(Terms{Addrs: []string{"http://127.0.0.1:7899"}}); !errors.Is(err, ErrOwn) {
		t.Fatalf("own address: %v", err)
	}
	if err := Join(Terms{Addrs: []string{"https://other.example"}}); err != nil {
		t.Fatalf("another: %v", err)
	}
}

// A join run again keeps what it is not given (a rename widened its folders to all, test
// instance, 2026-12-07); what it is given replaces.
func TestJoinAgainKeepsUnset(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("IR_APP_CONFIG", t.TempDir()+"/app.json")
	t.Setenv("IRIDIUM_CONFIG", filepath.Join(home, "none.json"))
	const a = "https://other.example"
	all := []string{"roots", "shell", "proxy"}
	if err := Join(Terms{Addrs: []string{a}, Roots: []string{"/tmp"}, NoShell: true, Unset: []string{"proxy"}}); err != nil {
		t.Fatal(err)
	}
	if err := Join(Terms{Addrs: []string{a}, Name: "box", Unset: all}); err != nil {
		t.Fatal(err)
	}
	c, _ := loadConfig()
	if e := c.server(a); e == nil || !slices.Equal(e.Roots, []string{"/tmp"}) || !e.NoShell || e.Computer != "box" {
		t.Fatalf("kept: %+v", e)
	}
	if err := Join(Terms{Addrs: []string{a}, Unset: []string{"shell", "proxy"}}); err != nil {
		t.Fatal(err)
	}
	if c, _ := loadConfig(); len(c.server(a).Roots) != 0 || !c.server(a).NoShell {
		t.Fatalf("roots given (all): %+v", c.server(a))
	}
}
