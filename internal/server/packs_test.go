package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/ident"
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
	want(409, boss, "PUT", "/v1/internal/packs/sakura", pack, nil)
	want(422, rin, "PUT", "/v1/internal/packs/junk", []byte("junk"), nil)
	want(200, mio, "PUT", ears, pack, nil)

	_, h := as(rin, "GET", ears+"/"+got.Files["frame"], nil, nil)
	if h.Get("Cache-Control") != "private, max-age=31536000, immutable" || h.Get("Content-Type") != "image/svg+xml" {
		t.Errorf("an image: %v", h)
	}

	want(200, rin, "PATCH", "/v1/internal/self", []byte(`{"packs":["ears","sakura"]}`), nil)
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
	if w := carried(rin).Worn; len(w) != 1 || !slices.Equal(w[rinID], []string{"ears", "sakura"}) {
		t.Errorf("rin, in no channel, is carried %v", w)
	}
	l.nameLogin(ch, mio)
	if w := carried(mio).Worn; len(w[agentID]) != 1 {
		t.Errorf("mio, in the agent's channel, is carried %v", w)
	}

	want(200, boss, "DELETE", ears, nil, nil)
	if slices.ContainsFunc(carried(rin).Packs, func(p api.Pack) bool { return p.ID == "ears" }) {
		t.Error("a deleted pack is still carried")
	}
}
