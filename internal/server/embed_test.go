package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/route"
)

func TestEmbedFailureNotesAgent(t *testing.T) {
	l := start(t)
	sess := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "hi"})

	missing := filepath.Join(l.work, "does-not-exist.html")
	got := l.s.embedSaid(sess, "", "Preview:\n![demo]("+missing+")")
	if !strings.Contains(got, "![demo]("+missing+")") {
		t.Fatalf("missing file should stay unlinked: %q", got)
	}

	led, ok := l.s.st.SessionLedger(sess)
	if !ok {
		t.Fatalf("expected session ledger for %s", sess)
	}
	found := false
	for _, n := range led.Notes {
		if strings.Contains(n, missing) && strings.Contains(n, "file not found") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected embed-failed note in ledger, got %v", led.Notes)
	}

	// Standalone backticked real file embeds cleanly and produces no failure note.
	realFile := filepath.Join(l.work, "ok.html")
	if err := os.WriteFile(realFile, []byte("<h1>ok</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	got2 := l.s.embedSaid(sess, "", "`![demo]("+realFile+")`")
	if !strings.HasPrefix(got2, "![demo](ir:") || strings.Contains(got2, "`") {
		t.Fatalf("standalone backticked real file should embed: %q", got2)
	}
}

// A far agent's reply, said while the Iridium that runs it told nobody (its restart), is in its
// record by path: posted later from there, its picture is linked all the same (kumo, 2026-12-23).
func TestMissedFarReplyEmbeds(t *testing.T) {
	t.Parallel()
	r := newFarRig(t)
	// Not there yet as it is said, so that no link of it is kept in the record.
	pic := filepath.Join(r.b.work, "late.txt")
	shown := "![pic](" + place.Join(place.At("", r.b.s.ownName()), pic) + ")"
	other := r.b.create(200, "web", api.NewSession{Cwd: place.Join(place.At("", r.b.s.ownName()), r.b.work)})
	r.b.want(200, "web", "POST", "/v1/internal/channels/"+other+"/members", api.NewMember{Session: r.far, On: channel.EveryoneOn}, nil)
	r.b.send("web", other, api.Send{Text: "look " + shown})
	r.b.waitSaid("web", other, "ok: #", shown)
	r.b.noCalls(r.far) // else that call is the one missed below
	r.b.idle(r.far)    // its state comes after its turn's end
	r.b.settled(r.far)
	if err := os.WriteFile(pic, []byte("here now"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.b.s.embeds.Delete(r.far) // as a new process
	r.b.s.route.Add(route.Call{Session: r.far, Channel: r.ch, Seq: 1})
	r.b.reopenCalls()
	r.b.s.relay.SettleMissed()
	st, err := r.b.s.ss.State(r.far)
	if err != nil {
		t.Fatal(err)
	}
	r.b.s.relay.ObserveState(*st) // as the one that runs it says once connected
	r.b.waitSaid("web", r.ch, "ok: #", "look ![pic](ir:")
}
