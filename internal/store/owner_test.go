package store

import (
	"path/filepath"
	"testing"
)

// The host's "local" as a store before 0.2.115 had it (the main instance's, 2026-12-07): split by
// what it meant; Iridium's turns counted to a person; run again, nothing changes.
func TestMergeLocal(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "iridium.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const owner, mapo = "rfyqxjtgnatuqqrh", "fl4hoco224keg746"
	x := func(q string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	at := int64(1796616000000)
	for _, ch := range []string{"c1", "c2"} {
		x(`INSERT INTO channels (id, creator, created_at) VALUES (?, 'local', ?)`, ch, at)
	}
	// c1: the host one of all ir_web's (dropped); c2: the host alone, a nick of its own (kept, the owner's).
	x(`INSERT INTO channel_members (channel, member, joined_at) VALUES ('c1', 'local/*', ?), ('c1', 'ir_web/*', ?), ('c1', 'agent:s1', ?)`, at, at, at)
	x(`INSERT INTO channel_members (channel, member, nick, joined_at) VALUES ('c2', 'local/*', 'boss', ?), ('c2', 'agent:s2', '', ?)`, at, at)
	msg := func(ch string, seq int64, author, kind, origin string) {
		x(`INSERT INTO channel_messages (channel, seq, author, kind, text, origin, at) VALUES (?, ?, ?, ?, 'x', ?, ?)`, ch, seq, author, kind, origin, at+seq)
	}
	msg("c1", 1, mapo, "user", mapo)       // 麻婆豆腐 posts
	msg("c1", 2, "iridium", "note", "")    // kumo invites s1: Iridium's line
	msg("c1", 3, "agent:s1", "said", "")   // its greeting
	msg("c1", 4, owner, "user", owner)     // kumo: 继续
	msg("c2", 1, "local", "user", "local") // the host's words
	// s1: greeted (Iridium's, given c1 to #2), kumo's 继续 joins that turn; its usage then; a
	// second turn kumo began.
	in := func(id, session, terminal, tag string, when int64) {
		if err := s.AddInput(Input{ID: id, Session: session, Terminal: terminal, Tag: tag, Text: "x", State: "sent", Created: when}); err != nil {
			t.Fatal(err)
		}
	}
	inj := func(session, ch, input string, seq int64) {
		if err := s.AddInjection(Injection{Session: session, Channel: ch, Input: input, Seq: seq, At: at, Record: "{}"}); err != nil {
			t.Fatal(err)
		}
	}
	use := func(terminal, session string, when int64) {
		x(`INSERT INTO usage (at, terminal, session, agent, model, input, output, cache_read, cache_write) VALUES (?, ?, ?, 'claude', 'm', 10, 1, 0, 0)`, when, terminal, session)
	}
	in("g1", "s1", "local", "Iridium", at+10)
	inj("s1", "c1", "g1", 2)
	in("k1", "s1", owner, "kumo", at+20)
	inj("s1", "c1", "k1", 4)
	use(owner, "s1", at+30) // the greeting's turn, counted to kumo (who joined it)
	in("k2", "s1", owner, "kumo", at+40)
	use(owner, "s1", at+50) // kumo's own: stays
	// s2: the host's own words (the owner's); a relay of Iridium's with no channel (its opener's).
	in("h1", "s2", "local", "本机", at+10)
	use("local", "s2", at+20)
	in("i1", "s2", "Iridium", "", at+30)
	use("Iridium", "s2", at+40)
	x(`INSERT INTO openers (session, terminal, at) VALUES ('s2', 'opener1', ?)`, at)

	rep, err := s.MergeLocal(owner, "kumo")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(rep)
	var got []string
	rows, _ := s.db.Query(`SELECT terminal FROM usage ORDER BY id`)
	for rows.Next() {
		var w string
		rows.Scan(&w)
		got = append(got, w)
	}
	rows.Close()
	if want := []string{mapo, owner, owner, "opener1"}; len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Errorf("usage counted to %v, want %v", got, want)
	}
	one := func(q string, args ...any) string {
		var v string
		if err := s.db.QueryRow(q, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return v
	}
	if n := one(`SELECT COUNT(*) FROM channel_members WHERE channel = 'c1'`); n != "2" {
		t.Errorf("c1 members: %s", n)
	}
	if m := one(`SELECT member || ' ' || nick FROM channel_members WHERE channel = 'c2' AND member LIKE 'ir_web/%'`); m != "ir_web/"+owner+" boss" {
		t.Errorf("c2's host row: %q", m)
	}
	if a := one(`SELECT author || ' ' || origin FROM channel_messages WHERE channel = 'c2' AND seq = 1`); a != owner+" "+owner {
		t.Errorf("the host's words: %q", a)
	}
	if a := one(`SELECT author FROM channel_messages WHERE channel = 'c1' AND seq = 2`); a != "system" {
		t.Errorf("Iridium's line: %q", a)
	}
	for id, want := range map[string]string{"g1": "system", "i1": "system", "h1": owner, "k1": owner} {
		if got := one(`SELECT terminal FROM inputs WHERE id = ?`, id); got != want {
			t.Errorf("input %s from %q, want %q", id, got, want)
		}
	}
	if c := one(`SELECT creator FROM channels WHERE id = 'c1'`); c != owner {
		t.Errorf("creator: %q", c)
	}
	if left, err := s.LocalLeft(); err != nil || len(left) != 0 {
		t.Errorf("left: %v %v", left, err)
	}
	if rep, err := s.MergeLocal(owner, "kumo"); err != nil || rep.Total() != 0 {
		t.Errorf("again: %v %v", rep, err)
	}
}
