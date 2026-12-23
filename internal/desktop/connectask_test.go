package desktop

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// An application for both: this computer's node ID goes with it, who accepts being given Member
// here does not; allowed, this computer's own Iridium is linked there with a row for the login made
// and, as said here, one for who accepted. Received once: a Link refused here is tried again.
func TestConnectAsk(t *testing.T) {
	home, err := os.MkdirTemp("", "ir")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	for _, k := range []string{"HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "LOCALAPPDATA"} {
		t.Setenv(k, home)
	}
	t.Setenv("IR_APP_CONFIG", filepath.Join(home, "app.json"))
	const here, there = "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"

	cfg, err := config.Load(localPath())
	if err != nil {
		t.Fatal(err)
	}
	var made []api.NewServerLink
	refuse := true
	own := http.NewServeMux()
	own.HandleFunc("GET /v1/internal/me", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(api.Me{Node: here}) })
	own.HandleFunc("GET /v1/internal/serverlinks", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("[]")) })
	own.HandleFunc("POST /v1/internal/serverlinks", func(w http.ResponseWriter, r *http.Request) {
		if refuse {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var l api.NewServerLink
		json.NewDecoder(r.Body).Decode(&l)
		made = append(made, l)
		w.Write([]byte("{}"))
	})
	_ = os.MkdirAll(filepath.Dir(cfg.SocketPath()), 0o700)
	sock, err := net.Listen("unix", cfg.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	srvOwn := &http.Server{Handler: own}
	go srvOwn.Serve(sock)
	defer srvOwn.Close()

	var asked map[string]any
	status, taken, closed := "pending", false, 0
	gate := http.NewServeMux()
	gate.HandleFunc("POST /_ir/api/app/start", func(w http.ResponseWriter, r *http.Request) {
		if taken {
			w.WriteHeader(http.StatusConflict)
			w.Write([]byte(`{"nameError":"taken"}`))
			return
		}
		json.NewDecoder(r.Body).Decode(&asked)
		w.Write([]byte(`{"id":"1","code":"1234","asked":true}`))
	})
	gate.HandleFunc("POST /_ir/api/app/poll", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"status": status}
		if status == "allowed" {
			out["ticket"], out["who"], out["member"] = "t", there+"/ran", true
			out["by"], out["link"] = webapp.AskPerson{ID: there + "/kumo"}, webapp.AskLink{Node: there, Token: "tok"}
		}
		json.NewEncoder(w).Encode(out)
	})
	gate.HandleFunc("POST /_ir/api/app/close", func(w http.ResponseWriter, r *http.Request) { closed++; w.Write([]byte("{}")) })
	srv := httptest.NewServer(gate)
	defer srv.Close()

	c := Config{ServerMode: "link", Servers: []Server{{URL: srv.URL, Off: true, Computer: "laptop"}}}
	s := &c.Servers[0]
	a, err := sendAsk(t.Context(), c, *s, ConnectAsk{Name: "ran", Way: webapp.AskBoth, Member: true})
	if err != nil {
		t.Fatal(err)
	}
	ask, _ := asked["ask"].(map[string]any)
	if a.Code != "1234" || a.Secret == "" || asked["name"] != "laptop" || ask["node"] != here || ask["member"] != nil {
		t.Fatalf("asked %v, kept %+v", asked, a)
	}
	s.Ask = &a
	if next, err := settleAsk(t.Context(), c, *s); err != nil || next != a {
		t.Fatalf("waiting: %+v %v", next, err)
	}
	status = "allowed"
	if next, err := settleAsk(t.Context(), c, *s); err == nil || next.State != "" {
		t.Fatalf("the Link refused here: %+v %v", next, err)
	}
	refuse = false
	next, err := settleAsk(t.Context(), c, *s)
	if err != nil || next.State != "allowed" || !next.Given || closed != 0 {
		t.Fatalf("allowed: %+v %v, closed %d", next, err, closed)
	}
	if len(made) != 1 || made[0].Token != "tok" || made[0].URL != srv.URL || len(made[0].Users) != 2 ||
		made[0].Users[0].Who != there+"/ran" || made[0].Users[1].Who != there+"/kumo" || !made[0].Users[1].Admin {
		t.Fatalf("the Link: %+v", made)
	}

	// Shared alone, who accepted given nothing: no row of theirs, and the application is over.
	a.Way, a.Member = webapp.AskShare, false
	s.Ask = &a
	made = nil
	if _, err := settleAsk(t.Context(), c, *s); err != nil || closed != 1 || len(made) != 1 || len(made[0].Users) != 1 {
		t.Fatalf("share: %v, closed %d, %+v", err, closed, made)
	}
	taken = true
	if _, err := sendAsk(t.Context(), c, *s, ConnectAsk{Name: "ran", Way: webapp.AskUse}); err == nil || err.Error() != "名字已被占用" {
		t.Fatalf("a taken name: %v", err)
	}
}
