package session

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/harness"
)

// starter is a channel with start keys (harness.StartKeyer) that keeps the pick each launch was
// given.
type starter struct {
	mu       sync.Mutex
	keys     []api.Attached
	def      string
	attaches []string
}

func (k *starter) Agent() api.Agent  { return api.AgentAgy }
func (k *starter) Bind(harness.Host) {}
func (k *starter) StartKeys() []api.Attached {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.keys)
}
func (k *starter) DefaultPreset() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.def
}
func (k *starter) Prepare(_ context.Context, _ harness.Ref, o *agent.SpawnOptions) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.attaches = append(k.attaches, o.Attach)
	return nil
}
func (k *starter) given() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.attaches)
}

const ultraKey = `<button id="o.u" type="action" title="a &gt; b">Ultra</button><button id="o.u.w" pressed>W</button><button id="o.u.t"/>`

// A session started with a key picked: given to its agent at its first launch alone; until its
// first turn the key is Iridium's to show and a press of it changes the pick (one of all its keys);
// an executor's own at its place hides it.
func TestStartKeys(t *testing.T) {
	t.Parallel()
	k := &starter{keys: []api.Attached{
		{Place: "effort", From: "", Content: map[string]string{"en": ultraKey}, Presets: []string{"p1"}},
		{Place: "mode", Content: map[string]string{"": `<button id="k2.on">K</button>`}},
	}, def: "p1"}
	r := newRig(t, func(_ *config.Config, o *Options) { o.Channels = harness.Set{api.AgentAgy: k} })
	if got := r.m.StartKeys(api.AgentAgy); len(got) != 2 {
		t.Errorf("start keys: %+v", got)
	}
	if _, err := r.m.Create(bg, api.NewSession{Agent: api.AgentAgy, Cwd: r.cwd, Attach: "nope"}, "网页"); !errors.Is(err, ErrBadRequest) {
		t.Errorf("a key it has not: %v", err)
	}
	if _, err := r.m.Create(bg, api.NewSession{Agent: api.AgentCodex, Cwd: r.cwd, Attach: "o.u"}, "网页"); !errors.Is(err, ErrBadRequest) {
		t.Errorf("an agent with none: %v", err)
	}
	id, err := r.m.Create(bg, api.NewSession{Agent: api.AgentAgy, Cwd: r.cwd, Attach: "o.u.w"}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "live", func(s *api.SessionState) bool { return s.Live })
	if g := k.given(); !slices.Equal(g, []string{"o.u.w"}) {
		t.Fatalf("given at launch: %q", g)
	}
	// What it runs with, as a role would keep it (StartPick): its pick, shown by Iridium.
	pickNow := func() string {
		t.Helper()
		s, err := r.m.State(id)
		if err != nil {
			t.Fatal(err)
		}
		return r.m.StartPick(s)
	}
	if p := pickNow(); p != "o.u.w" {
		t.Errorf("its pick before a turn: %q", p)
	}
	shown := func(place string) string {
		t.Helper()
		s, err := r.m.State(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range s.Attached {
			if a.Place == place && a.From == FromIR {
				return a.Content["en"] + a.Content[""]
			}
		}
		return "-"
	}
	press := func(button string) {
		t.Helper()
		if _, err := r.m.Press(bg, id, FromIR, button, PressUser{}); err != nil {
			t.Fatalf("press %s: %v", button, err)
		}
	}
	pressed := func(place string) []string {
		t.Helper()
		var out []string
		for _, b := range buttonTag.FindAllStringSubmatch(shown(place), -1) {
			id, on := "", false
			for _, a := range tagAttr.FindAllStringSubmatch(b[1], -1) {
				switch a[1] {
				case "id":
					id = a[2]
				case "pressed":
					on = true
				}
			}
			if on {
				out = append(out, id)
			}
		}
		return out
	}
	if p := pressed("effort"); !slices.Equal(p, []string{"o.u", "o.u.w"}) {
		t.Errorf("as created: %q in %s", p, shown("effort"))
	}
	press("o.u.t")
	if p := pressed("effort"); !slices.Equal(p, []string{"o.u", "o.u.t"}) || r.store.Kept(pickKey(id)) != "o.u.t" {
		t.Errorf("the next sub: %q", p)
	}
	press("o.u")
	if p := pressed("effort"); p != nil || r.store.Kept(pickKey(id)) != "" {
		t.Errorf("the head, off: %q", p)
	}
	press("o.u")
	if p := pressed("effort"); !slices.Equal(p, []string{"o.u"}) {
		t.Errorf("the head, on: %q", p)
	}
	press("k2.on") // the other key: this one's off
	if p, q := pressed("effort"), pressed("mode"); p != nil || !slices.Equal(q, []string{"k2.on"}) {
		t.Errorf("switched: %q %q", p, q)
	}
	press("k2.on")
	if q := pressed("mode"); q != nil {
		t.Errorf("the other off: %q", q)
	}
	press("o.u.w")

	// What another session created with the same pick gives its agent.
	launched := func() string {
		t.Helper()
		n := len(k.given())
		if _, err := r.m.Create(bg, api.NewSession{Agent: api.AgentAgy, Cwd: r.cwd, Attach: "o.u.w"}, "网页"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "another launch", func() bool { return len(k.given()) > n })
		return k.given()[n]
	}
	// Not for the preset the session runs with: its head disabled, the pick not given.
	k.mu.Lock()
	k.def = "p0"
	k.mu.Unlock()
	if s := shown("effort"); !strings.Contains(s, "disabled") {
		t.Errorf("another preset: %s", s)
	}
	if p := launched(); p != "" {
		t.Errorf("given for another preset: %q", p)
	}
	// Its preset not known (none kept): taken as it is, the agent's to refuse.
	k.mu.Lock()
	k.def = ""
	k.mu.Unlock()
	if s := shown("effort"); strings.Contains(s, "disabled") {
		t.Errorf("preset not known: %s", s)
	}
	if p := launched(); p != "o.u.w" {
		t.Errorf("preset not known: given %q", p)
	}
	k.mu.Lock()
	k.def = "p1"
	k.mu.Unlock()

	// An executor's own at the place: its, not Iridium's.
	if err := r.m.Attach(id, FromMachine("x"), "effort", map[string]string{"": "<b>x</b>"}); err != nil {
		t.Fatal(err)
	}
	if s := shown("effort"); s != "-" {
		t.Errorf("beside the executor's: %s", s)
	}
	_ = r.m.Attach(id, FromMachine("x"), "effort", nil)

	// Once it has run a turn: none shown, a press refused; the next launch gives none.
	if _, err := r.m.Send(bg, id, "hello", "网页"); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the reply", func(s *api.SessionState) bool {
		return s.Status == api.StatusIdle && s.Last != nil && s.Last.Text == "ok"
	})
	if s := shown("effort"); s != "-" {
		t.Errorf("after a turn: %s", s)
	}
	if _, err := r.m.Press(bg, id, FromIR, "o.u", PressUser{}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("a press after a turn: %v", err)
	}
	// Its agent's own key from then on: what it has pressed (kumo's 存为角色 after a turn).
	if p := pickNow(); p != "" {
		t.Errorf("its pick after a turn, with no key of its agent's: %q", p)
	}
	for _, c := range []struct{ shown, want string }{
		{`<button id="o.u" pressed>Ultra</button><button id="o.u.w"/><button id="o.u.t" pressed/>`, "o.u.t"},
		{`<button id="o.u" pressed>Ultra</button><button id="o.u.w"/><button id="o.u.t"/>`, "o.u"},
		{`<button id="o.u">Ultra</button><button id="o.u.w" pressed/>`, ""},
	} {
		if err := r.m.Attach(id, FromMachine("x"), "effort", map[string]string{"": c.shown}); err != nil {
			t.Fatal(err)
		}
		if p := pickNow(); p != c.want {
			t.Errorf("its agent's key %s: %q, want %q", c.shown, p, c.want)
		}
	}
	_ = r.m.Attach(id, FromMachine("x"), "effort", nil)
	if err := r.m.Stop(bg, id); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the stop", func(s *api.SessionState) bool { return !s.Live })
	n := len(k.given())
	if _, err := r.m.Send(bg, id, "two", "网页"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the second launch", func() bool { return len(k.given()) > n })
	if g := k.given(); g[n] != "" {
		t.Errorf("given again: %q", g)
	}
}
