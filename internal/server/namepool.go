package server

import (
	"net/http"
	"strings"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/store"
)

func (s *Server) namePoolRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/internal/name-preview", s.nonGuestOr(s.readsCardLibrary, s.namePreviewGet))
	poolPath := func(*http.Request) string { return "/v1/internal/utils/names" }
	canRead := func(c caller) bool {
		return s.may(c, store.Host, access.NeedUser) == nil || s.hasOfferedLinkAgent(c)
	}
	mux.HandleFunc("GET /v1/internal/utils/names", s.nodeGuard(poolPath, nil, canRead, s.getNamePool))
	mux.HandleFunc("POST /v1/internal/utils/names", s.nodeGuard(poolPath, nil, s.canAdmin, s.addNamePool))
	mux.HandleFunc("DELETE /v1/internal/utils/names", s.nodeGuard(poolPath, nil, s.canAdmin, s.removeNamePool))
}

func (s *Server) namePreviewGet(w http.ResponseWriter, r *http.Request) {
	if s.nodeAsk(w, r, "/v1/internal/name-preview") {
		return
	}
	var exclude []string
	if raw := r.URL.Query().Get("exclude"); raw != "" {
		exclude = strings.Split(raw, ",")
	}
	name, err := s.namePool.Preview(exclude)
	if err != nil {
		s.error(w, r, err)
		return
	}
	reply(w, http.StatusOK, api.NamePreview{Name: name})
}

func (s *Server) getNamePool(w http.ResponseWriter, r *http.Request) {
	view, err := s.namePool.List()
	if err != nil {
		s.error(w, r, err)
		return
	}
	// Access through an offered Harness alone reveals availability only.
	if view.Active > 0 && s.may(callerOf(r), store.Host, access.NeedUser) == nil {
		if err := s.fillNameHolders(view.Entries); err != nil {
			s.error(w, r, err)
			return
		}
	}
	view.Node = s.ownName()
	reply(w, http.StatusOK, view)
}

func (s *Server) fillNameHolders(entries []api.NamePoolEntry) error {
	active, err := s.st.ActiveNames()
	if err != nil {
		return err
	}
	ids := make(map[string]string, len(active))
	for _, a := range active {
		if id, ok := s.sessionOf(a.Member); ok {
			ids[gate.NameKey(a.Name)] = id
		}
	}
	for i := range entries {
		e := &entries[i]
		if !e.Active {
			continue
		}
		id, ok := ids[gate.NameKey(e.Name)]
		if !ok {
			continue
		}
		e.Role = s.st.Profile(store.ChannelProfileKey(id)).Role
		if state, err := s.ss.State(id); err == nil {
			e.Agent, e.Model = state.Agent, state.Model
		}
	}
	return nil
}

func (s *Server) addNamePool(w http.ResponseWriter, r *http.Request) {
	var req api.NamePoolAdd
	if !readJSON(w, r, &req) {
		return
	}
	result, err := s.namePool.Add(req.Names)
	if err != nil {
		s.error(w, r, err)
		return
	}
	result.Node = s.ownName()
	reply(w, http.StatusOK, result)
}

func (s *Server) removeNamePool(w http.ResponseWriter, r *http.Request) {
	var req api.NamePoolRemove
	if !readJSON(w, r, &req) {
		return
	}
	result, err := s.namePool.Remove(req.Names)
	if err != nil {
		s.error(w, r, err)
		return
	}
	result.Node = s.ownName()
	reply(w, http.StatusOK, result)
}

func (s *Server) assignNewAgentName(id string, req api.NewSession) error {
	if req.ForChannel && req.Nick == "" && req.PreviewNick == "" && s.ch.GiveName != nil {
		return nil
	}
	draw, err := s.namePool.AssignNew(id, req.Nick, req.PreviewNick, req.ForChannel)
	if err != nil {
		return err
	}
	if draw.Low && s.relay != nil {
		s.relay.Note(id, assemble.NamePoolLow(s.ownName(), draw.Remaining, draw.Empty))
	}
	return nil
}
