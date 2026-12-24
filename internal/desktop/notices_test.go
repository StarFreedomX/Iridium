package desktop

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/osnotice"
)

// fakeCenter is the system's notifications: what is up, by ID.
type fakeCenter struct {
	sync.Mutex
	up    map[string]osnotice.Notice
	shows map[string]int // how often each was shown, by its text
}

func (f *fakeCenter) Allowed() bool { return true }

func (f *fakeCenter) Show(n osnotice.Notice) error {
	f.Lock()
	defer f.Unlock()
	f.up[n.ID] = n
	f.shows[n.Body]++
	return nil
}

func (f *fakeCenter) Remove(id string) error {
	f.Lock()
	defer f.Unlock()
	if _, ok := f.up[id]; !ok {
		return errors.New("not up")
	}
	delete(f.up, id)
	return nil
}

// bodies is the texts up, in order.
func (f *fakeCenter) bodies() []string {
	f.Lock()
	defer f.Unlock()
	out := []string{}
	for _, n := range f.up {
		out = append(out, n.Body)
	}
	slices.Sort(out)
	return out
}

type noticeWorld struct {
	t      *testing.T
	b      noticeBoard
	center *fakeCenter
	s      sideState
	addr   string
}

func newNoticeWorld(t *testing.T) *noticeWorld {
	w := &noticeWorld{t: t, center: &fakeCenter{up: map[string]osnotice.Notice{}, shows: map[string]int{}}, addr: "https://a.example"}
	w.s.sides = map[string]sideAt{}
	go w.b.run(w.center, func(alert) []byte { return nil })
	return w
}

// side sends a side as it comes over the wire: an empty list is left out of it.
func (w *noticeWorld) side(addr string, side api.Side, approvals, mentions bool, shown ...string) {
	w.t.Helper()
	raw, _ := json.Marshal(side)
	var got api.Side
	if err := json.Unmarshal(raw, &got); err != nil {
		w.t.Fatal(err)
	}
	w.s.sides[addr] = sideAt{Up: true, Side: got}
	server := Server{URL: addr}
	front := map[string]bool{}
	for _, id := range shown {
		front[id] = true
	}
	w.b.side(addr, w.s.alerts(server, approvals, mentions), w.s.alerts(server, true, true), front)
}

// want is what is up once the board has done all it was told: a notification of the test's own, told
// of last and up last, comes and goes first.
func (w *noticeWorld) want(what string, texts ...string) {
	w.t.Helper()
	last := alert{to: noticeTarget{ID: "last"}, text: "last"}
	seen := func() bool { return slices.Contains(w.center.bodies(), last.text) }
	w.b.put(last)
	wait(w.t, seen)
	w.b.done(last.to)
	wait(w.t, func() bool { return !seen() })
	if got := w.center.bodies(); !slices.Equal(got, texts) {
		w.t.Fatalf("%s: up %q, not %q", what, got, texts)
	}
}

// Not allowed by the person yet, what is to be up waits, and is shown once it is.
func TestNoticesWaitForTheRight(t *testing.T) {
	var b noticeBoard
	b.side("https://a.example", []alert{{to: noticeTarget{Server: "https://a.example", ID: "r1"}, backlog: true}}, nil, nil)
	if _, a := b.next(false); a != nil {
		t.Fatal("shown with notifications off")
	}
	if _, a := b.next(true); a == nil || a.to.ID != "r1" {
		t.Fatal("not shown once they are on")
	}
}

func request(id string) api.SideRequest {
	return api.SideRequest{ID: id, Kind: api.NeedAsk, Channel: "ch", Name: "修登录", Agent: "千早", Summary: id, Allow: "allow", Deny: "deny"}
}

// A request is told of once, stays through other servers' news and its own server's reconnects,
// and is taken away as its side no longer has it; one a reminder is off for is not told of later.
func TestNoticesFollowRequests(t *testing.T) {
	w := newNoticeWorld(t)
	both := api.Side{Requests: []api.SideRequest{request("r1"), {ID: "r2", Kind: api.NeedAsk, Summary: "r2"}}}
	w.side(w.addr, both, true, true)
	w.side(w.addr, both, true, true)
	w.side("https://b.example", api.Side{}, true, true)
	w.want("both", "r1", "r2")
	if w.center.shows["r1"] != 1 || w.center.shows["r2"] != 1 {
		t.Fatalf("told of more than once: %v", w.center.shows)
	}
	for _, n := range w.center.up {
		keys := ""
		for _, k := range n.Keys {
			keys += k.ID + " "
		}
		if want := map[string]string{"r1": "allow deny ", "r2": "open "}[n.Body]; keys != want || !n.Stay {
			t.Errorf("%s: keys %q, stays %v", n.Body, keys, n.Stay)
		}
	}
	w.side(w.addr, api.Side{Requests: both.Requests[1:]}, true, true)
	w.want("r1 answered elsewhere", "r2")
	w.side(w.addr, both, false, true)
	w.want("the reminder off")
	w.side(w.addr, both, true, true)
	w.want("on again: old news")
	w.side(w.addr, api.Side{Requests: append(both.Requests, request("r3"))}, true, true)
	w.want("a new one", "r3")
	w.b.forget(w.addr)
	w.want("logged out")
}

// An answer takes the notification off the screen; one that did not go through brings it back,
// saying so, unless it was answered elsewhere meanwhile.
func TestNoticeAnswers(t *testing.T) {
	w := newNoticeWorld(t)
	side := api.Side{Requests: []api.SideRequest{request("r1")}}
	w.side(w.addr, side, true, true)
	w.want("asked", "r1")
	to := noticeTarget{Server: w.addr, ID: "r1"}
	press := func() { // the system takes away the one pressed itself
		w.center.Lock()
		delete(w.center.up, to.id())
		w.center.Unlock()
		w.b.act(to)
	}
	press()
	w.side(w.addr, side, true, true)
	w.want("being answered")
	w.b.failed(to)
	w.want("failed", "操作失败"+apart+"r1")
	press()
	w.side(w.addr, api.Side{}, true, true)
	w.b.failed(to)
	w.want("answered elsewhere")
}

// A channel's note and a mention that stood as the app started are old news; later ones are told
// of, not in the channel in front, and taken away once read.
func TestNoticesOfChannels(t *testing.T) {
	w := newNoticeWorld(t)
	note := func(id, text string) api.SideRow {
		return api.SideRow{ID: id, Title: id, Needs: text, NeedsMe: true}
	}
	at := func(ch string, seq int64, text string) api.SideMention {
		return api.SideMention{Channel: ch, Seq: seq, Sender: "Hana", Text: text}
	}
	old := api.Side{Needs: []api.SideRow{note("one", "old")}, Mentions: []api.SideMention{at("one", 4, "old at")}}
	w.side(w.addr, old, true, true)
	w.want("backlog")
	now := api.Side{
		Needs:    []api.SideRow{note("one", "old"), note("two", "confirm"), note("here", "seen"), {ID: "other", Needs: "for someone else"}},
		Mentions: []api.SideMention{at("one", 4, "old at"), at("one", 7, "look"), at("here", 2, "seen at")},
	}
	w.side(w.addr, now, true, true, "here")
	w.want("new", "confirm", "look")
	w.side(w.addr, now, true, true)
	w.want("the one seen stays seen as another comes in front", "confirm", "look")
	for id, n := range w.center.up {
		to, ok := noticeOf(id)
		if !ok || to.Server != w.addr || n.Body == "look" && (to.Channel != "one" || to.Seq != 7) || n.Body == "confirm" && to.Channel != "two" {
			t.Errorf("%s opens %+v", n.Body, to)
		}
		if strings.Contains(id, " ") {
			t.Errorf("an ID with a space: %q", id)
		}
	}
	w.side(w.addr, api.Side{Needs: now.Needs[1:2]}, true, true)
	w.want("the mention read", "confirm")
	w.side(w.addr, api.Side{Needs: now.Needs[1:2], Mentions: now.Mentions}, true, true)
	w.want("a mention told of before", "confirm")
	w.b.quit()
	if len(w.center.up) != 1 {
		t.Error("a channel's note goes as the app quits: pressed, it opens it")
	}
}
