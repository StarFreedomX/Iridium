package server

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A role keeps a thinking effort (kumo, 2026-12-08: a quick preset for starting an agent): given as
// it is made, changed by PATCH, and what a start as it runs at unless the start picks one or
// another model. And its card's colour: #rrggbb or none.
func TestRoleEffort(t *testing.T) {
	t.Parallel()
	l := start(t)
	var role api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "Quick", Agent: api.AgentClaude, Model: "haiku", Effort: "low"}}, &role)
	if role.Effort != "low" || role.Model != "haiku" {
		t.Fatalf("made: %+v", role)
	}
	high, blue, bad := "high", "#0a8fd1", "blue"
	l.want(200, "web", "PATCH", "/v1/internal/roles/"+role.ID, api.RolePatch{Effort: &high, Color: &blue}, &role)
	l.want(400, "web", "PATCH", "/v1/internal/roles/"+role.ID, api.RolePatch{Color: &bad}, nil)
	var all []api.Role
	l.want(200, "web", "GET", "/v1/internal/roles", nil, &all)
	if len(all) != 1 || all[0].Effort != "high" || all[0].Color != blue {
		t.Fatalf("roles: %+v", all)
	}
	for _, c := range []struct {
		req  api.NewSession
		want string
	}{
		{api.NewSession{Role: role.ID}, "high"},
		{api.NewSession{Role: role.ID, Model: "haiku"}, "high"},
		{api.NewSession{Role: role.ID, Effort: "low"}, "low"},
		{api.NewSession{Role: role.ID, Model: "opus"}, ""},
		{api.NewSession{Role: role.ID, Effort: api.NoneOfRole}, ""},
		{api.NewSession{Role: role.ID, Model: api.NoneOfRole}, ""},
	} {
		req := c.req
		if _, err := l.s.asRole(&req); err != nil {
			t.Fatal(err)
		}
		if req.Effort != c.want || req.Agent != api.AgentClaude {
			t.Errorf("%+v: effort %q, want %q", c.req, req.Effort, c.want)
		}
	}
	// What a start as it may not take is not kept: a level its agent has not, a preset of an agent
	// with none.
	odd, plan := "odd", "plan"
	l.want(400, "web", "PATCH", "/v1/internal/roles/"+role.ID, api.RolePatch{Effort: &odd}, nil)
	l.want(400, "web", "PATCH", "/v1/internal/roles/"+role.ID, api.RolePatch{Preset: &plan}, nil)
	l.want(400, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "Planner", Agent: api.AgentClaude, Preset: "plan"}}, nil)
}

// A start as a role may say none of the role's model, effort, preset or key ("-"): the agent's
// own (the key: TestRoleAttach).
func TestRoleNone(t *testing.T) {
	t.Parallel()
	l := start(t)
	if err := l.s.st.PutRole(store.Role{ID: "r-none", Name: "Deep", Agent: string(api.AgentDsh), Model: "p/m", Effort: "high", Preset: "plan", Attach: "omd.ultra", Sort: 1}); err != nil {
		t.Fatal(err)
	}
	req := api.NewSession{Role: "r-none"}
	if _, err := l.s.asRole(&req); err != nil || req.Model != "p/m" || req.Effort != "high" || req.Preset != "plan" {
		t.Fatalf("as the role: %+v %v", req, err)
	}
	req = api.NewSession{Role: "r-none", Model: "-", Preset: "-", Attach: "-"}
	if _, err := l.s.asRole(&req); err != nil || req.Model != "" || req.Effort != "" || req.Preset != "" || req.Attach != "" {
		t.Fatalf("none of the role's: %+v %v", req, err)
	}
}

// A role keeps the key its sessions start with pressed (kumo, 2026-12-08: UltraCode): one of its
// agent's start keys or none, another refused; a start as it gets it as the + panel's start does
// (create's startPick: Claude's ultracode setting on), unless the start picks one of its own; 存为角色
// copies it back from the session.
func TestRoleAttach(t *testing.T) {
	t.Parallel()
	l := start(t)
	var role api.Role
	l.want(400, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "Ultra", Agent: api.AgentClaude, Attach: "omd.ultra"}}, nil)
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "Ultra", Agent: api.AgentClaude, Attach: "claude.ultracode"}}, &role)
	if role.Attach != "claude.ultracode" {
		t.Fatalf("made: %+v", role)
	}
	bad, none := "nope", ""
	l.want(400, "web", "PATCH", "/v1/internal/roles/"+role.ID, api.RolePatch{Attach: &bad}, nil)
	req := api.NewSession{Role: role.ID}
	if _, err := l.s.asRole(&req); err != nil || req.Attach != "claude.ultracode" {
		t.Fatalf("as the role: %+v %v", req, err)
	}
	req = api.NewSession{Role: role.ID, Attach: api.NoneOfRole}
	if _, err := l.s.asRole(&req); err != nil || req.Attach != "" {
		t.Fatalf("as the role, no key: %+v %v", req, err)
	}
	id := l.agentOf(l.create(200, "web", api.NewSession{Role: role.ID, Cwd: l.work, Text: "hello"}))
	if st, err := l.s.st.Settings(id); err != nil || st.Ultracode == nil || !*st.Ultracode {
		t.Errorf("a session of the role: %+v %v", st, err)
	}
	// Kept from that session: its key with it.
	var kept api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: id, Role: api.Role{Name: "Kept"}}, &kept)
	if kept.Attach != "claude.ultracode" {
		t.Errorf("kept from a session: %+v", kept)
	}
	var let api.Role
	l.want(200, "web", "PATCH", "/v1/internal/roles/"+role.ID, api.RolePatch{Attach: &none}, &let)
	if let.Attach != "" || let.ID != role.ID {
		t.Fatalf("let go: %+v", let)
	}
	other := l.agentOf(l.create(200, "web", api.NewSession{Role: role.ID, Cwd: l.work, Text: "hello"}))
	if st, _ := l.s.st.Settings(other); st.Ultracode != nil {
		t.Errorf("a session of the role with none: %+v", st)
	}
}

// 存为角色 from a session carries what it runs (its effort with it); kept over a role, what the
// session does not say stays the role's: its colour, its persona and face where the session has
// none of its own, the effort and preset where it has none set (kumo, 2026-12-08).
func TestRoleFromSession(t *testing.T) {
	t.Parallel()
	l := start(t)
	id := l.agentOf(l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "hello", Effort: "high"}))
	var role api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: id}, &role)
	if role.Agent != api.AgentClaude || role.Effort != "high" || role.Color != "" {
		t.Fatalf("from the session: %+v", role)
	}
	// A role of its own: a persona, a colour, an effort the session will not say.
	var kept api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "Keeper", Agent: api.AgentClaude, Persona: "# keeper\nkeep it", Color: "#0a8fd1", Effort: "low"}}, &kept)
	plain := l.agentOf(l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "hi"}))
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: plain, Over: kept.ID}, &kept)
	if kept.Name != "Keeper" || kept.Color != "#0a8fd1" || kept.Persona != "# keeper\nkeep it" || kept.Effort != "low" {
		t.Errorf("kept over: %+v", kept)
	}
	// Over a role of another agent: no (a role keeps its agent).
	var other api.Role
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "Other", Agent: api.AgentCodex}}, &other)
	l.want(400, "web", "POST", "/v1/internal/roles", api.NewRole{Session: id, Over: other.ID}, nil)
	// One the session says: its own.
	l.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: id, Over: kept.ID}, &kept)
	if kept.Effort != "high" || kept.Color != "#0a8fd1" {
		t.Errorf("kept over by one with an effort: %+v", kept)
	}
}
