package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/packs"
)

// Any person here imports a pack and has any pack on; only who imported it, or a manager,
// replaces or deletes it. Its images are kept for good under their versions, and a page is
// carried who has which on, of those its reader may know of.
func TestPacks(t *testing.T) {
	t.Parallel()
	l := startWith(t, func(s *Server, _ config.Config, _ string) { s.OpenPacks(t.TempDir()) })
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9"/>`
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range map[string]string{"pack.json": `{"name":"Ears"}`, "frame.svg": svg, "x.gif": ""} {
		w, _ := z.Create(name)
		_, _ = io.WriteString(w, text)
	}
	_ = z.Close()
	pack := b.Bytes()

	as := func(login, method, path string, body []byte, out any) (int, http.Header) {
		t.Helper()
		req, _ := http.NewRequest(method, l.base+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+l.s.webToken)
		req.Header.Set("Satori-Platform", l.s.self)
		req.Header.Set("Satori-User-ID", login)
		resp, err := l.web.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if out != nil {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode, resp.Header
	}
	want := func(code int, login, method, path string, body []byte, out any) {
		t.Helper()
		if got, _ := as(login, method, path, body, out); got != code {
			t.Fatalf("%s %s: %d, want %d", method, path, got, code)
		}
	}
	mio, rin, boss := l.addGuest("mio"), l.addGuest("rin"), l.addPanel("boss")
	const ears = "/v1/internal/packs/ears"

	var got api.PackImport
	want(200, mio, "PUT", ears+"?check=1", pack, &got)
	want(404, mio, "DELETE", ears, nil, nil)
	want(200, mio, "PUT", ears, pack, &got)
	if !slices.Equal(got.Slots, []string{"frame"}) || len(got.Ignored) != 1 || got.By != l.s.personID(mio) {
		t.Fatalf("%+v", got)
	}
	want(409, rin, "PUT", ears, pack, nil)
	want(409, rin, "DELETE", ears, nil, nil)
	want(422, rin, "PUT", "/v1/internal/packs/junk", []byte("junk"), nil)
	want(200, mio, "PUT", ears, pack, nil)

	_, h := as(rin, "GET", ears+"/"+got.Files["frame"], nil, nil)
	if h.Get("Cache-Control") != "private, max-age=31536000, immutable" || h.Get("Content-Type") != "image/svg+xml" {
		t.Errorf("an image: %v", h)
	}

	want(200, rin, "PATCH", "/v1/internal/self", []byte(`{"packs":["ears"]}`), nil)
	want(404, rin, "PATCH", "/v1/internal/self", []byte(`{"packs":["none"]}`), nil)
	ch := l.create(200, "web", api.NewSession{Cwd: atHost(l.work)})
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude}, &ms)
	agent := ms.Members[slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" })].Session
	l.want(200, "web", "PATCH", "/v1/internal/members/"+agent, map[string]any{"packs": []string{"ears"}}, nil)

	carried := func(login string) (p api.Packs) {
		c := caller{Identity: l.s.webWho(login, "")}
		_ = json.Unmarshal(l.s.streamFilter(c)(packsKey, l.s.hub.Get(packsKey)), &p)
		return p
	}
	rinID, agentID := l.s.personID(rin), ident.AgentOf(l.s.self, agent)
	if w := carried(rin).Worn; len(w) != 1 || !slices.Equal(w[rinID], []string{"ears"}) {
		t.Errorf("rin, in no channel, is carried %v", w)
	}
	l.nameLogin(ch, mio)
	if w := carried(mio).Worn; len(w[agentID]) != 1 {
		t.Errorf("mio, in the agent's channel, is carried %v", w)
	}

	want(200, boss, "DELETE", ears, nil, nil)
	if got := carried(rin); slices.ContainsFunc(got.Packs, func(p api.Pack) bool { return p.ID == "ears" }) || len(got.Worn) != 0 {
		t.Errorf("a deleted pack or its worn entry is still carried: %+v", got)
	}
}

// What A's own have on is drawn at B too, its pictures read through the link and kept: with A gone
// they are there still, taken off or unlinked they are not. Rejected or deleted far packs never
// leave null entries in B's worn map.
func TestPacksOverLink(t *testing.T) {
	t.Parallel()
	open := func(s *Server, _ config.Config, _ string) { s.OpenPacks(t.TempDir()) }
	b, a := startWith(t, open), startWith(t, open)
	_, node := pairBoth(t, a, b)
	const svg = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9"/>`
	keep := func(id, name string) {
		var z bytes.Buffer
		w := zip.NewWriter(&z)
		for fn, text := range map[string]string{"pack.json": `{"name":"` + name + `"}`, "frame.svg": svg} {
			f, _ := w.Create(fn)
			_, _ = io.WriteString(f, text)
		}
		_ = w.Close()
		p, err := packs.From(id, must(zip.NewReader(bytes.NewReader(z.Bytes()), int64(z.Len()))))
		if err == nil {
			err = a.s.packs.Keep(p)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	keep("ears", "Ears")
	keep("hat", "Hat")
	rin := a.s.personID(a.addGuest("rin"))
	at := func(l *live, want ...string) (p api.Packs) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			p = api.Packs{}
			_ = json.Unmarshal(l.s.hub.Get(packsKey), &p)
			if slices.Equal(p.Worn[rin], want) {
				return p
			}
			if time.Now().After(end) {
				t.Fatalf("rin has %v on, want %v", p.Worn[rin], want)
			}
		}
	}
	if err := a.s.wearPacks(rin, []string{"ears", "hat"}); err != nil {
		t.Fatal(err)
	}
	got := at(b, node+"/ears", node+"/hat")
	if len(got.Far) != 2 || slices.ContainsFunc(got.Packs, func(p api.Pack) bool { return p.ID == "ears" }) {
		t.Fatalf("A's packs at B: %+v", got.Far)
	}
	earsFar := got.Far[slices.IndexFunc(got.Far, func(p api.Pack) bool { return p.ID == node+"/ears" })]
	frame := "/v1/internal/packs/" + earsFar.ID + "/" + earsFar.Files["frame"]
	if s := b.wantRaw(200, "web", "GET", frame, nil); s != svg {
		t.Fatalf("A's frame at B: %q", s)
	}
	// Not A's to say: another's, a colour that is not one; rejected entries must not serialize as null.
	b.s.receivePacks(node, api.Packs{
		Packs: []api.Pack{earsFar, {ID: "bad", Colors: map[string]string{"brow": "red;}"}}},
		Worn:  map[string][]string{b.s.personID("web"): {"bad"}, rin: {"bad"}},
	})
	if p := at(b); len(p.Worn[b.s.personID("web")]) != 0 || len(p.Far) != 0 {
		t.Fatalf("taken from A: %+v", p)
	}
	if raw := b.s.hub.Get(packsKey); bytes.Contains(raw, []byte(":null")) {
		t.Fatalf("packs state contains null entry: %s", raw)
	}

	if err := a.s.wearPacks(rin, []string{"ears"}); err != nil {
		t.Fatal(err)
	}
	at(b, node+"/ears")
	a.stop()
	for end := time.Now().Add(5 * time.Second); b.s.far.Remote(node).Online(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("A still online at B")
		}
	}
	at(b, node+"/ears")
	b.wantRaw(200, "web", "GET", frame, nil)
	b.s.forgetNodeFaces(node)
	at(b)
	b.wantRaw(404, "web", "GET", frame, nil)
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
