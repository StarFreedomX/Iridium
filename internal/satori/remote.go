package satori

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Channels another Iridium shares (docs/node.md "目标", docs/link.md "共享"): their ids here are
// "<node>/<id>" (channel_id, guild_id). A call that names one goes to that Iridium (Forwarder),
// which answers it as its own Satori does (Call) for the link; the lists here have its channels
// and groups after this one's own (Remotes); its events come over the link (Follow there, Put
// here).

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

// Forwarded is an event as it crosses to another Iridium (Follow): its sn here, the channel it
// is of, to whom of the connections (toAll, toLive, toWhole), whether only of use till the next.
type Forwarded struct {
	SN      int64  `json:"sn"`
	Session string `json:"session"`
	To      int    `json:"to,omitempty"`
	Passing bool   `json:"passing,omitempty"`
	Event   Event  `json:"event"`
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

// Call is method of c with body, as POST /v1/{method} makes it past its headers: what it answers,
// or its refusal (Refusal).
func (s *Service) Call(ctx context.Context, c Caller, method string, body []byte) (any, error) {
	m := methods[method]
	if m == nil {
		return nil, refuse(http.StatusNotFound, "no_such_api", "no API "+method)
	}
	return m(s, ctx, c, body)
}

// Refusal is err as Satori answers it: its status, code and words.
func (s *Service) Refusal(err error) (status int, code, message string) {
	var e *Error
	if errors.As(err, &e) {
		return e.Status, e.Code, e.Message
	}
	status, code = s.b.Fault(err)
	return status, code, err.Error()
}

// Follow sends the events of the outbox after sn (0: from now) that c sees (Backend.Sees), as c
// is told them, till ctx ends or send fails: each one's once, not per login (an event for one
// login alone, or of a member's change, is none of these).
func (s *Service) Follow(ctx context.Context, c Caller, after int64, send func(Forwarded) error) error {
	if after <= 0 || after > s.out.last() {
		after = s.out.last()
	}
	for {
		es, wake := s.out.after(after)
		for _, e := range es {
			after = max(after, e.sn)
			if e.app != "" || e.about || e.ev.Type == "internal" || !s.b.Sees(c, e.session) {
				continue
			}
			if err := send(Forwarded{SN: e.sn, Session: e.session, To: e.to, Passing: e.passing, Event: s.render(e, c.App, c.Login)}); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-wake:
		}
	}
}

// Put keeps f, an event of another Iridium's channel (its ids made this one's), in the outbox,
// for the connections that see that channel.
func (s *Service) Put(f Forwarded) {
	ev := f.Event
	ev.SN = 0
	s.out.add(entry{at: time.Now(), session: f.Session, ev: ev, to: f.To, passing: f.Passing})
}
