package store

import (
	"path/filepath"
	"strings"
	"testing"
)

// What a stop left being written or running is unmarked at the next start, off a small index: a
// start reads no other message (3.7 s of one, 68,000 messages not in the disk's cache, 2026-12-24).
func TestSettleLiveMessages(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, c := range []struct{ data, want string }{
		{`{"input":"a","writing":true}`, `{"input":"a"}`},
		{`{"work":{"start":1,"running":true}}`, `{"work":{"start":1}}`},
		{`{"writing":true,"work":{"start":1,"running":true}}`, `{"work":{"start":1}}`},
		{`{"work":{"start":1,"end":2}}`, `{"work":{"start":1,"end":2}}`},
		{``, ``},
	} {
		if _, err := s.db.Exec(`INSERT INTO channel_messages (channel, seq, author, kind, text, data, at) VALUES ('c', ?, 'a', 'agent', '', ?, 1)`, i+1, c.data); err != nil {
			t.Fatal(err)
		}
		if err := s.SettleLiveMessages(); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := s.db.QueryRow(`SELECT data FROM channel_messages WHERE seq = ?`, i+1).Scan(&got); err != nil || got != c.want {
			t.Errorf("%s settled: %s (%v), want %s", c.data, got, err, c.want)
		}
	}
	var id, parent, unused int
	var plan string
	if err := s.db.QueryRow(`EXPLAIN QUERY PLAN `+settleLive).Scan(&id, &parent, &unused, &plan); err != nil || !strings.Contains(plan, "USING INDEX channel_messages_live") {
		t.Errorf("plan: %q (%v)", plan, err)
	}
}
