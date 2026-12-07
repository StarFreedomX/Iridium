package server

import (
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

// relayHost is the server as the relay asks it (relay.Host): what the middle layer needs of the
// rest of Iridium.
type relayHost struct{ s *Server }

var _ relay.Host = relayHost{}

func (h relayHost) TakeHints(id string) ([]string, bool) { return h.s.m.TakeHints(id) }
func (h relayHost) ChannelName(ch string) string         { return h.s.channelName(ch) }
func (h relayHost) Title(ch string) string               { return h.s.m.Called(ch) }
func (h relayHost) Mask(text string) string              { return h.s.MaskText(text) }
func (h relayHost) OwnName() string                      { return h.s.ownName() }
func (h relayHost) TriggerWords(on []api.Trigger) string { return h.s.triggerWords(on) }
func (h relayHost) OnText(ts []api.Trigger) string       { return h.s.onText(ts) }
func (h relayHost) UnnoteInput(input string)             { h.s.unnoteInput(input) }
func (h relayHost) Spawned(id string) *api.Spawned       { return h.s.spawnedOf(id) }
func (h relayHost) TellIn(id, ch string) bool            { return h.s.tellIn(id, ch) }
func (h relayHost) ReadsChanged(ch string)               { h.s.readsChanged(ch) }

// HasIR: session id's agent has an ir that reaches this Iridium: one hosted here, or one another
// Iridium runs that sends its ir on here in the turns this one calls (sessions.TakesIr).
func (h relayHost) HasIR(id string) bool {
	if h.s.m.HasIR(id) {
		return true
	}
	app := h.s.far.Far(id)
	return app != "" && h.s.far.Remote(app).Gives(sessions.TakesIr)
}

func (h relayHost) EndpointName(id string) string {
	info, _ := h.s.gate().Endpoint(id)
	return info.Name
}

func (h relayHost) Far(id string) (string, bool) {
	r, ok := h.s.farOf(id)
	return r.App, ok
}

func (h relayHost) NoteInput(id, input string, o gate.Identity)          { h.s.noteInput(id, input, o) }
func (h relayHost) CallBy(c session.Call, o *gate.Identity) session.Call { return h.s.callBy(c, o) }

func (h relayHost) SaidOrigin(id string) (gate.Identity, bool) { return h.s.saidOrigin(id) }
func (h relayHost) Owner() gate.Identity                       { return h.s.ownerIdentity() }

func (h relayHost) Names(ch string, seq int64, text, author string) []string {
	return h.s.names(ch, seq, text, author)
}

func (h relayHost) Unnames(ch string, seq int64, members []string) { h.s.unnames(ch, seq, members) }

func (h relayHost) Heard(ch string, seq int64, text, member, name string, lk relay.Link) {
	h.s.heard(ch, seq, text, member, name, lk)
}

// Settled waits till what the agents said before is written (satori.Channels).
func (b satoriBackend) Settled(wait time.Duration) { b.s.relay.Settled(wait) }
