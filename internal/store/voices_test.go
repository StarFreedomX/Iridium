package store

import (
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/ident"
)

// Who spoke in a channel: people alone, each once, those before the first read and after it.
func TestVoices(t *testing.T) {
	s, _ := open(t)
	kumo, otae, agent := ident.PersonOf(s.Node(), "kumo"), ident.PersonOf(s.Node(), "otae"), ident.AgentOf(s.Node(), "a1")
	say := func(ch, who, kind string) {
		t.Helper()
		if _, _, err := s.AddChannelMessage(ChannelMessage{Channel: ch, Author: who, Kind: kind, Text: "x", At: 1}); err != nil {
			t.Fatal(err)
		}
	}
	want := func(ch string, who ...string) {
		t.Helper()
		got, err := s.Voices(ch)
		if err != nil || !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(who))) {
			t.Errorf("voices of %s: %v %v, want %v", ch, got, err, who)
		}
	}
	say("a", kumo, "user")
	say("a", kumo, "user")
	say("a", agent, "said")
	say("b", otae, "user")
	want("a", kumo)
	say("a", otae, "user")
	say("c", kumo, "user")
	want("a", kumo, otae)
	want("b", otae)
	want("c", kumo)
	want("none")
}
