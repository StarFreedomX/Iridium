package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A card (docs/channels.md "资料"): an agent changes its own and another's, with an emoji and a
// colour for images; the channel says so in one line; the members' list has it.
func TestProfileCards(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	var p api.Profile
	l.want(200, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"name": "tester", "persona": "runs the tests only", "avatar": "🧪"}, &p)
	if p.Name != "tester" || p.Persona != "runs the tests only" || !strings.Contains(p.Avatar, "/avatar?v=g") {
		t.Fatalf("its card: %+v", p)
	}
	if img, _, ok := l.s.face(store.ChannelProfileKey(second), ""); !ok || !strings.HasPrefix(string(img), "<svg") {
		t.Errorf("its face: %q", img)
	}
	l.want(200, "web", "GET", "/v1/internal/channels/"+second+"/avatar", nil, nil)
	// No background any more (kumo, 2026-11-25): a card's banner is drawn from its face.
	l.want(400, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"background": "#2f4f6f"}, nil)
	l.want(404, "web", "GET", "/v1/internal/channels/"+second+"/background", nil, nil)
	// Again at once: still one line in the channel, of all that changed.
	end := l.s.ch.End(ch)
	l.want(200, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"persona": "runs the tests, changes no code"}, nil)
	last, _ := l.s.ch.Get(ch, l.s.ch.End(ch))
	if last.Kind != channel.KindEvent || last.D.Event == nil || last.D.Event.Type != "profile" || len(last.D.Event.What) != 2 {
		t.Errorf("the channel's line: %+v %+v", last.ChannelMessage, last.D.Event)
	}
	if before, ok := l.s.ch.Get(ch, end); ok && !before.Gone && before.Seq != last.Seq && before.D.Event != nil && before.D.Event.Type == "profile" {
		t.Errorf("two lines for one card: #%d and #%d", before.Seq, last.Seq)
	}
	var ms api.ChannelMembers
	l.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &ms)
	found := false
	for _, m := range ms.Members {
		if m.Session == second {
			found = m.Nick == "tester" && m.Avatar != ""
		}
	}
	if !found {
		t.Errorf("the members: %+v", ms.Members)
	}
	// Another agent's, by its nick. "here" is no id.
	first := l.memberIDs(ch)[0]
	l.want(200, "agent-in:"+second, "PATCH", "/v1/internal/members/claude", map[string]any{"avatar": "🐟"}, &p)
	if p.Session != first || first == second || !strings.Contains(p.Avatar, "v=g") {
		t.Errorf("another's card: %+v", p)
	}
	l.want(400, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"intro": "no intros any more"}, nil)
	l.want(400, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"avatar": "not an image"}, nil)
	var mc api.MemberCard
	l.want(200, "agent-in:"+second, "GET", "/v1/internal/members/claude", nil, &mc)
	if mc.Kind != api.CardKindAgent {
		t.Errorf("looked up: %+v", mc)
	}
	// A person's own: nothing of it changed here; not another's to change.
	l.want(200, "web", "PATCH", "/v1/internal/self", map[string]any{}, &p)
	if p.Kind != api.CardKindPerson {
		t.Errorf("a person's card: %+v", p)
	}
	l.want(400, "web", "PATCH", "/v1/internal/self", map[string]any{"background": "#123456"}, nil)
	l.want(403, "agent-in:"+second, "PATCH", "/v1/internal/members/"+p.ID, map[string]any{}, nil)
	// Its system prompt says who it is.
	self := l.s.selfText(second)
	if self.Name != "tester" || self.Persona != "runs the tests, changes no code" {
		t.Errorf("told of itself: %+v", self)
	}
	in := assemble.System(self)
	if !strings.Contains(in.String(), `name="tester"`) || !strings.Contains(in.String(), "internal/remember") || !strings.Contains(in.String(), "<role>\nruns the tests, changes no code\n</role>") {
		t.Errorf("the system prompt:\n%s", in.String())
	}
}

// What changed of an agent since it was last told goes with its next call (docs/inputs.md "账"):
// its nick and its role's words, which a person changed, in Iridium's words; the members table
// again for the name; another's persona never; its own change not told back.
func TestProfileChangesTold(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "@claude2 one"}, nil)
	given(t, l, second, 1)
	l.want(200, "web", "PATCH", "/v1/internal/members/claude2", map[string]any{"name": "tester"}, nil)
	l.want(200, "web", "PATCH", "/v1/internal/members/claude", map[string]any{"persona": "another's ways"}, nil)
	l.want(200, "web", "PATCH", "/v1/internal/members/tester", map[string]any{"persona": "short answers\nno guesses"}, nil)
	// Its own change it is not told of.
	l.want(200, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"avatar": "🧪"}, nil)
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "@tester two"}, nil)
	rows := given(t, l, second, 2)
	var rec assemble.Record
	if err := json.Unmarshal([]byte(rows[0].Record), &rec); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<changed reason="a person named you tester">`, `<changed reason="a person changed your role">`, "short answers\nno guesses", `<member name="tester" id="agent:` + second + `"/>`} {
		if !strings.Contains(rec.Text, want) {
			t.Errorf("no %q in:\n%s", want, rec.Text)
		}
	}
	if strings.Contains(rec.Text, "another's ways") || strings.Contains(rec.Text, "avatar") {
		t.Errorf("told of another's persona or its own face:\n%s", rec.Text)
	}
	if len(rec.Parts) != 2 || rec.Parts[0].Kind != assemble.KindIridium || rec.Parts[1].Kind != assemble.KindChannel {
		t.Errorf("parts: %+v", rec.Parts)
	}
}

// An agent's colour (kumo, 2026-12-08): its session's colour tag, set by PATCH internal/self as the
// list's row sets it (the row carries it); one of the six, "" none, else 400; a person has none.
// A person's change of it is told with its next call, once, as a rename is; its own is not.
func TestAgentColor(t *testing.T) {
	t.Parallel()
	l := startWith(t, withDiscover(t))
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "first"})
	l.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude}, &ms)
	second := ms.Members[len(ms.Members)-1].Session
	var p api.Profile
	l.want(200, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"color": "green"}, &p)
	if p.Color != api.ColorGreen || l.s.st.Overlay(second).Color != "green" {
		t.Fatalf("coloured: %+v %+v", p, l.s.st.Overlay(second))
	}
	var row api.Session
	l.want(200, "web", "GET", "/v1/internal/sessions/"+second, nil, &row)
	if row.Color != api.ColorGreen {
		t.Errorf("its row: %q", row.Color)
	}
	for _, bad := range []string{"gray", "#00ff00", "Green"} {
		l.want(400, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"color": bad}, nil)
	}
	l.want(400, "web", "PATCH", "/v1/internal/sessions/"+second, map[string]any{"color": "gray"}, nil)
	l.want(400, "web", "PATCH", "/v1/internal/self", map[string]any{"color": "red"}, nil)
	if l.s.st.Overlay(second).Color != "green" {
		t.Errorf("refused, changed: %q", l.s.st.Overlay(second).Color)
	}
	var off api.Profile
	l.want(200, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"color": ""}, &off)
	if off.Color != "" || off.Session != second || l.s.st.Overlay(second).Color != "" {
		t.Errorf("taken off: %+v", off)
	}

	// Told: a person's (the sidebar's PATCH), once; its own, not.
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "@claude2 one"}, nil)
	given(t, l, second, 1)
	l.want(200, "web", "PATCH", "/v1/internal/sessions/"+second, map[string]any{"color": "red"}, nil)
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "@claude2 two"}, nil)
	if rows := given(t, l, second, 2); strings.Count(rows[0].Record, `a person coloured you red`) != 1 {
		t.Errorf("not told of its colour: %s", rows[0].Record)
	}
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "@claude2 three"}, nil)
	if rows := given(t, l, second, 3); strings.Contains(rows[0].Record, "coloured") {
		t.Errorf("told twice: %s", rows[0].Record)
	}
	l.want(200, "agent-in:"+second, "PATCH", "/v1/internal/self", map[string]any{"color": "purple"}, nil)
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "@claude2 four"}, nil)
	if rows := given(t, l, second, 4); strings.Contains(rows[0].Record, "colour") {
		t.Errorf("told its own colour: %s", rows[0].Record)
	}
}

// Memory and recall (docs/channels.md "记忆"): an agent keeps a note, finds it and the
// channel's words again; a role's card has a copy of its session's, and a session started from
// it a copy of the card's.
func TestMemoryAndRoles(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	first := l.memberIDs(ch)[0]
	var kept struct{ ID int64 }
	l.want(200, "agent-in:"+first, "POST", "/v1/internal/remember", api.Remember{Text: "kumo wants short answers (#1)"}, &kept)
	l.want(400, "agent-in:"+first, "POST", "/v1/internal/remember", api.Remember{Text: strings.Repeat("x", api.MemoryMax+1)}, nil)
	l.want(400, "web", "POST", "/v1/internal/remember", api.Remember{Text: "not an agent"}, nil)
	var mem []api.Memory
	l.want(200, "agent-in:"+first, "GET", "/v1/internal/memory", nil, &mem)
	// Kept outside a call: kept in no channel (hereOf), at no message (a session is no channel,
	// docs/route.md).
	if len(mem) != 1 || mem[0].ID != kept.ID || mem[0].Session != first || mem[0].Channel != "" || mem[0].Seq != 0 {
		t.Fatalf("its memory: %+v", mem)
	}
	var hits []api.RecallHit
	l.want(200, "agent-in:"+first, "POST", "/v1/internal/recall", api.Recall{Q: "short"}, &hits)
	if len(hits) == 0 || hits[0].Kind != "memory" {
		t.Errorf("recalled: %+v", hits)
	}
	l.want(200, "agent-in:"+first, "POST", "/v1/internal/recall", api.Recall{Q: "first"}, &hits)
	if len(hits) == 0 || hits[0].Kind != "message" || hits[0].Channel != ch || !strings.Contains(hits[0].Get, "message.get") {
		t.Errorf("recalled of the channel: %+v", hits)
	}
	// The other agent's memory is its own.
	l.want(200, "agent-in:"+second, "GET", "/v1/internal/memory", nil, &mem)
	if len(mem) != 0 {
		t.Errorf("another's memory: %+v", mem)
	}
	// Kept as a role (存为角色): copies of its card and its memory go onto the card; a session
	// started from it has copies of them, and is none of the role's (kumo, 2026-12-06).
	l.want(200, "web", "PATCH", "/v1/internal/members/claude", map[string]any{"avatar": "🐟"}, nil)
	l.want(403, "agent-in:"+first, "POST", "/v1/internal/roles", api.NewRole{Session: first}, nil)
	var role api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: first}, &role)
	if role.Name != "claude" || role.Agent != api.AgentClaude || role.Avatar == "" || role.Memories != 1 {
		t.Fatalf("the role: %+v", role)
	}
	var roles []api.Role
	l.want(200, "web", "GET", "/v1/internal/roles", nil, &roles)
	if len(roles) != 1 {
		t.Fatalf("the roles: %+v", roles)
	}
	third := l.agentOf(l.create(200, "web", api.NewSession{Role: "claude", Cwd: l.work, Text: "hello"}))
	// Its role's name is not its name (kumo, 2026-12-06): the tests give it one (testNames).
	if name := l.s.ch.Name(third); name == "claude" || name == "" {
		t.Errorf("its name %q", name)
	}
	var p api.Self
	l.want(200, "agent-in:"+third, "GET", "/v1/internal/self", nil, &p)
	if len(p.Memory) != 1 || !strings.Contains(p.Avatar, "v=g") {
		t.Errorf("a session of the role: %+v", p)
	}
	// Each its own from then on: what the new one remembers is neither the first's nor the card's.
	l.want(200, "agent-in:"+third, "POST", "/v1/internal/remember", api.Remember{Text: "third's own"}, &kept)
	l.want(200, "agent-in:"+first, "GET", "/v1/internal/memory", nil, &mem)
	if len(mem) != 1 {
		t.Errorf("the first's memory: %+v", mem)
	}
	l.want(200, "web", "GET", "/v1/internal/roles", nil, &roles)
	if roles[0].Memories != 1 {
		t.Errorf("the card's memory: %+v", roles[0])
	}
	// A person forgets a memory: the session's alone.
	l.want(200, "web", "DELETE", "/v1/internal/memory/"+itoa(kept.ID)+"?session="+third, nil, nil)
	l.want(200, "agent-in:"+third, "GET", "/v1/internal/memory", nil, &mem)
	if len(mem) != 1 || mem[0].Text != "kumo wants short answers (#1)" {
		t.Errorf("forgotten: %+v", mem)
	}
	// 存为角色 over the card: the third's memory and card in place of what it had, its name kept.
	l.want(200, "agent-in:"+third, "POST", "/v1/internal/remember", api.Remember{Text: "one more"}, nil)
	l.want(404, "web", "POST", "/v1/internal/roles", api.NewRole{Session: third, Over: "nobody"}, nil)
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: third, Over: role.ID}, &role)
	l.want(200, "web", "GET", "/v1/internal/roles", nil, &roles)
	if len(roles) != 1 || role.Name != "claude" || role.Memories != 2 {
		t.Errorf("kept over: %+v; %+v", role, roles)
	}
	// Kept again, new: a name of its own.
	var again api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: first}, &again)
	if again.Name != "claude-2" || again.ID == role.ID {
		t.Errorf("kept again: %+v", again)
	}
	// The card gone, the sessions keep what they remember.
	l.want(200, "web", "DELETE", "/v1/internal/roles/"+role.ID, nil, nil)
	l.want(200, "agent-in:"+third, "GET", "/v1/internal/memory", nil, &mem)
	if len(mem) != 2 {
		t.Errorf("after the role: %+v", mem)
	}
	// No route makes a session a role's, or none's.
	l.want(404, "web", "DELETE", "/v1/internal/sessions/"+third+"/role", nil, nil)
}

// A role keeps no effort and no mode, and its model only as a default; one is made from its
// name and agent alone; a session started from it and the card are apart; a persona goes into
// the system prompt after the intro (otae, 2026-11-21).
func TestRolePersona(t *testing.T) {
	t.Parallel()
	l, ch, _ := two(t)
	var role api.Role
	l.want(400, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "reviewer"}}, nil)
	l.want(400, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "reviewer", Agent: api.AgentClaude, Persona: strings.Repeat("长", api.PersonaMax+1)}}, nil)
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "reviewer", Agent: api.AgentClaude, Persona: "  only sure findings\nverdict first  "}}, &role)
	if role.Persona != "only sure findings\nverdict first" || role.Model != "" || role.Used != 0 {
		t.Fatalf("a role made from nothing: %+v", role)
	}
	// Started as it: its card, the effort given for this once, else none of the role's.
	one := l.agentOf(l.create(200, "web", api.NewSession{Role: "reviewer", Cwd: l.work, Effort: "high"}))
	two := l.agentOf(l.create(200, "web", api.NewSession{Role: "reviewer", Cwd: l.work}))
	// Its last use noted, the caller's own (the empty channel's hand: the one used last first).
	var rs []api.Role
	l.want(200, "web", "GET", "/v1/internal/roles", nil, &rs)
	if len(rs) != 1 || rs[0].Used == 0 {
		t.Errorf("used: %+v", rs)
	}
	if st, _ := l.s.m.State(one); st.Effort != "high" {
		t.Errorf("the effort given: %q", st.Effort)
	}
	if st, _ := l.s.m.State(two); st.Effort != "" {
		t.Errorf("an effort of the role's: %q", st.Effort)
	}
	self := l.s.selfText(two)
	text := assemble.System(self).String()
	if !strings.Contains(text, "<role>\nonly sure findings\nverdict first\n</role>") {
		t.Errorf("the system prompt:\n%s", text)
	}
	// Changed in the session, the card's stays; changed on the card, the session's stays.
	l.want(200, "web", "PATCH", "/v1/internal/members/agent:"+two, map[string]any{"persona": "be kind"}, nil)
	l.want(200, "web", "PATCH", "/v1/internal/roles/"+role.ID, map[string]any{"model": "sonnet"}, &role)
	if role.Persona != "only sure findings\nverdict first" || role.Model != "sonnet" || role.Name != "reviewer" {
		t.Errorf("the card: %+v", role)
	}
	// Kept from a session: no effort comes with it (the field is gone), its persona does.
	l.want(200, "web", "PATCH", "/v1/internal/members/claude", map[string]any{"persona": "leads"}, nil)
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: l.memberIDs(ch)[0]}, &role)
	if role.Persona != "leads" {
		t.Errorf("kept from a session: %+v", role)
	}
}

// A role kept from a session drawn with its model's face, none of its own, keeps that face; a
// role with none of its own has its model's (kumo, 2026-11-17: 大肥鱼派's was gone).
func TestRoleKeepsModelFace(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	png := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	l.want(200, "web", "PATCH", "/v1/internal/members/claude", map[string]any{"avatar": png}, nil)
	// Its model is known once its agent has started.
	var model string
	for deadline := time.Now().Add(10 * time.Second); model == ""; time.Sleep(20 * time.Millisecond) {
		var st api.SessionState
		l.want(200, "web", "GET", "/v1/internal/sessions/"+second, nil, &st)
		if model = modelAvatarKey(&st); model == "" && time.Now().After(deadline) {
			t.Fatal("no model for the second session")
		}
	}
	if _, _, ok := l.s.face(store.ChannelProfileKey(second), ""); ok {
		t.Fatal("the second session has a face of its own")
	}
	want, _, ok, _ := l.s.st.Avatar(model)
	if !ok {
		t.Fatal("no face of the model")
	}
	var role api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: second}, &role)
	if role.Avatar == "" {
		t.Fatalf("the role kept no face: %+v", role)
	}
	if img, _, ok, _ := l.s.st.Avatar(store.RoleProfileKey(role.ID)); !ok || string(img) != string(want) {
		t.Errorf("the role's own face is not its session's model's")
	}
	l.want(200, "web", "GET", "/v1/internal/roles/"+role.ID+"/avatar", nil, nil)
	// One made as given, no face: its model's.
	var given api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Name: "fish", Agent: api.AgentClaude, Model: strings.TrimPrefix(model, "m:claude:")}, &given)
	if given.Avatar == "" {
		t.Errorf("a role with no face of its own, not its model's: %+v", given)
	}
	l.want(200, "web", "GET", "/v1/internal/roles/"+given.ID+"/avatar", nil, nil)
	first := l.memberIDs(ch)[0]
	// One started now: its face is its model's once its agent has said the model, and the pages
	// are told to ask for the faces again then (faceFollows), no turn of it needed.
	_, v, _ := l.s.avatarOf(second, func() *api.SessionState { st, _ := l.s.m.State(second); return st }())
	if v == "" {
		t.Fatal("no face for the second session")
	}
	seq := l.s.avatarsSeq.Load()
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", map[string]any{"agent": "claude"}, nil)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		followed := false
		l.s.faceMu.Lock()
		for id, seen := range l.s.faceSeen {
			followed = followed || (id != second && id != first && seen == v)
		}
		l.s.faceMu.Unlock()
		if followed && l.s.avatarsSeq.Load() > seq {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a session started was not followed to its model's face: %v", l.s.faceSeen)
		}
	}
}

// given waits until session id's agent was given n things by channels and is idle again; the
// records of them, the latest first.
func given(t *testing.T, l *live, id string, n int) []store.Injection {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		rows, _ := l.s.st.Injections(id, 0)
		var st api.SessionState
		l.do("web", "GET", "/v1/internal/sessions/"+id, nil, &st)
		if len(rows) >= n && st.Status == api.StatusIdle && st.Last != nil && strings.HasPrefix(st.Last.Text, "ok: ") {
			return rows
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was given %d things, not %d: %+v", id, len(rows), n, st.Session)
		}
	}
}

// A channel has a card of its own, apart from its agents' (kumo, 2026-11-16): one it has not been
// given a face has none, with one agent in it or several: the page draws theirs (the user,
// 2026-11-16; no session is a channel, kumo, 2026-12-05); its face changed there is not its
// agent's.
func TestChannelCardApart(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	first := l.memberIDs(ch)[0]
	l.want(200, "web", "PATCH", "/v1/internal/members/claude", map[string]any{"avatar": "🤖", "persona": "the agent"}, nil)
	var p api.Profile
	l.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/profile", nil, &p)
	if p.Avatar != "" {
		t.Errorf("the card of a channel of two agents, none of its own: %q", p.Avatar)
	}
	if _, _, ok := l.s.channelFace(ch); ok {
		t.Error("a face of a channel of two agents, none of its own")
	}
	l.want(200, "web", "DELETE", "/v1/internal/channels/"+ch+"/members/agent:"+second, nil, nil)
	p = api.Profile{}
	l.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/profile", nil, &p)
	agentFace, _, ok := l.s.face(store.ChannelProfileKey(first), "")
	if !ok || !strings.Contains(string(agentFace), "🤖") {
		t.Fatalf("the agent's face: %q", agentFace)
	}
	if p.Kind != api.CardKindChannel || p.Avatar != "" || p.Persona != "" || p.Session != "" {
		t.Fatalf("the channel's card before it has its own: %+v", p)
	}
	if img, _, ok := l.s.channelFace(ch); ok {
		t.Errorf("a face of a channel of one agent before it has its own: %q", img)
	}
	p = api.Profile{}
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch, map[string]any{"avatar": "🏠"}, &p)
	if !strings.Contains(p.Avatar, "of=channel") {
		t.Errorf("the channel's card: %+v", p)
	}
	if img, _, ok := l.s.channelFace(ch); !ok || !strings.Contains(string(img), "🏠") {
		t.Errorf("the channel's face: %q", img)
	}
	if img, _, _ := l.s.face(store.ChannelProfileKey(first), ""); string(img) != string(agentFace) {
		t.Errorf("the agent's face changed with the channel's: %q", img)
	}
	var mc api.MemberCard
	l.want(200, "web", "GET", "/v1/internal/members/claude", nil, &mc)
	if mc.Persona != "the agent" || mc.Session != first {
		t.Errorf("the agent's card: %+v", mc)
	}
	l.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/avatar?of=channel", nil, nil)
}

// An agent changes a face with the face's own route too (kumo, 2026-11-17: it was refused there):
// the channel's it is in, and another agent's there.
func TestAgentPutsFace(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	first := l.memberIDs(ch)[0]
	png := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	for _, id := range []string{ch, first} {
		l.want(200, "agent-in:"+second, "PUT", "/v1/internal/channels/"+id+"/avatar", map[string]any{"avatar": png}, nil)
		if _, _, ok := l.s.face(store.ChannelProfileKey(id), ""); !ok {
			t.Fatalf("no face of %s after an agent's PUT", id)
		}
		l.want(200, "agent-in:"+second, "DELETE", "/v1/internal/channels/"+id+"/avatar", nil, nil)
	}
}

// A turn's usage is counted to the channel of its call, never to the session's id: an input no
// channel gave is for none (kumo, 2026-12-06: a session is no channel).
func TestTurnForNoSessionChannel(t *testing.T) {
	t.Parallel()
	l, _, second := two(t)
	if ch := l.s.TurnFor(second, "no-such-input"); ch != "" {
		t.Errorf("an input no channel gave is for %q", ch)
	}
}
