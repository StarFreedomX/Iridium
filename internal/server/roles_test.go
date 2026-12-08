package server

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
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
	} {
		req := c.req
		if _, err := l.s.asRole(&req); err != nil {
			t.Fatal(err)
		}
		if req.Effort != c.want || req.Agent != api.AgentClaude {
			t.Errorf("%+v: effort %q, want %q", c.req, req.Effort, c.want)
		}
	}
}
