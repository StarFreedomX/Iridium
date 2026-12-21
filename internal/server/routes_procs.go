package server

import (
	"cmp"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/prochost"
	"github.com/kumoSleeping/iridium/internal/procmon"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/version"
)

// wireProcSources connects read-only external process sources (live hosted agents
// and the Cloudflare tunnel) to s.Procs without coupling session or public to prochost.
func (s *Server) wireProcSources() {
	if s.Procs == nil {
		return
	}
	selfPID := os.Getpid()
	selfStarted := time.Now().UnixMilli()
	s.Procs.AddSource("self", prochost.SourceFunc(func() []prochost.External {
		return []prochost.External{{
			ID:        "iridium",
			Name:      cmp.Or(s.ownName(), "Iridium"),
			Kind:      prochost.KindSelf,
			Version:   version.Version,
			StartedAt: selfStarted,
			SelfOnly:  true,
			PIDs:      func() []int { return []int{selfPID} },
			StateFn:   func() string { return "running" },
		}}
	}))
	s.Procs.AddSource("agents", prochost.SourceFunc(func() []prochost.External {
		live := s.m.LiveAgents()
		out := make([]prochost.External, 0, len(live))
		for _, a := range live {
			dir := a.Dir
			starting := a.Starting
			out = append(out, prochost.External{
				ID:        "agent:" + a.ID,
				Name:      a.Name,
				Kind:      prochost.KindAgent,
				Unit:      a.Unit,
				Dir:       dir,
				Session:   a.ID,
				Agent:     a.Agent,
				StartedAt: a.StartedAt,
				PIDs: func() []int {
					if pid := hold.ReadPID(dir); pid > 0 {
						return []int{pid}
					}
					return nil
				},
				StateFn: func() string {
					if starting {
						return "starting"
					}
					return "running"
				},
			})
		}
		return out
	}))
	s.Procs.AddSource("tunnel", prochost.SourceFunc(func() []prochost.External {
		if s.Tunnel == nil {
			return nil
		}
		running, pid, unit, dir := s.Tunnel.Info()
		if !running {
			return nil
		}
		p := pid
		return []prochost.External{{
			ID:   "tunnel",
			Name: "Cloudflared",
			Kind: prochost.KindTunnel,
			Unit: unit,
			Dir:  dir,
			PIDs: func() []int {
				if p > 0 {
					return []int{p}
				}
				return nil
			},
			StateFn: func() string { return "running" },
		}}
	}))
	s.ss.Watch(func(n session.Notice) {
		switch n.Kind {
		case session.NoticeStarted, session.NoticeStatus, session.NoticeEnded, session.NoticeError:
			s.SyncProcs()
		}
	})
}

// SyncProcs refreshes external process sources in s.Procs (agents, tunnel).
func (s *Server) SyncProcs() {
	if s.Procs != nil {
		s.Procs.SyncSources()
	}
}

func (s *Server) procRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/internal/procs", s.procsAccess(s.procsList))
	mux.HandleFunc("POST /v1/internal/procs", s.procsAccess(s.procsCreate))
	mux.HandleFunc("POST /v1/internal/procs/clear-agents", s.procsAccess(s.procsClearAgents))
	mux.HandleFunc("PATCH /v1/internal/procs/{id}", s.procsAccess(s.procsPatch))
	mux.HandleFunc("POST /v1/internal/procs/{id}/start", s.procsAccess(s.procsStart))
	mux.HandleFunc("POST /v1/internal/procs/{id}/stop", s.procsAccess(s.procsStop))
	mux.HandleFunc("POST /v1/internal/procs/{id}/restart", s.procsAccess(s.procsRestart))
	mux.HandleFunc("GET /v1/internal/procs/{id}/logs", s.procsAccess(s.procsLogs))
	mux.HandleFunc("DELETE /v1/internal/procs/{id}", s.procsAccess(s.procsDelete))
}

func (s *Server) procsAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := callerOf(r)
		if err := s.may(c, store.Host, access.NeedBash); err != nil {
			s.forbid(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

func (s *Server) requireProcs(w http.ResponseWriter) *prochost.Manager {
	if s.Procs == nil {
		fail(w, http.StatusServiceUnavailable, "managed process host unavailable")
		return nil
	}
	return s.Procs
}

func convertProcSample(ps procmon.Sample) api.ProcSample {
	return api.ProcSample{
		At:           ps.At,
		CPUPercent:   ps.CPUPercent,
		MemBytes:     ps.MemBytes,
		ReadBPS:      ps.ReadBPS,
		WriteBPS:     ps.WriteBPS,
		PhysReadBPS:  ps.PhysReadBPS,
		PhysWriteBPS: ps.PhysWriteBPS,
		Procs:        ps.Procs,
	}
}

func convertProcHistory(in []procmon.Sample) []api.ProcSample {
	if len(in) == 0 {
		return nil
	}
	out := make([]api.ProcSample, len(in))
	for i, ps := range in {
		out[i] = convertProcSample(ps)
	}
	return out
}

func convertProcEntry(e prochost.Entry) api.ManagedProc {
	return api.ManagedProc{
		ID:        e.ID,
		Name:      e.Name,
		Kind:      string(e.Kind),
		State:     e.State,
		Unit:      e.Unit,
		Dir:       e.Dir,
		Version:   e.Version,
		Argv:      e.Argv,
		Cwd:       e.Cwd,
		Restart:         string(e.Restart),
		Port:            e.Port,
		RestartRequired: e.RestartRequired,
		PID:             e.PID,
		ExitCode:  e.ExitCode,
		Signal:    e.Signal,
		StartedAt: e.StartedAt,
		UpdatedAt: e.UpdatedAt,
		Session:   e.Session,
		Agent:     e.Agent,
		Latest:    convertProcSample(e.Latest),
		History:   convertProcHistory(e.History),
	}
}

func (s *Server) procsList(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	withHistory := r.URL.Query().Get("history") == "1" || r.URL.Query().Get("history") == "true"
	if withHistory {
		ph.TouchActive(10 * time.Second)
	}
	snap := ph.Snapshot(r.Context(), withHistory)

	// Build reverse-lookup maps for live agents (busy state + channel names/archive state).
	busyBySession := map[string]bool{}
	for _, a := range s.m.LiveAgents() {
		busyBySession[a.ID] = a.Busy
	}
	vis, _ := s.st.Visibility()

	procs := make([]api.ManagedProc, len(snap.Procs))
	for i, e := range snap.Procs {
		mp := convertProcEntry(e)
		if e.Kind == prochost.KindAgent && e.Session != "" {
			if name := s.ch.Name(e.Session); name != "" {
				mp.Name = name
			}
			mp.Busy = busyBySession[e.Session]
			for _, chID := range s.ch.Of(e.Session) {
				chName := chID
				if ch, ok := s.ch.Channel(chID); ok && ch.Name != "" {
					chName = ch.Name
				}
				archived := false
				if row, ok := vis.Row("", chID); ok && !row.Shown {
					archived = true
				}
				mp.Channels = append(mp.Channels, api.ProcChannel{
					ID:       chID,
					Name:     chName,
					Archived: archived,
				})
			}
		}
		procs[i] = mp
	}

	reply(w, http.StatusOK, api.ProcsSnapshot{
		At:      snap.At,
		Total:   convertProcSample(snap.Total),
		History: convertProcHistory(snap.History),
		Procs:   procs,
	})
}

func (s *Server) procsCreate(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	var req api.ProcSpec
	if !readJSON(w, r, &req) {
		return
	}
	e, err := ph.UpsertService(r.Context(), prochost.ServiceSpec{
		ID:      req.ID,
		Name:    req.Name,
		Argv:    req.Argv,
		Cwd:     req.Cwd,
		Env:     req.Env,
		Restart: prochost.RestartPolicy(req.Restart),
		Port:    req.Port,
		Start:   req.Start,
	})
	if err != nil {
		s.procErr(w, r, err)
		return
	}
	reply(w, http.StatusOK, convertProcEntry(e))
}

func (s *Server) procsPatch(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	var req api.ProcPatch
	if !readJSON(w, r, &req) {
		return
	}
	var rp *prochost.RestartPolicy
	if req.Restart != nil {
		v := prochost.RestartPolicy(*req.Restart)
		rp = &v
	}
	e, err := ph.PatchService(r.Context(), r.PathValue("id"), prochost.ServicePatch{
		Name:    req.Name,
		Argv:    req.Argv,
		Cwd:     req.Cwd,
		Env:     req.Env,
		Restart: rp,
		Port:    req.Port,
	})
	if err != nil {
		s.procErr(w, r, err)
		return
	}
	reply(w, http.StatusOK, convertProcEntry(e))
}

func (s *Server) procsStart(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	e, err := ph.StartService(r.Context(), r.PathValue("id"))
	if err != nil {
		s.procErr(w, r, err)
		return
	}
	reply(w, http.StatusOK, convertProcEntry(e))
}

func (s *Server) procsStop(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	id := r.PathValue("id")
	if sessID, ok := strings.CutPrefix(id, "agent:"); ok && sessID != "" {
		if err := s.stopSession(r.Context(), callerOf(r), sessID); err != nil {
			s.error(w, r, err)
			return
		}
		reply(w, http.StatusOK, api.ManagedProc{
			ID:      id,
			Name:    cmp.Or(s.ch.Name(sessID), sessID),
			Kind:    string(prochost.KindAgent),
			State:   "stopped",
			Session: sessID,
		})
		return
	}
	e, err := ph.StopService(r.Context(), id)
	if err != nil {
		s.procErr(w, r, err)
		return
	}
	reply(w, http.StatusOK, convertProcEntry(e))
}

func (s *Server) procsRestart(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	e, err := ph.RestartService(r.Context(), r.PathValue("id"))
	if err != nil {
		s.procErr(w, r, err)
		return
	}
	reply(w, http.StatusOK, convertProcEntry(e))
}

func (s *Server) procsLogs(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	tail := 200
	if raw := r.URL.Query().Get("tail"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			fail(w, http.StatusBadRequest, "invalid tail parameter")
			return
		}
		tail = n
	}
	stream := r.URL.Query().Get("stream")
	out, errLog, dir, err := ph.Logs(r.PathValue("id"), tail, stream)
	if err != nil {
		s.procErr(w, r, err)
		return
	}
	reply(w, http.StatusOK, api.ProcLogs{Out: out, Err: errLog, Dir: dir})
}

func (s *Server) procsDelete(w http.ResponseWriter, r *http.Request) {
	ph := s.requireProcs(w)
	if ph == nil {
		return
	}
	if err := ph.DeleteService(r.Context(), r.PathValue("id")); err != nil {
		s.procErr(w, r, err)
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) procsClearAgents(w http.ResponseWriter, r *http.Request) {
	var req api.ClearAgentsRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !readJSON(w, r, &req) {
			return
		}
	}
	c := callerOf(r)
	live := s.m.LiveAgents()
	stopped := 0
	for _, a := range live {
		if !req.All && a.Busy {
			continue
		}
		if err := s.stopSession(r.Context(), c, a.ID); err == nil {
			stopped++
		}
	}
	reply(w, http.StatusOK, api.ClearAgentsReply{OK: true, Stopped: stopped})
}

func (s *Server) procErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, prochost.ErrNotFound):
		refuse(w, http.StatusNotFound, "no_such_proc", err.Error())
	case errors.Is(err, prochost.ErrBadSpec):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, prochost.ErrReadOnly):
		refuse(w, http.StatusConflict, "read_only_proc", err.Error())
	case errors.Is(err, prochost.ErrStopTimeout):
		fail(w, http.StatusGatewayTimeout, err.Error())
	default:
		s.error(w, r, err)
	}
}
