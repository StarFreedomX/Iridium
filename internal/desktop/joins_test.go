package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
