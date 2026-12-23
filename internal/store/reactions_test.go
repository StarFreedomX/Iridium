package store

import "testing"

// A message taken back: no words, not found, its reactions and the marks on it gone, its ref
// kept (not read in again) and listed as recalled.
func TestRecallChannelMessage(t *testing.T) {
	s, _ := open(t)
	seq, _, err := s.AddChannelMessage(ChannelMessage{Channel: "c", Author: "kumo", Kind: "user", Text: "secret words", Ref: "in-1"})
	if err != nil {
		t.Fatal(err)
	}
	other, _, _ := s.AddChannelMessage(ChannelMessage{Channel: "c", Author: "kumo", Kind: "user", Text: "secret too", Ref: "in-2"})
	_, _ = s.AddReaction(Reaction{Channel: "c", Seq: seq, Emoji: "👍", Member: "bob"})
	if err := s.AddChannelAt("c", "ir_web/bob", seq, false); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.RecallChannelMessage("c", seq, "kumo"); err != nil || !ok {
		t.Fatalf("recall: %v %v", ok, err)
	}
	if ok, _ := s.RecallChannelMessage("c", seq, "kumo"); ok {
		t.Error("recalled twice")
	}
	m, ok, _ := s.ChannelMessage("c", seq)
	if !ok || !m.Gone || m.Text != "" || m.Ref != "in-1" {
		t.Errorf("the row: %+v", m)
	}
	if found, _ := s.SearchChannelMessages("c", "secret", 0, -1, 10); len(found) != 1 || found[0].Seq != other {
		t.Errorf("found: %+v", found)
	}
	if by, _ := s.Reactions("c", []int64{seq}); len(by[seq]) != 0 {
		t.Errorf("reactions stayed: %+v", by)
	}
	if ats, _ := s.ChannelAts("ir_web/bob"); len(ats) != 0 {
		t.Errorf("the mark stayed: %+v", ats)
	}
	refs, latest, err := s.RecalledRefs("c")
	if err != nil || !refs["in-1"] || refs["in-2"] || latest == 0 {
		t.Errorf("refs: %v %d %v", refs, latest, err)
	}
	if rs, _ := s.Recalls("c", 0); len(rs) != 1 || rs[0].Seq != seq || rs[0].By != "kumo" {
		t.Errorf("recalls: %+v", rs)
	}
	if rs, _ := s.Recalls("c", rs0At(s)); len(rs) != 0 {
		t.Errorf("recalls after: %+v", rs)
	}
	if chs, _ := s.RecalledChannels(); !chs["c"] || len(chs) != 1 {
		t.Errorf("channels: %v", chs)
	}
	// Read in again from its ref: not a new message.
	if n, added, _ := s.AddChannelMessage(ChannelMessage{Channel: "c", Author: "kumo", Kind: "user", Text: "secret words", Ref: "in-1"}); added || n != seq {
		t.Errorf("again: %d %v", n, added)
	}
}

func rs0At(s *Store) int64 {
	rs, _ := s.Recalls("c", 0)
	return rs[0].At
}
