package satori

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Channels another Iridium shares (docs/link.md "重新设计"): their ids here are "<node>/<id>"
// (channel_id, guild_id). A call that names one goes to that Iridium (Forwarder), which answers it
// by its own Satori over this one's link there; the lists here have its channels and groups after
// this one's own (Remotes); its events come by the link's event stream (Put here).

// Forwarder is a Backend that sends a call naming another Iridium's channel or group there: the
// call's body with the node taken off its ids, the answer with the node put on them.
type Forwarder interface {
	Forward(ctx context.Context, c Caller, node, method string, body []byte) (json.RawMessage, error)
}

// Remotes is a Backend that lists the channels and groups other Iridiums share, for c, after
// this one's own (each Iridium asked at most a few seconds; one not connected, as last known).
type Remotes interface {
	RemoteChannels(ctx context.Context, c Caller, all bool) []Channel
	RemoteGuilds(ctx context.Context, c Caller) []Guild
}

// remoteOf is the node a call's body names (channel_id or guild_id "<node>/<id>"), and the body
// with it taken off; ok false: it names none.
func remoteOf(body []byte) (node string, out []byte, ok bool, err error) {
	var m map[string]json.RawMessage
	if len(strings.TrimSpace(string(body))) == 0 || json.Unmarshal(body, &m) != nil {
		return "", body, false, nil
	}
	for _, k := range []string{"channel_id", "guild_id"} {
		var id string
		if json.Unmarshal(m[k], &id) != nil || strings.HasPrefix(id, FolderPrefix) {
			continue
		}
		n, rest, cut := strings.Cut(id, "/")
		if !cut {
			continue
		}
		if n == "" || rest == "" || node != "" && n != node {
			return "", nil, false, bad(k + ": <node>/<id>, of one node")
		}
		node = n
		m[k], _ = json.Marshal(rest)
	}
	if node == "" {
		return "", body, false, nil
	}
	out, _ = json.Marshal(m)
	return node, out, true, nil
}

// forward is call method with body of c sent where the body names, if it names another
// Iridium's channel or group: done, its answer.
func (s *Service) forward(ctx context.Context, c Caller, method string, body []byte) (out json.RawMessage, done bool, err error) {
	f, ok := s.b.(Forwarder)
	if !ok {
		return nil, false, nil
	}
	node, body, ok, err := remoteOf(body)
	if err != nil || !ok {
		return nil, err != nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err = f.Forward(ctx, c, node, method, body)
	return out, true, err
}

// Put keeps ev, an event of another Iridium's channel (session: its id here, "<node>/<id>"; its
// ids made this one's), in the outbox, for the connections that see that channel (Sees).
func (s *Service) Put(session string, ev Event) {
	ev.SN = 0
	s.out.add(entry{at: time.Now(), session: session, ev: ev})
}
