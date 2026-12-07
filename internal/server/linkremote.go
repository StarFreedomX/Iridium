package server

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Channels across a Link (docs/link.md "重新设计"): each Iridium is an app at the other, its
// agents and people logins of that app there, one each, made as they first speak and approved at
// once (gate.ApprovesLogin). The side that shares folder groups (A) holds such a login to the
// groups its link to the other shares, at its entry (linkOf); the other (B) calls A's Satori over
// its own link to A as the login of the one who asks (Forward, link.Client), and has A's events
// by that link's event stream (remoteEvent). At B, A's channels and groups are "<node>/<id>" (node:
// A's app ID at B); B keeps their rows and its people's read places.

// ---- A: another Iridium's logins here ----

// linkSatoriMay are the Satori methods another Iridium's logins may call here: reading the
// channels and groups shared with it, words and reactions in them, their own login. No channel
// made, changed or taken away, no file sent. Every other is refused at the entry.
var linkSatoriMay = map[string]bool{
	"channel.get": true, "channel.list": true, "guild.get": true, "guild.list": true,
	"guild.member.get": true, "guild.member.list": true,
	"message.create": true, "message.get": true, "message.list": true, "message.update": true, "message.delete": true,
	"reaction.create": true, "reaction.delete": true, "reaction.clear": true, "reaction.list": true,
	"login.get": true,
}

// linkOf is the link whose Iridium c is (its app's TOKEN, or a login of it), if any: what that
// link shares is all c enters here.
func (s *Server) linkOf(c caller) (serverlink.Link, bool) {
	if s.links == nil || c.App == "" || c.Host() || c.App == gate.WebApp || c.agent || c.session != "" || c.socket {
		return serverlink.Link{}, false
	}
	return s.links.ByApp(c.App)
}

// isLinkCaller: c is another Iridium's app or one of its logins (linkOf).
func (s *Server) isLinkCaller(c caller) bool {
	_, ok := s.linkOf(c)
	return ok
}

// linkEntry checks a Satori call of method by another Iridium's login at the entry: a method of
// linkSatoriMay, else refused; the person there it is for (_data.for) kept (keepLinkFor). False:
// it was answered.
func (s *Server) linkEntry(w http.ResponseWriter, r *http.Request, method string) bool {
	if !strings.Contains(method, ".") || strings.Contains(method, "/") {
		return true // the event stream, meta: as any app's
	}
	c := callerOf(r)
	if _, ok := s.linkOf(c); !ok {
		return true
	}
	if !linkSatoriMay[method] {
		refuse(w, http.StatusForbidden, "no_permission", method+": not for another Iridium")
		return false
	}
	if c.Login == "" || r.Body == nil {
		return true
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		refuse(w, http.StatusBadRequest, "bad_request", "the body: "+err.Error())
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var req struct {
		ChannelID string `json:"channel_id"`
		MessageID string `json:"message_id"`
		Data      struct {
			For *linkFor `json:"for"`
		} `json:"_data"`
	}
	_ = json.Unmarshal(body, &req)
	member := botUser(c.App, c.Login)
	// Only its own words changed or taken back.
	if (method == "message.update" || method == "message.delete") && !s.wrote(req.ChannelID, req.MessageID, member) {
		refuse(w, http.StatusForbidden, "no_permission", "another Iridium changes or takes back only its own words")
		return false
	}
	if req.Data.For != nil {
		s.keepLinkFor(member, *req.Data.For)
	}
	return true
}

// wrote: message id of channel ch (its number, or the input it was sent as) was said by member.
func (s *Server) wrote(ch, id, member string) bool {
	if ch == "" || id == "" || s.ch == nil {
		return false
	}
	m, ok := s.ch.ByRef(ch, id)
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		m, ok = s.ch.Get(ch, n)
	}
	return ok && m.Author == member
}

// linkFor is the person at another Iridium a call of its login was for (_data.for): its ID and
// name there. Kept by login (linkForKey), the latest, with the time.
type linkFor struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	At   int64  `json:"at,omitempty"`
}

func linkForKey(member string) string { return "linkfor:" + member }

// keepLinkFor keeps f as whom member's (a login of another Iridium's) calls are for now.
func (s *Server) keepLinkFor(member string, f linkFor) {
	if f.ID == "" || len(f.ID) > 128 || s.st == nil {
		return
	}
	if r := []rune(f.Name); len(r) > 64 {
		f.Name = string(r[:64])
	}
	was, _ := s.linkForOf(member)
	now := time.Now().UnixMilli()
	if was.ID == f.ID && was.Name == f.Name && now-was.At < time.Minute.Milliseconds() {
		return
	}
	f.At = now
	b, _ := json.Marshal(f)
	if err := s.st.Keep(linkForKey(member), string(b)); err != nil {
		s.logf("server: whom %s calls for: %v", member, err)
	}
}

// linkForOf is whom member's calls were last for (keepLinkFor).
func (s *Server) linkForOf(member string) (linkFor, bool) {
	var f linkFor
	return f, s.st != nil && json.Unmarshal([]byte(s.st.Kept(linkForKey(member))), &f) == nil && f.ID != ""
}

// linkPost says text in channel ch, shared with c's Iridium (link l), as c, one of its logins
// (message.create): its author c's member here ("<app>/<login>"), named as the login is, "-2"
// where one in ch goes by that name (channel.Free); its @ wake the channel's agents as a
// person's words do. Its agent ("agent:<session>") is held to what it has read (o.Seen).
func (s *Server) linkPost(ctx context.Context, c caller, l serverlink.Link, ch, text string, refs []string, o satori.SendOpts) (api.SendReply, error) {
	switch {
	case len(refs) > 0:
		return api.SendReply{}, fmt.Errorf("%w: files are not sent from another Iridium", session.ErrBadRequest)
	case strings.TrimSpace(text) == "":
		return api.SendReply{}, fmt.Errorf("%w: an empty message", session.ErrBadRequest)
	case len(text) > maxSharedSay:
		return api.SendReply{}, fmt.Errorf("%w: a message of at most %d bytes", session.ErrBadRequest, maxSharedSay)
	case c.Login == "":
		return api.SendReply{}, fmt.Errorf("%w: another Iridium speaks as a login", session.ErrBadRequest)
	}
	name := c.Login
	if row, found, _ := s.st.Login(c.App, c.Login); found && row.Name != "" {
		name = row.Name
	}
	if s.ch != nil {
		name = s.ch.Free(ch, name)
	}
	member := botUser(c.App, c.Login)
	agent := strings.HasPrefix(c.Login, "agent:")
	var missed []api.SharedMessage
	if agent {
		var behind bool
		var err error
		missed, behind, err = s.unseenShared(ch, member, name, o.Seen)
		if err != nil {
			return api.SendReply{}, err
		}
		if behind {
			return api.SendReply{}, &relay.BehindError{Text: behindText(missed) + "\n" + sharedLines(missed)}
		}
	}
	node := cmp.Or(s.Tag(c.App), l.Name)
	r, err := s.relay.Post(ctx, relay.Post{Channel: ch, Text: text, Given: text, ID: o.ID, Quote: o.Quote,
		From: session.FromLogin(c.App, c.Login, sourceTag(satori.Caller{AppName: node, LoginName: name})),
		User: satori.User{ID: member, Name: name}, Member: member, By: c.App,
		Origin: gate.Identity{App: c.App, Login: c.Login, Name: name},
		May:    func(string) error { return nil }}) // shared with it: its people and agents wake those here
	if err == nil && agent {
		r.Unseen = sharedLines(missed)
	}
	return r, err
}

// ownLoginProfilePut is PUT /v1/internal/me/logins/{login}/profile {name, avatar?}: an app names
// one of its own logins and gives it a face (base64), by its TOKEN (another Iridium, its agents
// and people as they first speak here: link.Client.Register).
func (s *Server) ownLoginProfilePut(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	info, ok := s.gate().Endpoint(c.App)
	if c.agent || c.App == "" || c.Host() || c.App == gate.WebApp || !ok || info.Kind != gate.KindChannel || s.isComputer(info) {
		forbid(w, errors.New("an app's own TOKEN only"))
		return
	}
	login := r.PathValue("login")
	if _, there, err := s.st.Login(c.App, login); err != nil || !there {
		if err != nil {
			s.error(w, err)
		} else {
			refuse(w, http.StatusUnprocessableEntity, "no_such_login", "no such login: "+login)
		}
		return
	}
	var req struct {
		Name   string `json:"name"`
		Avatar []byte `json:"avatar,omitempty"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.Join(strings.Fields(req.Name), " ")
	if n := []rune(name); len(n) > 64 {
		name = string(n[:64])
	}
	if name != "" {
		if _, err := s.st.RenameLogin(c.App, login, name); err != nil {
			s.error(w, err)
			return
		}
	}
	if len(req.Avatar) > 0 {
		if len(req.Avatar) > 4<<20 {
			refuse(w, http.StatusRequestEntityTooLarge, "too_large", "avatar: at most 4 MB")
			return
		}
		sum := sha256.Sum256(req.Avatar)
		if err := s.st.PutAvatar(loginAvatarKey(c.App, login), req.Avatar, hex.EncodeToString(sum[:6])); err != nil {
			s.fault(w, err)
			return
		}
	}
	s.terminalsChanged()
	go s.botChanged(c.App)
	reply(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- B: what the Iridiums linked here share with this one ----

// remoteWait is how long a list waits for each Iridium linked here at most.
const remoteWait = 3 * time.Second

// remoteID is id as "<node>/<id>", node an Iridium linked here by its app's ID: that app, the
// id there.
func (s *Server) remoteID(id string) (app, rest string, ok bool) {
	app, rest, ok = strings.Cut(id, "/")
	if !ok || rest == "" || strings.HasPrefix(id, satori.FolderPrefix) || s.gate() == nil {
		return "", "", false
	}
	info, found := s.gate().Endpoint(app)
	return app, rest, found && isNode(info)
}

// errSharedGuest: what other Iridiums share is not for this one's guests (docs/node.md "目标").
var errSharedGuest = &access.Denied{Reason: "only the host and ir_web's logins not guests, and agents of their turns, read what linked Iridiums share"}

// Forward makes call method of c with body, of a channel or group of Iridium node (its name, an
// old name or its app ID), there (satori.Forwarder): c one of this Iridium's people not guests,
// or an agent of one's turn (manager), as its own login there (linkLogin); the answer with the
// node put on its ids (fromNode).
func (b satoriBackend) Forward(ctx context.Context, c satori.Caller, node, method string, body []byte) (json.RawMessage, error) {
	s, cl := b.s, callerAs(c)
	if !s.manager(cl) {
		return nil, errSharedGuest
	}
	app, err := s.nodeRef(node)
	if err == nil && app == "" {
		err = fmt.Errorf("%w: %s is this one", errNoNode, node)
	}
	if err != nil {
		return nil, err
	}
	return s.forwardTo(ctx, cl, app, method, body)
}

// forwardTo is Forward to Iridium app (an app ID here), c past its check.
func (s *Server) forwardTo(ctx context.Context, c caller, app, method string, body []byte) (json.RawMessage, error) {
	if s.linkc == nil {
		return nil, fmt.Errorf("%w: %s", errNoNode, app)
	}
	id, ok := s.linkc.Of(app)
	if !ok {
		return nil, fmt.Errorf("%w: %s has no link back here: no channels of its", errNoNode, app)
	}
	var ch struct {
		ChannelID string `json:"channel_id"`
		Next      any    `json:"next"`
	}
	_ = json.Unmarshal(body, &ch)
	// An agent says only what it has read up to (docs/channels.md "发送检查"): told there.
	if c.session != "" && method == "message.create" {
		body = withData(body, "seen", s.sharedRead.of(c.session, app, ch.ChannelID))
	}
	raw, err := s.linkc.Call(ctx, id, s.linkLogin(c), method, body)
	if errors.Is(err, serverlink.ErrOffline) {
		return nil, fmt.Errorf("%w: %s", errOffline, s.Tag(app))
	}
	if c.session != "" {
		var e *satori.Error
		switch {
		case errors.As(err, &e) && e.Code == "behind":
			// Refused, what it missed told it: read now.
			s.sharedRead.note(c.session, app, ch.ChannelID, maxSeq(e.Message))
		case err == nil && (method == "message.list" && ch.Next == nil || method == "message.create"):
			s.sharedRead.note(c.session, app, ch.ChannelID, newestOf(raw))
		}
	}
	if err != nil {
		return nil, err
	}
	return s.fromNode(app, s.linkc.Self(id), method, raw), nil
}

// withData is body with _data.k set to v.
func withData(body []byte, k string, v any) []byte {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil || obj == nil {
		obj = map[string]json.RawMessage{}
	}
	var d map[string]json.RawMessage
	if json.Unmarshal(obj["_data"], &d) != nil || d == nil {
		d = map[string]json.RawMessage{}
	}
	d[k], _ = json.Marshal(v)
	obj["_data"], _ = json.Marshal(d)
	out, _ := json.Marshal(obj)
	return out
}

var seqLine = regexp.MustCompile(`(?m)^#(\d+) `)

// maxSeq is the newest "#<seq> " line of text (sharedLines'), 0 none.
func maxSeq(text string) int64 {
	var n int64
	for _, m := range seqLine.FindAllStringSubmatch(text, -1) {
		v, _ := strconv.ParseInt(m[1], 10, 64)
		n = max(n, v)
	}
	return n
}

// newestOf is the newest message's number in raw, message.list's page or message.create's list.
func newestOf(raw json.RawMessage) int64 {
	var page struct {
		Data []satori.Message `json:"data"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Data == nil {
		_ = json.Unmarshal(raw, &page.Data)
	}
	var n int64
	for _, m := range page.Data {
		v, _ := strconv.ParseInt(m.ID, 10, 64)
		n = max(n, v)
	}
	return n
}

// linkLogin is c as one of this Iridium's logins at another (link.Login): an agent (its
// session's) by "agent:<session>", its own name and face, its kind of agent beside; a person by
// its login's ID, name and face; each with the person its turn is for (c's identity).
func (s *Server) linkLogin(c caller) serverlink.Login {
	id := c.ID()
	if c.Host() && c.Login != "" {
		id = c.Login
	}
	name := cmp.Or(c.Name, s.Tag(id), id)
	as := serverlink.Login{ID: id, Name: name, For: id, ForName: name}
	if id != gate.HostID {
		if img, v := s.gate().AvatarOf(id); len(img) > 0 {
			as.FaceVersion, as.Face = v, func() []byte { return img }
		}
	}
	if c.session != "" {
		as.ID = store.AgentMember(c.session)
		as.Name = cmp.Or(s.ch.Name(c.session), s.ch.Display(c.session), "agent")
		as.FaceVersion, as.Face = "", nil
		if st, err := s.ss.State(c.session); err == nil {
			as.Agent = st.Agent
			if img, v, ok := s.avatarOf(c.session, st); ok {
				as.FaceVersion, as.Face = v, func() []byte { return img }
			}
		}
	}
	return as
}

// fromNode is raw, what Iridium app answered to method (or an event of its, "event"), its ids
// made this one's (docs/link.md "重新设计"): its channels and groups "<app>/<id>", its users
// "<app>/<id>" but this one's own (self/<login>: <login>), its file links "ir:<app>/<id>";
// folders, and the group of what is in none, left out.
func (s *Server) fromNode(app, self, method string, raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return raw
	}
	n := nodeIDs{app: app, self: self}
	switch method {
	case "channel.get":
		v = n.channel(v)
	case "guild.get":
		v = n.guild(v)
	case "channel.list", "guild.list":
		if m, ok := v.(map[string]any); ok {
			l, _ := m["data"].([]any)
			keep := []any{}
			for _, x := range l {
				xm, _ := x.(map[string]any)
				switch {
				case method == "channel.list" && fmt.Sprint(xm["type"]) == strconv.Itoa(satori.ChannelCategory):
				case method == "guild.list" && xm["id"] == satori.Loose:
				case method == "channel.list":
					keep = append(keep, n.channel(x))
				default:
					keep = append(keep, n.guild(x))
				}
			}
			m["data"] = keep
		}
	default:
		v = n.walk(v)
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

// nodeIDs makes ids of Iridium app this one's (fromNode); self: this one's app there.
type nodeIDs struct{ app, self string }

// user is user id there as it is here: this one's own login back as it is here (own), else
// "<app>/<id>".
func (n nodeIDs) user(id string) (here string, own bool) {
	if n.self != "" {
		if mine, ok := strings.CutPrefix(id, n.self+"/"); ok {
			return mine, true
		}
	}
	return n.app + "/" + id, false
}

// walk puts app on the ids in v: of a channel, a group, a user, channel_id, guild_id, and on the
// file links and <at> of words (content).
func (n nodeIDs) walk(v any) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = n.walk(x[i])
		}
	case map[string]any:
		for k, e := range x {
			switch k {
			case "channel":
				x[k] = n.channel(e)
			case "guild":
				x[k] = n.guild(e)
			case "user", "operator":
				x[k] = n.userObj(e)
			case "channel_id", "guild_id":
				if id, ok := e.(string); ok && id != "" {
					x[k] = n.app + "/" + id
				}
			case "content":
				if t, ok := e.(string); ok {
					x[k] = n.words(t)
				}
			case "login":
				delete(x, k) // this one's app there: nothing here
			default:
				x[k] = n.walk(e)
			}
		}
	}
	return v
}

// userObj is user v as it is here (user): one not this one's own says its node (_data.node).
func (n nodeIDs) userObj(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if id, ok := m["id"].(string); ok && id != "" {
		here, own := n.user(id)
		m["id"] = here
		if !own {
			d, _ := m["_data"].(map[string]any)
			if d == nil {
				d = map[string]any{}
			}
			d["node"] = n.app
			m["_data"] = d
		}
	}
	return m
}

// words is text with its file links made those of Iridium app ("ir:<app>/<id>") and the users
// its <at id/> name as they are here.
func (n nodeIDs) words(text string) string {
	for _, ref := range files.Links(text) {
		text = strings.ReplaceAll(text, "ir:"+ref, "ir:"+n.app+"/"+ref)
	}
	if strings.Contains(text, "<at ") {
		text = satori.MapAts(text, func(e satori.Element) string {
			for i := range e.Attrs {
				if e.Attrs[i].Key == "id" && e.Attrs[i].Value != "" {
					e.Attrs[i].Value, _ = n.user(e.Attrs[i].Value)
				}
			}
			return satori.String([]satori.Element{e})
		})
	}
	return text
}

// channel is channel v of Iridium app as it is here: "<app>/<id>", in no folder, its row (_data)
// at app (node).
func (n nodeIDs) channel(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if id, ok := m["id"].(string); ok && id != "" {
		m["id"] = n.app + "/" + id
	}
	delete(m, "parent_id")
	if d, ok := m["_data"].(map[string]any); ok {
		d["id"], d["node"], d["cwd"] = m["id"], n.app, ""
		if last, ok := d["last"].(map[string]any); ok {
			if t, ok := last["text"].(string); ok {
				last["text"] = n.words(t)
			}
		}
	}
	return m
}

// guild is group v of Iridium app as it is here: "<app>/<id>", its folder not told, its node said
// (_data.node).
func (n nodeIDs) guild(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if id, ok := m["id"].(string); ok && id != "" {
		m["id"] = n.app + "/" + id
	}
	d := map[string]any{"node": n.app, "path": "", "name": m["name"], "id": 0}
	if was, ok := m["_data"].(map[string]any); ok {
		d["id"] = was["id"]
	}
	m["_data"] = d
	return m
}

// nodeApps are the Iridiums linked here with a link to them (remote channels), by their apps' IDs.
func (s *Server) nodeApps() []string {
	if s.gate() == nil || s.linkc == nil {
		return nil
	}
	var out []string
	for _, info := range s.gate().Access().Endpoints {
		if _, ok := s.linkc.Of(info.ID); ok && isNode(info) {
			out = append(out, info.ID)
		}
	}
	return out
}

// nodeOnline: Iridium app's link is up.
func (s *Server) nodeOnline(app string) bool {
	id, ok := s.linkc.Of(app)
	return ok && s.linkc.Online(id)
}

// RemoteChannels are the channels the Iridiums linked here share, for c (satori.Remotes): each
// asked now, at most remoteWait; one not connected or not answering, as last known, offline.
func (b satoriBackend) RemoteChannels(ctx context.Context, c satori.Caller, all bool) []satori.Channel {
	s := b.s
	body, _ := json.Marshal(map[string]any{"_data": map[string]any{"all": all}})
	return remoteLists(s, ctx, c, func(app string, online bool) []satori.Channel {
		if online {
			cctx, cancel := context.WithTimeout(ctx, remoteWait)
			defer cancel()
			raw, err := s.forwardTo(cctx, callerAs(c), app, "channel.list", body)
			var l satori.List[satori.Channel]
			if err == nil && json.Unmarshal(raw, &l) == nil {
				if !all {
					s.remotes.update(s, app, func(n *remoteNode) { n.Channels = l.Data })
				}
				return l.Data
			}
		}
		var out []satori.Channel
		s.remotes.update(s, app, func(n *remoteNode) { out = slices.Clone(n.Channels) })
		for i := range out {
			if out[i].Data != nil {
				d := *out[i].Data
				d.Offline = true
				out[i].Data = &d
			}
		}
		return out
	})
}

// RemoteGuilds are the groups the Iridiums linked here share, for c (satori.Remotes), as
// RemoteChannels.
func (b satoriBackend) RemoteGuilds(ctx context.Context, c satori.Caller) []satori.Guild {
	s := b.s
	return remoteLists(s, ctx, c, func(app string, online bool) []satori.Guild {
		if online {
			cctx, cancel := context.WithTimeout(ctx, remoteWait)
			defer cancel()
			raw, err := s.forwardTo(cctx, callerAs(c), app, "guild.list", nil)
			var l satori.List[satori.Guild]
			if err == nil && json.Unmarshal(raw, &l) == nil {
				s.remotes.update(s, app, func(n *remoteNode) { n.Guilds = l.Data })
				return l.Data
			}
		}
		var out []satori.Guild
		s.remotes.update(s, app, func(n *remoteNode) { out = slices.Clone(n.Guilds) })
		for i := range out {
			if out[i].Data != nil {
				d := *out[i].Data
				d.Offline = true
				out[i].Data = &d
			}
		}
		return out
	})
}

// remoteLists is what of returns of each Iridium linked here, asked at once, in their order: for
// one who reads what they share (manager) alone.
func remoteLists[T any](s *Server, ctx context.Context, c satori.Caller, of func(app string, online bool) []T) []T {
	if s.linkc == nil || !s.manager(callerAs(c)) {
		return nil
	}
	apps := s.nodeApps()
	got := make([][]T, len(apps))
	var wg sync.WaitGroup
	for i, app := range apps {
		wg.Go(func() { got[i] = of(app, s.nodeOnline(app)) })
	}
	wg.Wait()
	var out []T
	for _, l := range got {
		out = append(out, l...)
	}
	return out
}

// remotes are what each Iridium linked here shares with this one, as last known (remoteNode),
// by its app's ID; kept across a restart ("remote:<app>").
type remotes struct {
	mu    sync.Mutex
	nodes map[string]*remoteNode
}

// remoteNode is what one Iridium linked here shares, as last known: its channels and groups as
// listed (ids here), and of each channel (by its id here) the words said there since (for
// unread), the latest maxRemoteSaid.
type remoteNode struct {
	Channels []satori.Channel         `json:"channels,omitempty"`
	Guilds   []satori.Guild           `json:"guilds,omitempty"`
	Said     map[string][]remoteWords `json:"said,omitempty"`
}

// remoteWords are words said in a channel another Iridium shares: their number and author.
type remoteWords struct {
	Seq    int64  `json:"seq"`
	Author string `json:"author,omitempty"`
}

const maxRemoteSaid = 200

// update changes what is known of app's by f, and keeps it.
func (r *remotes) update(s *Server, app string, f func(n *remoteNode)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.node(s, app)
	was, _ := json.Marshal(n)
	f(n)
	if now, _ := json.Marshal(n); !bytes.Equal(was, now) && s.st != nil {
		if err := s.st.Keep("remote:"+app, string(now)); err != nil {
			s.logf("server: what %s shares: %v", app, err)
		}
	}
}

// node is app's, read from where it is kept the first time. Under mu.
func (r *remotes) node(s *Server, app string) *remoteNode {
	if r.nodes == nil {
		r.nodes = map[string]*remoteNode{}
	}
	n := r.nodes[app]
	if n == nil {
		n = &remoteNode{}
		if s.st != nil {
			_ = json.Unmarshal([]byte(s.st.Kept("remote:"+app)), n)
		}
		r.nodes[app] = n
	}
	return n
}

// remoteEvent takes event ev of Iridium app (its link's event stream, link.Client.OnEvent): its
// ids made this one's, kept in this one's outbox for the connections that see it (Sees: those
// who read what is shared), the channel's row and words brought up to date, unread and marks
// told.
func (s *Server) remoteEvent(app string, ev satori.Event) {
	if s.sat == nil || ev.Channel == nil || ev.Channel.ID == "" {
		return
	}
	self := ""
	if id, ok := s.linkc.Of(app); ok {
		self = s.linkc.Self(id)
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	var here satori.Event
	if json.Unmarshal(s.fromNode(app, self, "event", raw), &here) != nil || here.Channel == nil {
		return
	}
	ch := here.Channel.ID
	words := false
	var seq int64
	m := here.Message
	s.remotes.update(s, app, func(n *remoteNode) {
		if here.Type != "message-created" || m == nil || here.XData == nil || (here.XData.Kind != channel.KindUser && here.XData.Kind != channel.KindSaid) {
			return
		}
		var err error
		if seq, err = strconv.ParseInt(m.ID, 10, 64); err != nil {
			return
		}
		if n.Said == nil {
			n.Said = map[string][]remoteWords{}
		}
		l := n.Said[ch]
		if slices.ContainsFunc(l, func(w remoteWords) bool { return w.Seq == seq }) {
			return // told again (live, whole)
		}
		author := ""
		if m.User != nil {
			author = m.User.ID
		}
		l = append(l, remoteWords{Seq: seq, Author: author})
		n.Said[ch] = l[max(0, len(l)-maxRemoteSaid):]
		words = true
		// Its row: the last words, when.
		for i, c := range n.Channels {
			if c.ID == ch && c.Data != nil {
				d := *c.Data
				d.Last = &api.LastSaid{Role: "user", Text: satori.Plain(satori.Parse(m.Content), nil), At: m.CreatedAt, Nick: author}
				if m.User != nil && m.User.Name != "" {
					d.Last.Nick = m.User.Name
				}
				if here.XData.Kind == channel.KindSaid {
					d.Last.Role = "assistant"
				}
				d.UpdatedAt = max(d.UpdatedAt, m.CreatedAt)
				n.Channels[i].Data = &d
			}
		}
	})
	s.sat.Put(ch, here)
	if words {
		s.remoteAts(ch, seq, m)
		s.unreadSoon()
	}
}

// remoteAts keeps a mark for each person here not a guest that message m, number seq of channel
// ch another Iridium shares, names (<at id/> of its login, or everyone), not its own.
func (s *Server) remoteAts(ch string, seq int64, m *satori.Message) {
	all := strings.Contains(m.Content, `<at type="all"`)
	had := false
	for _, p := range s.persons() {
		c := caller{Identity: gate.Identity{App: p.app, Login: p.login, Name: p.name}}
		if !s.manager(c) || m.User != nil && (m.User.ID == p.login || m.User.ID == p.id) {
			continue
		}
		if all || strings.Contains(m.Content, `<at id="`+satori.Escape(p.id)+`"`) {
			if err := s.st.AddChannelAt(ch, p.member, seq, all); err == nil {
				had = true
			}
		}
	}
	if had {
		s.atsChanged()
	}
}

// remoteUnread is how much of channel ch (an id here of another Iridium's) one has not read who
// read it to read, its words those of mine: ok false, nothing known of it.
func (s *Server) remoteUnread(app, ch string, read int64, mine []string) (api.ChannelUnread, bool) {
	var out api.ChannelUnread
	ok := false
	s.remotes.update(s, app, func(n *remoteNode) {
		for _, w := range n.Said[ch] {
			ok = true
			out.End = max(out.End, w.Seq)
			if w.Seq > read && !slices.Contains(mine, w.Author) {
				out.N++
			}
		}
	})
	out.Read = min(read, out.End)
	return out, ok
}

// remoteReadPost is POST internal/channels/{app}/{ch}/read of channel ch of Iridium app (its id
// here, id): the caller, a person here not a guest, has read it up to req.Seq.
func (s *Server) remoteReadPost(w http.ResponseWriter, r *http.Request, app, id string) {
	c := callerOf(r)
	if c.byAgent() || !s.manager(c) {
		forbid(w, errSharedGuest)
		return
	}
	var req api.Read
	if !readJSON(w, r, &req) {
		return
	}
	end, _ := s.remoteUnread(app, id, 0, nil)
	seq := req.Seq
	if end.End > 0 {
		seq = min(seq, end.End)
	}
	if seq < 1 {
		refuse(w, http.StatusBadRequest, "bad_request", "seq: the number of a message of the channel")
		return
	}
	if moved, err := s.st.SetChannelRead(id, memberOf(c), s.satoriUser(c).Name, seq); err != nil {
		s.fault(w, err)
		return
	} else if moved {
		s.unreadSoon()
	}
	if had, err := s.st.ClearChannelAts(id, readerOf(c), seq); err == nil && had {
		s.atsChanged()
	}
	reply(w, http.StatusOK, api.ChannelReads{Channel: id, End: end.End, Readers: []api.Reader{}})
}

// sharedRead is how far each agent here has read each channel another Iridium shares (by
// session, node and channel there): the newest message of the last newest page it read there,
// or of what it was given as it spoke. Kept in memory: after a restart it reads again first.
type sharedRead struct {
	mu sync.Mutex
	m  map[sharedSpot]int64
}

type sharedSpot struct{ session, node, ch string }

// maxSharedRead is how many places sharedRead keeps; past it, it starts again.
const maxSharedRead = 4096

// note: session has read channel ch of node up to message seq.
func (r *sharedRead) note(session, node, ch string, seq int64) {
	if seq <= 0 || session == "" || ch == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil || len(r.m) >= maxSharedRead {
		r.m = map[sharedSpot]int64{}
	}
	k := sharedSpot{session, node, ch}
	r.m[k] = max(r.m[k], seq)
}

// of is how far session has read channel ch of node: 0, nothing.
func (r *sharedRead) of(session, node, ch string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.m[sharedSpot{session, node, ch}]
}

var (
	_ satori.Forwarder = satoriBackend{}
	_ satori.Remotes   = satoriBackend{}
)
