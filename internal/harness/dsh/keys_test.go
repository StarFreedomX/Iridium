package dsh

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

func ultraKey(preset string) api.Attached {
	return api.Attached{
		Place:   "effort",
		Content: map[string]string{"zh": `<button id="omd.ultra">Ultra</button>`, "en": `<button id="omd.ultra">Ultra</button>`},
		Presets: []string{preset},
	}
}

func waitKeys(t *testing.T, ch *Channel, want func([]api.Attached) bool) []api.Attached {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		got := ch.StartKeys()
		if want(got) {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("StartKeys() = %+v", got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStartKeys(t *testing.T) {
	hub := &remote.Hub{}
	ch := New(Options{Remote: hub, Logf: t.Logf})
	defer ch.Close()
	none := func(string, json.RawMessage) (any, error) {
		return nil, &wire.Error{Code: wire.CodeUnsupported, Message: "no"}
	}
	local := dialFakeInproc(t, hub, true, remote.LocalExecID, none)
	far := dialFakeInproc(t, hub, false, "far", none)
	ctx := context.Background()

	if err := local.Notify(ctx, eventDesktopConfig, DesktopConfigEvent{Keys: []api.Attached{ultraKey("coding")}}); err != nil {
		t.Fatal(err)
	}
	if err := far.Notify(ctx, eventDesktopConfig, DesktopConfigEvent{Keys: []api.Attached{ultraKey("omd")}}); err != nil {
		t.Fatal(err)
	}
	got := waitKeys(t, ch, func(k []api.Attached) bool { return len(k) == 1 })
	if got[0].Place != "effort" || got[0].Presets[0] != "coding" || got[0].Content["en"] == "" {
		t.Fatalf("this computer's keys: %+v", got)
	}
	// A copy: changing it changes nothing kept.
	got[0].Presets[0] = "x"
	got[0].Content["en"] = ""
	if again := ch.StartKeys(); again[0].Presets[0] != "coding" || again[0].Content["en"] == "" {
		t.Fatalf("StartKeys not a copy: %+v", again)
	}
	// A config without keys drops them (OMD unloaded): another computer's were never taken (dsh is
	// driven on this one alone), so none are left.
	if err := local.Notify(ctx, eventDesktopConfig, DesktopConfigEvent{DesktopPath: "/x"}); err != nil {
		t.Fatal(err)
	}
	waitKeys(t, ch, func(k []api.Attached) bool { return k == nil })
	far.Close()
}

// desktop.config is taken once, here: its switch reaches discovery (SetSync) in the order told,
// from this computer's executor alone; a config without it leaves it as it is.
func TestDesktopConfigSync(t *testing.T) {
	hub := &remote.Hub{}
	got := make(chan bool, 8)
	ch := New(Options{Remote: hub, Logf: t.Logf, SetSync: func(on bool) { got <- on }})
	defer ch.Close()
	none := func(string, json.RawMessage) (any, error) {
		return nil, &wire.Error{Code: wire.CodeUnsupported, Message: "no"}
	}
	local := dialFakeInproc(t, hub, true, remote.LocalExecID, none)
	far := dialFakeInproc(t, hub, false, "far", none)
	defer far.Close()
	ctx := context.Background()
	on, off := true, false
	for _, c := range []struct {
		conn *wire.Conn
		cfg  DesktopConfigEvent
	}{
		{far, DesktopConfigEvent{SyncNewSessions: &on}},
		{local, DesktopConfigEvent{SyncNewSessions: &on}},
		{local, DesktopConfigEvent{DesktopPath: "/x"}},
		{local, DesktopConfigEvent{SyncNewSessions: &off}},
		{local, DesktopConfigEvent{SyncNewSessions: &on}},
	} {
		if err := c.conn.Notify(ctx, eventDesktopConfig, c.cfg); err != nil {
			t.Fatal(err)
		}
	}
	var seen []bool
	for len(seen) < 3 {
		select {
		case v := <-got:
			seen = append(seen, v)
		case <-time.After(2 * time.Second):
			t.Fatalf("SetSync calls %v, want [true false true]", seen)
		}
	}
	if seen[0] != true || seen[1] != false || seen[2] != true {
		t.Fatalf("SetSync calls %v, want [true false true]", seen)
	}
	select {
	case v := <-got:
		t.Fatalf("one SetSync more (%v): another computer's config taken", v)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestDefaultPresetFromCache(t *testing.T) {
	ch := New(Options{})
	defer ch.Close()
	if d := ch.DefaultPreset(); d != "" {
		t.Fatalf("nothing kept: %q", d)
	}
	ch.presetMu.Lock()
	ch.presets = &presetList{at: time.Now().Add(-time.Hour), def: "coding"}
	ch.presetMu.Unlock()
	if d := ch.DefaultPreset(); d != "coding" {
		t.Fatalf("DefaultPreset() = %q (kept, though old)", d)
	}
}
