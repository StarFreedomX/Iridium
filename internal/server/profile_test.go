package server

import (
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

func TestRecall(t *testing.T) {
	t.Parallel()
	l, ch, _ := two(t)
	first := l.memberIDs(ch)[0]

	// What was said in its channels is recalled.
	var hits []api.RecallHit
	l.want(200, "agent-in:"+first, "POST", "/v1/internal/recall", api.Recall{Q: "first"}, &hits)
	if len(hits) == 0 || hits[0].Kind != "message" || hits[0].Channel != ch || !strings.HasPrefix(hits[0].Get, "ir read ") {
		t.Errorf("recalled of the channel: %+v", hits)
	}
}
func TestTemplateAndAppearance(t *testing.T) {
	l := start(t)
	var tpl api.Template
	var app api.Appearance
	const templates = "/v1/internal/templates"
	const appearances = "/v1/internal/appearances"
	l.want(400, "web", "POST", templates, api.NewTemplate{Name: "Review"}, nil)
	l.want(400, "web", "POST", templates, api.NewTemplate{Name: "Review", Persona: "read", Folder: "a/b/c"}, nil)
	l.want(400, "web", "POST", appearances, api.NewAppearance{Name: "x\ny"}, nil)
	for range 2 {
		l.want(200, "web", "POST", templates, api.NewTemplate{Name: "Review", Persona: "read", Folder: " a / b "}, &tpl)
		l.want(200, "web", "POST", appearances, api.NewAppearance{Name: "Review", Avatar: "🧁"}, &app)
	}
	if tpl.Folder != "a/b" {
		t.Fatal(tpl)
	}
	id := l.agentOf(l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Model: "haiku", Cwd: atHost(l.work), Template: tpl.ID, Appearance: app.ID, Nick: "Mio"}))
	card := l.s.selfText(id)
	if card.Name != "Mio" || !strings.Contains(card.Section("role"), `<role name="Review">`) || card.Persona != "read" {
		t.Fatal(card)
	}
	l.want(400, "web", "PATCH", "/v1/internal/sessions/"+id, map[string]any{"color": "red"}, nil)
	l.want(200, "web", "PATCH", templates+"/"+tpl.ID, api.TemplatePatch{Persona: new("other")}, nil)
	l.want(200, "web", "PATCH", appearances+"/"+app.ID, api.AppearancePatch{Avatar: new("🎀")}, nil)
	if p := l.s.st.Profile(store.ChannelProfileKey(id)); p.Persona != "read" || p.FaceAppearance != app.ID {
		t.Fatal(p)
	}
	var saved api.Template
	l.want(200, "web", "POST", templates, api.NewTemplate{Session: id}, &saved)
	if saved.Name != "Review" || saved.Persona != "read" {
		t.Fatal(saved)
	}
	l.want(200, "web", "DELETE", appearances+"/"+app.ID, nil, nil)
	if p := l.s.st.Profile(store.ChannelProfileKey(id)); p.Persona != "read" || p.FaceAppearance != "" {
		t.Fatal(p)
	}
}
