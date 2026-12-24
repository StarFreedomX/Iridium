package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

const botChan = "11a5c50f-2f31-4d89-bbc4-4212998f8305"

// ir bot new on another Iridium: the Bot and its channel asked for as written, the code shown, and
// the TOKEN put in one line of a .env file, the others kept; never printed. Denied, it says so.
func TestBotNewAt(t *testing.T) {
	botPoll = 5 * time.Millisecond
	var asked api.PairRequest
	status, polls := "allowed", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/internal/pair":
			polls, asked = 0, api.PairRequest{}
			asked = api.PairRequest{}
			json.NewDecoder(r.Body).Decode(&asked)
			json.NewEncoder(w).Encode(api.Pairing{Code: "1234", Request: "r1"})
		case r.URL.Path == "/v1/internal/pair/r1":
			if polls++; polls < 3 {
				json.NewEncoder(w).Encode(api.PairState{Status: "pending"})
				return
			}
			st := api.PairState{Status: status}
			if status == "allowed" {
				st = api.PairState{Status: status, Token: "ir_secret", Login: "aaaaaaaaaaaaaaaa/bot:q7gnde", Name: "天气",
					Endpoint: "https://ir.example.com", Channels: []api.BotChannel{{ID: botChan, Name: "闲聊"}}}
			}
			json.NewEncoder(w).Encode(st)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dotenv := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(dotenv, []byte("A=1\nIR_TOKEN=old\nB=2\n"), 0o644)
	run := func(args ...string) (int, string) {
		var out strings.Builder
		code := cmdBot(&env{out: &out, err: &out}, args)
		return code, out.String()
	}
	code, out := run("new", "天气", "--env", dotenv+":IR_TOKEN", "--channel", "闲聊", "--at", srv.URL)
	if code != 0 || asked.Name != "天气" || !asked.Make || asked.Channel != "闲聊" {
		t.Fatalf("exit %d, asked %+v: %s", code, asked, out)
	}
	b, _ := os.ReadFile(dotenv)
	st, _ := os.Stat(dotenv)
	if string(b) != "A=1\nIR_TOKEN=ir_secret\nB=2\n" || st.Mode().Perm() != 0o600 {
		t.Fatalf("the .env: %q %v", b, st.Mode())
	}
	for _, want := range []string{"1234", "天气", "aaaaaaaaaaaaaaaa/bot:q7gnde", "https://ir.example.com", "IR_TOKEN", "闲聊"} {
		if !strings.Contains(out, want) {
			t.Errorf("not said: %q in %s", want, out)
		}
	}
	if strings.Contains(out, "ir_secret") {
		t.Fatalf("the TOKEN printed: %s", out)
	}
	// A file of its own, in a folder not there yet; a Bot there already.
	into := filepath.Join(t.TempDir(), "d", "token")
	if code, out := run("connect", "天气", "--into", into, "--at", srv.URL); code != 0 || asked.Make || asked.Channel != "" {
		t.Fatalf("exit %d, asked %+v: %s", code, asked, out)
	}
	if b, _ := os.ReadFile(into); string(b) != "ir_secret\n" {
		t.Fatalf("the file: %q", b)
	}
	status = "denied"
	if code, out := run("new", "x", "--into", into, "--at", srv.URL); code != exitError || !strings.Contains(out, "拒绝") {
		t.Fatalf("denied: %d %s", code, out)
	}
	for _, bad := range [][]string{{"new", "x"}, {"new", "x", "--into", "a", "--env", "b:C"}, {"new", "x", "--env", "b"}, {"new", "x", "--env", "b:1C"},
		{"new", "--into", "a"}, {"join", "x"}, {"disconnect"}, {"disconnect", "x", "--into", "a"}, {"what"}} {
		if code, _ := run(bad...); code == 0 {
			t.Errorf("%v: taken", bad)
		}
	}
}

// ir bot on this computer's Iridium: the Bots listed; a channel by its title; one put in a channel
// and out of it, connected without a code where the one asking may, disconnected.
func TestBotHere(t *testing.T) {
	var did []string
	var asked api.PairRequest
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/internal/me", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(api.Me{Node: "aaaaaaaaaaaaaaaa"})
	})
	mux.HandleFunc("GET /v1/internal/apps", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(api.Apps{Apps: []api.App{{ID: "pc", Name: "pc", Type: api.TypeComputer},
			{ID: "bot:q7gnde", Name: "天气", Type: api.TypeBot, HasToken: true, Channels: []api.BotChannel{{ID: botChan, Name: "闲聊"}}},
			{ID: "bot:other1", Name: "other", Type: api.TypeBot}}})
	})
	mux.HandleFunc("POST /v1/channel.list", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": botChan, "type": 0, "name": "闲聊"}}})
	})
	mux.HandleFunc("POST /v1/meta", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"logins": []any{map[string]any{"platform": "iridium", "user": map[string]any{"id": "aaaaaaaaaaaaaaaa/kumo"}}}})
	})
	mux.HandleFunc("POST /v1/internal/pair", func(w http.ResponseWriter, r *http.Request) {
		asked = api.PairRequest{}
		json.NewDecoder(r.Body).Decode(&asked)
		json.NewEncoder(w).Encode(api.Pairing{Request: "r1"})
	})
	mux.HandleFunc("GET /v1/internal/pair/r1", func(w http.ResponseWriter, _ *http.Request) {
		st := api.PairState{Status: "allowed", Token: "ir_secret", Login: "aaaaaaaaaaaaaaaa/bot:q7gnde", Name: "天气", Endpoint: "http://127.0.0.1:7650"}
		if asked.Channel != "" {
			st.Channels = []api.BotChannel{{ID: asked.Channel, Name: "闲聊"}}
		}
		json.NewEncoder(w).Encode(st)
	})
	mux.HandleFunc("/v1/internal/", func(w http.ResponseWriter, r *http.Request) {
		did = append(did, r.Method+" "+r.URL.Path)
		w.Write([]byte("{}"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Host = strings.TrimPrefix(srv.URL, "http://")
		return http.DefaultTransport.RoundTrip(r)
	})}
	run := func(args ...string) string {
		t.Helper()
		var out strings.Builder
		if code := cmdBot(&env{out: &out, err: &out, hc: hc}, args); code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, out.String())
		}
		return out.String()
	}
	if out := run(); !strings.Contains(out, "天气  已接入，未连接  频道：闲聊") || !strings.Contains(out, "other  未接入  频道：无") || strings.Contains(out, "pc") {
		t.Fatalf("the list: %s", out)
	}
	run("join", "天气", "闲聊")
	run("leave", "天气", botChan)
	run("disconnect", "天气")
	path := "/v1/internal/channels/" + botChan + "/people/aaaaaaaaaaaaaaaa/bot:q7gnde"
	if want := []string{"PUT " + path, "DELETE " + path, "DELETE /v1/internal/apps/天气/token"}; strings.Join(did, "\n") != strings.Join(want, "\n") {
		t.Fatalf("did %q, want %q", did, want)
	}
	out := run("new", "天气", "--into", filepath.Join(t.TempDir(), "token"))
	if strings.Contains(out, "配对码") || !strings.Contains(out, "ir bot join 天气") || strings.Contains(out, "ir_secret") {
		t.Fatalf("connected at once: %s", out)
	}
	if out := run("connect", "天气", "--into", filepath.Join(t.TempDir(), "token"), "--channel", botChan[:8]); asked.Channel != botChan || asked.Make || !strings.Contains(out, "频道 闲聊") {
		t.Fatalf("into a channel (%+v): %s", asked, out)
	}
}
