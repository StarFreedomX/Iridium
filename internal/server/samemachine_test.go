package server

import (
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/machineid"
)

// A computer and a linked Iridium at one machine are told as one (App.Node), by the machine's own ID
// each said: the computer in its hello, the Iridium as it connects. Another machine's, or one two
// Iridiums say, is told of none.
func TestComputerNamesItsMachinesNode(t *testing.T) {
	if machineid.Hash() == "" {
		t.Setenv(machineid.Env, "one-machine")
	}
	a, g := start(t), startBox(t)
	b := g.l
	g.computer()
	rm := pairLink(t, a, b)
	inOnly := func() bool {
		t.Helper()
		var got api.Apps
		b.want(200, "socket", "GET", "/v1/internal/apps", nil, &got)
		i := slices.IndexFunc(got.Apps, func(x api.App) bool { return x.ID == rm.App })
		if i < 0 {
			t.Fatal("no Iridium")
		}
		return got.Apps[i].InOnly
	}
	node := func() string {
		t.Helper()
		var got api.Apps
		b.want(200, "socket", "GET", "/v1/internal/apps", nil, &got)
		i := slices.IndexFunc(got.Apps, func(x api.App) bool { return x.ID == g.id })
		if i < 0 {
			t.Fatal("no computer")
		}
		return got.Apps[i].Node
	}
	for deadline := time.Now().Add(10 * time.Second); node() != rm.App; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the computer's node: %q, want %q (said %q)", node(), rm.App, b.s.st.Kept(machineOf+rm.App))
		}
	}
	if err := b.s.st.Keep(machineOf+rm.App, "elsewhere"); err != nil {
		t.Fatal(err)
	}
	if got := node(); got != "" {
		t.Fatalf("at another machine, its node is %q", got)
	}
	// Two Iridiums at one machine (two accounts of it): neither is it.
	apps := b.s.gate().Access().Endpoints
	second := apps[slices.IndexFunc(apps, func(e gate.EndpointInfo) bool { return e.ID == rm.App })]
	second.ID = "second"
	for _, app := range []string{rm.App, second.ID} {
		if err := b.s.st.Keep(machineOf+app, machineid.Hash()); err != nil {
			t.Fatal(err)
		}
	}
	if got := node(); got != rm.App {
		t.Fatalf("one of them linked here: its node is %q", got)
	}
	if got := b.s.nodesAtComputers(append(apps, second))[g.id]; got != "" {
		t.Fatalf("two Iridiums there, its node is %q", got)
	}
	// Linked both ways, each asks the other; once from a's side alone, b is told nothing is asked of a.
	if inOnly() {
		t.Error("linked both ways, told as one way")
	}
	id, ok := b.s.linkc.Of(rm.App)
	if !ok {
		t.Fatal("b has no link to a")
	}
	if err := b.s.links.Remove(id); err != nil {
		t.Fatal(err)
	}
	if !inOnly() {
		t.Error("linked from a alone, not told so")
	}
}
