package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestEmbedFailureNotesAgent(t *testing.T) {
	l := start(t)
	sess := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "hi"})

	missing := filepath.Join(l.work, "does-not-exist.html")
	got := l.s.embedSaid(sess, "Preview:\n![demo]("+missing+")")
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
	got2 := l.s.embedSaid(sess, "`![demo]("+realFile+")`")
	if !strings.HasPrefix(got2, "![demo](ir:") || strings.Contains(got2, "`") {
		t.Fatalf("standalone backticked real file should embed: %q", got2)
	}
}
