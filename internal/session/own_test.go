package session

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/platform"
)

func groupRig(t *testing.T) *rig {
	return newRig(t, nil)
}

// row is session id as the list has it.
func (r *rig) row(id string) api.Session {
	r.t.Helper()
	l, err := r.m.List(bg)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, s := range l {
		if s.ID == id {
			return s
		}
	}
	r.t.Fatalf("%s not listed", id)
	return api.Session{}
}

// A session a person opened is own: one Iridium opened through a create (an opener noted); one an
// agent started (ir new, its launcher noted) only once taken out from under it, by its own
// folder's group put by hand. An agent's ir new --workspace does not take it out.
func TestOwn(t *testing.T) {
	t.Parallel()
	r := groupRig(t)
	opened, _ := r.m.Create(bg, api.NewSession{Cwd: r.cwd}, "网页")
	taken, _ := r.m.Create(bg, api.NewSession{Cwd: r.cwd}, "网页") // as a take-up: no opener
	if err := r.store.SetOpener(opened, "local"); err != nil {
		t.Fatal(err)
	}
	if !r.row(opened).Own || r.row(taken).Own {
		t.Errorf("own: opened %v, no opener %v", r.row(opened).Own, r.row(taken).Own)
	}
	sub := filepath.Join(r.cwd, "sub")
	os.MkdirAll(sub, 0o700)
	ws, err := r.store.AddWorkspace("elsewhere", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	child, _ := r.m.Create(bg, api.NewSession{Cwd: sub, Caller: opened}, "ir:"+opened)
	placed, _ := r.m.Create(bg, api.NewSession{Cwd: sub, Caller: opened, Workspace: ws}, "ir:"+opened)
	for _, id := range []string{child, placed} {
		r.store.SetOpener(id, "local") // the HTTP create notes one for an agent's ir new too
		if s := r.row(id); s.Own || s.Launcher != opened {
			t.Errorf("%s: own %v, launcher %q", id, s.Own, s.Launcher)
		}
	}
	if s := r.row(placed); s.Workspace != ws {
		t.Errorf("--workspace: in %d, want %d", s.Workspace, ws)
	}
	if err := r.m.Detach(bg, placed); err != nil {
		t.Fatal(err)
	}
	s := r.row(placed)
	w, _ := r.store.Workspace(s.Workspace)
	over, _ := r.store.Overlays()
	if !s.Own || w.Path != r.cwd || !over[placed].Manual {
		t.Errorf("detached: own %v, in %q (manual %v), want %q", s.Own, w.Path, over[placed].Manual, r.cwd)
	}
	if r.row(child).Own {
		t.Error("its sibling taken out too")
	}
}

// Archiving a session archives what hangs under it, all the way down, and brings it back with it;
// one taken out from under it stays as it is.
func TestArchiveTree(t *testing.T) {
	t.Parallel()
	r := groupRig(t)
	create := func(caller string) string {
		t.Helper()
		from := "网页"
		if caller != "" {
			from = "ir:" + caller
		}
		id, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Caller: caller}, from)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	top := create("")
	child := create(top)
	grand, out := create(child), create(top)
	if err := r.m.Detach(bg, out); err != nil {
		t.Fatal(err)
	}
	if err := r.store.SetAgentCalled(child, "Rin"); err != nil {
		t.Fatal(err)
	}
	if err := r.m.ArchiveTree(bg, top, true); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{top, child, grand} {
		r.waitState(id, "archived, stopped", func(s *api.SessionState) bool { return s.Archived && !s.Live })
	}
	if r.row(out).Archived {
		t.Error("the one taken out archived too")
	}
	if err := r.store.SetAgentCalled(out, "rin"); err != nil {
		t.Fatal(err)
	}
	// The active owner wins. Two returning members can also share an old name.
	if err := r.store.SetAgentCalled(top, "Kai"); err != nil {
		t.Fatal(err)
	}
	if err := r.store.SetAgentCalled(grand, "kai"); err != nil {
		t.Fatal(err)
	}
	if err := r.m.ArchiveTree(bg, top, false); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{top, child, grand} {
		if r.row(id).Archived {
			t.Errorf("%s still archived", id)
		}
	}
	names, err := r.store.AgentNames()
	if err != nil || names[child] != "" || names[out] != "rin" || names[top] != "Kai" || names[grand] != "" {
		t.Fatalf("names after restoring tree: %v, %v", names, err)
	}
	// The child alone: its own goes with it, its launcher stays.
	if err := r.m.ArchiveTree(bg, child, true); err != nil {
		t.Fatal(err)
	}
	if !r.row(grand).Archived || r.row(top).Archived {
		t.Errorf("the child archived: grand %v, top %v", r.row(grand).Archived, r.row(top).Archived)
	}
}

// The page's fixtures (web/test/logic.test.ts reads the same): what stands where, so what is
// listed, is the page's.
func TestStanding(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("testdata", "standing.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name       string
		Workspaces []api.Workspace
		Sessions   []api.Session
		Rows       []string
		Hung       map[string][]string
		Groups     []int64
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		roots := map[int64]string{}
		for _, w := range c.Workspaces {
			roots[w.ID] = w.Path
		}
		st := standOf(c.Sessions, roots)
		var rows []string
		for _, s := range c.Sessions {
			if st.rows[s.ID] {
				rows = append(rows, s.ID)
			}
		}
		groups := slices.Sorted(maps.Keys(st.groups))
		if !slices.Equal(rows, c.Rows) || !maps.EqualFunc(st.hung, c.Hung, slices.Equal) || !slices.Equal(groups, c.Groups) {
			t.Errorf("%s: rows %v hung %v groups %v, want %v %v %v", c.Name, rows, st.hung, groups, c.Rows, c.Hung, c.Groups)
		}
		hung := map[string]bool{}
		for _, h := range st.hung {
			for _, id := range h {
				hung[id] = true
			}
		}
		for _, s := range c.Sessions {
			if got, want := listed(c.Sessions, roots, s.ID), s.Archived && (s.Computer == "" || s.Own) || st.rows[s.ID] || hung[s.ID] || s.Subagent && listed(c.Sessions, roots, s.Parent); got != want {
				t.Errorf("%s: %s listed %v, want %v", c.Name, s.ID, got, want)
			}
		}
	}
}

// Whose an agent is, as work is shared out: who opened it, down the chain of agents; written as
// Options.Person has it.
func TestPerson(t *testing.T) {
	t.Parallel()
	r := groupRig(t)
	opened, _ := r.m.Create(bg, api.NewSession{Cwd: r.cwd}, "")
	child, _ := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Caller: opened}, "ir:"+opened)
	none, _ := r.m.Create(bg, api.NewSession{Cwd: r.cwd}, "")
	const kumo = "mtpequv7ss2tfzzv/rfyqxjtgnatuqqrh"
	_ = r.store.SetOpener(opened, kumo)
	_ = r.store.SetOpener(child, ident.AgentPrefix+opened)
	for id, want := range map[string]string{opened: kumo, child: kumo, none: ""} {
		if got := r.m.person(id); got != want {
			t.Errorf("person %q, want %q", got, want)
		}
	}
	r.m.o.Person = func(who string) string { return strings.TrimPrefix(who, "mtpequv7ss2tfzzv/") }
	if got := r.m.person(child); got != "rfyqxjtgnatuqqrh" {
		t.Errorf("person %q", got)
	}
}

// whoLauncher notes whose each unit is as it starts.
type whoLauncher struct {
	platform.Launcher
	who chan string
}

func (l whoLauncher) Start(ctx context.Context, u platform.Unit) error {
	l.who <- u.For
	return l.Launcher.Start(ctx, u)
}

// An agent is its opener's from its first start on.
func TestStartedFor(t *testing.T) {
	t.Parallel()
	who := make(chan string, 8)
	r := newRig(t, func(_ *config.Config, o *Options) { o.Launcher = whoLauncher{o.Launcher, who} })
	if _, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "hello", Opener: "n/kumo"}, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-who:
		if got != "n/kumo" {
			t.Errorf("started for %q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("not started")
	}
}
