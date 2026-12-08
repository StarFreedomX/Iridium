package link

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// An agent's login at B is made with its profile (docs/link.md "谁"): its name, its kind and what
// it runs as, at its first call; again only as one of them changes.
func TestRegisterProfile(t *testing.T) {
	var mu sync.Mutex
	var profiles []map[string]string
	calls := 0
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/profile"):
			var p map[string]string
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Errorf("profile: %s", raw)
			}
			profiles = append(profiles, p)
		case r.URL.Path == "/v1/message.list":
			calls++
		}
		w.Write([]byte(`{}`))
	}))
	defer b.Close()
	m, err := New(filepath.Join(t.TempDir(), FileName), fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	l, err := Check(NewLink{URL: b.URL, Token: "ir_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Add(l); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.status[l.ID] = &status{}
	m.mu.Unlock()
	as := Login{ID: "agent:s1", Name: "Kaede", Agent: api.AgentClaude, Runs: "Opus 5.5 High"}
	for _, x := range []Login{as, as, {ID: "agent:s1", Name: "Kaede", Agent: api.AgentClaude, Runs: "Opus 5.5 Low"}, {ID: "kumo", Name: "Kumo"}} {
		if _, err := m.Call(context.Background(), l.ID, x, "message.list", nil); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 4 || len(profiles) != 3 {
		t.Fatalf("calls %d, profiles %+v", calls, profiles)
	}
	if p := profiles[0]; p["name"] != "Kaede" || p["agent"] != "claude" || p["runs"] != "Opus 5.5 High" {
		t.Errorf("first: %+v", p)
	}
	if p := profiles[1]; p["runs"] != "Opus 5.5 Low" {
		t.Errorf("changed: %+v", p)
	}
	if p := profiles[2]; p["name"] != "Kumo" || p["agent"] != "" || p["runs"] != "" {
		t.Errorf("a person: %+v", p)
	}
}
