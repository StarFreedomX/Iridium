package server

import (
	"cmp"
	"net/http"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

func (s *Server) templateBy(id string) (api.Template, error) {
	t, ok, err := s.st.Template(id)
	if err == nil && !ok {
		err = fault.New(fault.NotFound, "no such template")
	}
	return t, err
}

func (s *Server) templatesGet(w http.ResponseWriter, r *http.Request) {
	if s.nodeAsk(w, r, "/v1/internal/templates") {
		return
	}
	out, err := s.st.Templates(s.memberOf(callerOf(r)))
	if err != nil {
		s.error(w, r, err)
		return
	}
	faces := s.knownFaces()
	glyph := r.URL.Query().Has("glyph")
	for i, t := range out {
		out[i].Avatar = cardAvatarURL(faces, store.TemplateProfileKey(t.ID), "templates/"+t.ID, glyph)
	}
	reply(w, 200, out)
}

func (s *Server) templatePost(w http.ResponseWriter, r *http.Request) {
	var req api.NewTemplate
	if !readJSON(w, r, &req) {
		return
	}
	t := api.Template{ID: session.NewChannelID(), Name: req.Name, Persona: req.Persona, Folder: req.Folder, Sort: req.Sort}
	if req.Over != "" {
		old, err := s.templateBy(req.Over)
		if err != nil {
			s.error(w, r, err)
			return
		}
		t.ID, t.Sort = old.ID, old.Sort
		t.Name, t.Folder = cmp.Or(req.Name, old.Name), cmp.Or(req.Folder, old.Folder)
	}
	var src *sessions.Avatar
	if req.Session != "" {
		target := api.FaceFromNone
		if req.Avatar == "" && req.Over == "" {
			target = api.FaceFromTemplate
		}
		card, err := s.savedCard(r, req.Session, target)
		if err != nil {
			s.error(w, r, err)
			return
		}
		t.Name = cmp.Or(t.Name, card.label, card.name)
		t.Persona = cmp.Or(t.Persona, card.persona)
		src = card.portrait
	}
	s.saveTemplate(w, r, t, strp(req.Avatar), src)
}

func (s *Server) templatePatch(w http.ResponseWriter, r *http.Request) {
	var p api.TemplatePatch
	if !readJSON(w, r, &p) {
		return
	}
	t, err := s.templateBy(r.PathValue("id"))
	if err != nil {
		s.error(w, r, err)
		return
	}
	if p.Name != nil {
		t.Name = *p.Name
	}
	if p.Persona != nil {
		t.Persona = *p.Persona
	}
	if p.Folder != nil {
		t.Folder = *p.Folder
	}
	if p.Sort != nil {
		t.Sort = *p.Sort
	}
	s.saveTemplate(w, r, t, p.Avatar, nil)
}

func (s *Server) saveTemplate(w http.ResponseWriter, r *http.Request, t api.Template, avatar *string, src *sessions.Avatar) {
	if err := cardFields(&t.Name, &t.Folder); err != nil {
		s.error(w, r, err)
		return
	}
	v, err := persona(t.Persona)
	if err != nil {
		s.error(w, r, err)
		return
	}
	if v == "" {
		refuse(w, fault.BadRequest, "persona required")
		return
	}
	t.Persona = v
	key := store.TemplateProfileKey(t.ID)
	if err := s.saveCard(r, key, avatar, src, func() error { return s.st.PutTemplate(t) }); err != nil {
		s.error(w, r, err)
		return
	}
	s.hub.Set("templates", s.templatesSeq.Add(1))
	t.Avatar = cardAvatarURL(s.knownFaces(), key, "templates/"+t.ID, false)
	reply(w, 200, t)
}

func (s *Server) templateDelete(w http.ResponseWriter, r *http.Request) {
	t, err := s.templateBy(r.PathValue("id"))
	if err != nil {
		s.error(w, r, err)
		return
	}
	ids := s.cardSessions(store.TemplateProfileKey(t.ID))
	err = s.st.DeleteTemplate(t.ID)
	if err != nil {
		s.error(w, r, err)
		return
	}
	s.hub.Set("templates", s.templatesSeq.Add(1))
	s.refreshCardFaces(ids)
	reply(w, 200, map[string]bool{"ok": true})
}
