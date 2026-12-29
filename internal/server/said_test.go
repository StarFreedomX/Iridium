package server

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/cli"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// asAgent sends ir's requests on l's socket as the agent of session.
type asAgent struct {
	l       *live
	session string
}

func (a asAgent) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Header.Set(HeaderSession, a.session)
	r.Header.Set(HeaderAgent, "1")
	return a.l.sock.Transport.RoundTrip(r)
}

// ir say, ir read and ir find, by an agent of A in a channel of A and in one of B: named by its
// title; not in it, it joins, woken by its name alone, and the talk before it holds nothing back;
// too far behind later, it reads and then speaks.
func TestSayReadFind(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	home := a.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(a.work), Text: "first"})
	a.waitReply("web", home, "ok: first")
	sid := a.agentOf(home)
	ir := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := cli.RunAt(args, &out, &errs, &http.Client{Transport: asAgent{a, sid}}, cli.At{Session: sid, Cwd: a.work})
		return code, out.String(), errs.String()
	}
	for _, l := range []*live{a, b} {
		title := "首页设计 " + l.s.self[:4]
		g, err := l.s.st.AddWorkspace("g", l.work+"/g")
		if err != nil {
			t.Fatal(err)
		}
		var made satori.Channel
		l.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": title}, "_data": map[string]any{"cwd": atHost(l.work)}}, &made)
		if err := l.s.st.Assign(made.ID, g, true); err != nil {
			t.Fatal(err)
		}
		talk := func(what string) {
			for i := range 12 {
				if code, _ := l.send("web", made.ID, api.Send{Text: fmt.Sprintf("%s %d", what, i)}); code != 200 {
					t.Fatalf("%s %d: %d", what, i, code)
				}
			}
		}
		talk("before")
		code, out, errs := ir("say", title, "--", "大家好 <hi> & 'all'")
		if code != 0 || !strings.Contains(out, "joined") || !strings.Contains(out, "sent #") {
			t.Fatalf("say at %s: %d %q %q", title, code, out, errs)
		}
		id := made.ID
		if l != a {
			id = l.s.self + "/" + id
		}
		var ms api.ChannelMembers
		a.want(200, "web", "GET", "/v1/internal/channels/"+url.PathEscape(id)+"/members", nil, &ms)
		joined := false
		for _, m := range ms.Members {
			if strings.HasSuffix(m.Member, sid) {
				joined = len(m.On) == 0
			}
		}
		if !joined {
			t.Errorf("woken by more than its name at %s: %+v", title, ms.Members)
		}

		talk("since")
		if code, _, errs = ir("say", title, "--", "late"); code == 0 || !strings.Contains(errs, "since 11") {
			t.Errorf("behind at %s: %d %q", title, code, errs)
		}
		talk("again")
		if code, out, errs = ir("read", title); code != 0 || !strings.Contains(out, ":\nagain 11\n") || !strings.Contains(out, "earlier: ir read '"+title+"' --to ") {
			t.Errorf("read %s: %d %q %q", title, code, out, errs)
		}
		if code, out, errs = ir("say", title, "--", "having read"); code != 0 || strings.Contains(out, "again") {
			t.Errorf("say after reading %s: %d %q %q", title, code, out, errs)
		}

		// A range, of one member's words, with these words.
		if code, out, _ = ir("read", title, "--has", "before", "--from", "1", "--to", "5"); code != 0 || strings.Count(out, "before ") == 0 || strings.Contains(out, "before 11") || strings.Contains(out, "more:") {
			t.Errorf("a range of %s: %d %q", title, code, out)
		}
		who := a.s.ch.ShownIn(home, sid)
		if code, out, _ = ir("read", title, "--by", "@"+who); code != 0 || !strings.Contains(out, ":\n大家好 <hi> & 'all'\n") || !strings.Contains(out, "having read") || strings.Contains(out, "since") {
			t.Errorf("by %s at %s: %d %q", who, title, code, out)
		}
	}
	// One title of two channels names neither.
	for range 2 {
		a.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": "twice"}, "_data": map[string]any{"cwd": atHost(a.work)}}, nil)
	}
	if code, _, errs := ir("say", "twice", "--", "x"); code == 0 || !strings.Contains(errs, "names 2 channels") {
		t.Errorf("a title twice: %d %q", code, errs)
	}
	who := a.s.ch.ShownIn(home, sid)
	if code, out, errs := ir("find", "大家好", "--by", who); code != 0 || strings.Count(out, "大家好") != 1 || !strings.Contains(out, "首页设计 "+a.s.self[:4]+" (") {
		t.Errorf("find: %d %q %q", code, out, errs)
	}
	if code, out, errs := ir("find", "大家好", "圣诞特效", "--by", who); code != 0 || !strings.Contains(out, "each word alone: 大家好 1, 圣诞特效 0\n") {
		t.Errorf("find, no message with both: %d %q %q", code, out, errs)
	}
	if code, out, _ := ir("find", "before", "--by", who); code != 0 || strings.Contains(out, "before") {
		t.Errorf("find by another: %d %q", code, out)
	}
}
