package relay

import (
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Whose a turn Iridium begins on its own is counted to (kumo, 2026-12-07): a person, never
// Iridium. The author of the newest person's message among the channel's words it is given (ones
// its agent had not seen); else the person who opened its session (or whose agent started it);
// else the owner. Only the count: its words stay Iridium's (From), and what its agent's ir may do
// in it stays as the turn's origin has it.

// iridiums: from (SendAs') is Iridium's own words: not an agent's it passes on ("@<nick>"), whose
// turn is the run's (Link.Origin).
func iridiums(from string) bool {
	t, tag, _ := strings.Cut(from, "\x1f")
	return (t == api.SystemID || t == "Iridium" || t == "") && !strings.HasPrefix(tag, "@")
}

// newestPerson is the author of the newest person's message of ch after seen, up to seq.
func (r *Relay) newestPerson(ch string, seen, seq int64) (gate.Identity, bool) {
	rows, err := r.log.Between(ch, seen, seq+1, 2000)
	if err != nil {
		return gate.Identity{}, false
	}
	for i := len(rows) - 1; i >= 0; i-- {
		m := rows[i]
		if m.Kind != channel.KindUser || m.D.Writing {
			continue
		}
		if _, agent := store.SessionOfMember(m.Author); agent {
			continue
		}
		if o, ok := r.host.Person(m.Author); ok {
			return o, true
		}
	}
	return gate.Identity{}, false
}

// payerOf is whom a turn of session to that Iridium begins is counted to: person if known, else
// its opener, else the owner.
func (r *Relay) payerOf(to string, person *gate.Identity) gate.Identity {
	if person != nil {
		return *person
	}
	if o, ok := r.host.Opener(to); ok {
		return o
	}
	return r.host.Owner()
}
