package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/cuhost"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/ipo"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/store"
)

func (s *Server) ipoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/internal/phones/run", s.ipoRun)
	mux.HandleFunc("POST /v1/internal/phones/input", s.ipoInput)
	mux.HandleFunc("GET /v1/internal/phones/stream", s.ipoStream)
}

func (s *Server) ipoCallerOK(c caller) bool {
	if c.Host() || c.Web() || c.socket || c.commandSocket {
		return true
	}
	l, ok := s.linkOf(c)
	return ok && !l.ReceiveOnly
}

func (s *Server) ipoPeerOldMsg(nodeID string) string {
	return "对面节点 " + s.nodeName(nodeID) + " 的 Iridium 版本较旧，还不支持 ipo，请先更新对面节点"
}

func isIPOPeerOldResponse(status int, body []byte) bool {
	if status == http.StatusMethodNotAllowed || status == http.StatusNotImplemented {
		return true
	}
	if status != http.StatusNotFound {
		return false
	}
	var e api.Error
	if json.Unmarshal(body, &e) == nil && e.Code != "" {
		if e.Code == fault.NoSuchPhone.Code || e.Code == fault.NoSuchComputer.Code {
			return false
		}
	}
	return true
}

func (s *Server) ipoRun(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !s.ipoCallerOK(c) {
		s.forbid(w, r, access.ErrManage)
		return
	}
	var req api.PhoneRun
	if !readJSON(w, r, &req) {
		return
	}
	req.By = s.cuBy(c, req.By)
	ref := strings.TrimSpace(req.Phone)
	if ref == "" {
		refuse(w, fault.BadRequest, "missing phone (<name>@<node>)")
		return
	}
	at, err := s.placeID(c, ref)
	if placeError(w, err) {
		return
	}
	if err != nil {
		s.error(w, r, err)
		return
	}
	switch at.Kind {
	case placeHere, placeComputer:
		refuse(w, fault.BadPlace, ref+" 是电脑，请改用 icu")
	case placeCaller:
		req.Phone = at.ID
		setJSON(r, req)
		if !s.toCaller(w, r) {
			placeError(w, s.callerDown(c))
		}
	case placeNode:
		if err := s.mayReachNode(c, at.ID); err != nil {
			s.forbid(w, r, err)
			return
		}
		targetName := at.Computer
		targetHost := place.At(targetName, s.nodeName(at.ID))
		if targetName == "" {
			refuse(w, fault.BadPlace, ref+" 是节点，请指定手机 <手机>@<节点>")
			return
		}
		fwd := req
		fwd.Phone = place.At(targetName, at.ID)
		setJSON(r, fwd)
		resp := s.nodeResponse(w, r, at.ID, "/v1/internal/phones/run")
		if resp == nil {
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if isIPOPeerOldResponse(resp.StatusCode, body) {
			refuse(w, fault.PeerOld, s.ipoPeerOldMsg(at.ID))
			return
		}
		w.Header().Set("Content-Type", cmp.Or(resp.Header.Get("Content-Type"), "application/json"))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
		if resp.StatusCode == http.StatusOK && c.session != "" {
			var parsed api.CUResult
			if json.Unmarshal(body, &parsed) == nil {
				s.recordCUActivityWithKind(c, api.CURun{Script: req.Script}, targetHost, "phone", parsed)
			}
		}
	case placePhone:
		// Authorize FIRST before parsing or running any command (zero commands on 403).
		if err := s.may(c, store.PhoneMachine(at.ID), access.NeedBash); err != nil {
			s.forbid(w, r, err)
			return
		}
		cmds, err := ipo.ParseScript(req.Script)
		if err != nil {
			refuse(w, fault.BadRequest, err.Error())
			return
		}
		ph, err := s.st.Phone(at.ID)
		if err != nil {
			s.phoneError(w, r, err)
			return
		}
		wantImage := req.Image == nil || *req.Image
		target, runner := s.phoneExecTarget(ph)
		auth := func() error { return s.may(c, store.PhoneMachine(at.ID), access.NeedBash) }
		res := s.ipo.Exec(r.Context(), target, runner, cuSession(c, req.Session), cmds, wantImage, req.NoZones, req.Force, auth)
		res.HostOS = "android"
		targetHost := place.At(ph.Name, s.ownName())
		if c.session != "" {
			s.recordCUActivityWithKind(c, api.CURun{Script: req.Script}, targetHost, "phone", res)
		}
		reply(w, http.StatusOK, res)
	default:
		refuse(w, fault.NoSuchPhone, "no such phone: "+ref)
	}
}

func (s *Server) ipoInput(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !s.ipoCallerOK(c) {
		s.forbid(w, r, access.ErrManage)
		return
	}
	if c.byAgent() || (c.Node && strings.HasPrefix(c.Login, ident.AgentPrefix)) {
		s.forbid(w, r, errApprove)
		return
	}
	var req api.PhoneInput
	if !readJSON(w, r, &req) {
		return
	}
	ref := strings.TrimSpace(req.Phone)
	if ref == "" {
		refuse(w, fault.BadRequest, "missing phone (<name>@<node>)")
		return
	}
	at, err := s.placeID(c, ref)
	if placeError(w, err) {
		return
	}
	if err != nil {
		s.error(w, r, err)
		return
	}
	switch at.Kind {
	case placeHere, placeComputer:
		refuse(w, fault.BadPlace, ref+" 是电脑，请改用 icu")
	case placeCaller:
		req.Phone = at.ID
		setJSON(r, req)
		if !s.toCaller(w, r) {
			placeError(w, s.callerDown(c))
		}
	case placeNode:
		if err := s.mayReachNode(c, at.ID); err != nil {
			s.forbid(w, r, err)
			return
		}
		if at.Computer == "" {
			refuse(w, fault.BadPlace, ref+" 是节点，请指定手机 <手机>@<节点>")
			return
		}
		fwd := req
		fwd.Phone = place.At(at.Computer, at.ID)
		setJSON(r, fwd)
		resp := s.nodeResponse(w, r, at.ID, "/v1/internal/phones/input")
		if resp == nil {
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if isIPOPeerOldResponse(resp.StatusCode, body) {
			refuse(w, fault.PeerOld, s.ipoPeerOldMsg(at.ID))
			return
		}
		w.Header().Set("Content-Type", cmp.Or(resp.Header.Get("Content-Type"), "application/json"))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
	case placePhone:
		if err := s.may(c, store.PhoneMachine(at.ID), access.NeedBash); err != nil {
			s.forbid(w, r, err)
			return
		}
		ph, err := s.st.Phone(at.ID)
		if err != nil {
			s.phoneError(w, r, err)
			return
		}
		target, runner := s.phoneExecTarget(ph)
		res, code := s.ipo.HumanInput(r.Context(), target, runner, req)
		if !res.OK {
			refuse(w, phoneInputFaultKind(code), res.Error)
			return
		}
		s.pokePhoneStream(ph.ID)
		reply(w, http.StatusOK, res)
	default:
		refuse(w, fault.NoSuchPhone, "no such phone: "+ref)
	}
}

var phoneInputFaults = map[string]*fault.Kind{
	"bad_request": fault.BadRequest, "bad_serial": fault.BadSerial,
	"phone_screen_off": fault.PhoneScreenOff, "phone_locked": fault.PhoneLocked, "phone_secure": fault.PhoneSecure,
	"computer_offline": fault.Offline, "no_shell": fault.PhoneNoShell, "unauthorized": fault.PhoneUnauthorized,
	"no_adb": fault.PhoneNoADB, "timeout": fault.Timeout,
	"disconnected": fault.PhoneDisconnected, "no_usb_permission": fault.PhoneDisconnected, "offline": fault.PhoneDisconnected,
}

func phoneInputFaultKind(code string) *fault.Kind {
	if k := phoneInputFaults[code]; k != nil {
		return k
	}
	return fault.PhoneCommandFailed
}

func (s *Server) pokePhoneStream(phoneID string) {
	s.phoneStreams.mu.Lock()
	h := s.phoneStreams.m[phoneID]
	s.phoneStreams.mu.Unlock()
	if h == nil {
		return
	}
	select {
	case h.poke <- struct{}{}:
	default:
	}
}

func (s *Server) ipoStream(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !s.ipoCallerOK(c) {
		s.forbid(w, r, access.ErrManage)
		return
	}
	ref := strings.TrimSpace(r.URL.Query().Get("phone"))
	if ref == "" {
		refuse(w, fault.BadRequest, "missing phone (<name>@<node>)")
		return
	}
	at, err := s.placeID(c, ref)
	if placeError(w, err) {
		return
	}
	if err != nil {
		s.error(w, r, err)
		return
	}
	switch at.Kind {
	case placeHere, placeComputer:
		refuse(w, fault.BadPlace, ref+" 是电脑，请改用 icu")
	case placeNode:
		if err := s.mayReachNode(c, at.ID); err != nil {
			s.forbid(w, r, err)
			return
		}
		if at.Computer == "" {
			refuse(w, fault.BadPlace, ref+" 是节点，请指定手机 <手机>@<节点>")
			return
		}
		q := make(url.Values)
		q.Set("phone", place.At(at.Computer, at.ID))
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.RawQuery = q.Encode()
		resp := s.nodeResponse(w, fwdReq, at.ID, "/v1/internal/phones/stream")
		if resp == nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			if isIPOPeerOldResponse(resp.StatusCode, body) {
				refuse(w, fault.PeerOld, s.ipoPeerOldMsg(at.ID))
				return
			}
			w.Header().Set("Content-Type", cmp.Or(resp.Header.Get("Content-Type"), "application/json"))
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(resp.StatusCode)
			_, _ = w.Write(body)
			return
		}
		s.beginCUStreamHeaders(w)
		fl, _ := w.(http.Flusher)
		buf := make([]byte, 32*1024)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := w.Write(buf[:n]); werr != nil {
					return
				}
				if fl != nil {
					fl.Flush()
				}
			}
			if err != nil {
				return
			}
		}
	case placePhone:
		s.servePhoneStream(w, r, c, at.ID)
	default:
		refuse(w, fault.NoSuchPhone, "no such phone: "+ref)
	}
}

type phoneStreamHubs struct {
	mu sync.Mutex
	m  map[string]*phoneStreamHub
}

type phoneStreamMsg struct {
	pkt   []byte
	isErr bool
}

type phoneStreamSub struct {
	ch       chan phoneStreamMsg
	needFull bool
}

type phoneStreamHub struct {
	s           *Server
	phoneID     string
	hostName    string
	target      ipo.Target
	runner      ipo.Runner
	ctx         context.Context
	cancel      context.CancelFunc
	gen         uint64
	poke        chan struct{}
	subs        map[*phoneStreamSub]struct{}
	lastFullPkt []byte
	lastErrPkt  []byte
}

func (s *Server) joinPhoneStream(ph store.Phone) (*phoneStreamHub, *phoneStreamSub) {
	hostName := place.At(ph.Name, s.ownName())
	target, runner := s.phoneExecTarget(ph)

	s.phoneStreams.mu.Lock()
	defer s.phoneStreams.mu.Unlock()
	if s.phoneStreams.m == nil {
		s.phoneStreams.m = map[string]*phoneStreamHub{}
	}
	h := s.phoneStreams.m[ph.ID]
	start := false
	if h == nil {
		ctx, cancel := context.WithCancel(context.Background())
		h = &phoneStreamHub{
			s:        s,
			phoneID:  ph.ID,
			hostName: hostName,
			target:   target,
			runner:   runner,
			ctx:      ctx,
			cancel:   cancel,
			poke:     make(chan struct{}, 1),
			subs:     map[*phoneStreamSub]struct{}{},
		}
		s.phoneStreams.m[ph.ID] = h
		start = true
	} else {
		h.hostName = hostName
		h.target = target
		h.runner = runner
	}
	sub := &phoneStreamSub{ch: make(chan phoneStreamMsg, 4)}
	switch {
	case h.lastErrPkt != nil:
		sub.ch <- phoneStreamMsg{pkt: h.lastErrPkt, isErr: true}
		sub.needFull = true
	case h.lastFullPkt != nil:
		sub.ch <- phoneStreamMsg{pkt: h.lastFullPkt}
	default:
		sub.needFull = true
	}
	h.subs[sub] = struct{}{}
	if start {
		go h.run()
	}
	return h, sub
}

func (s *Server) updatePhoneStream(ph store.Phone) {
	hostName := place.At(ph.Name, s.ownName())
	target, runner := s.phoneExecTarget(ph)

	s.phoneStreams.mu.Lock()
	defer s.phoneStreams.mu.Unlock()
	h := s.phoneStreams.m[ph.ID]
	if h == nil {
		return
	}
	h.hostName = hostName
	h.target = target
	h.runner = runner
	h.gen++
	h.lastFullPkt = nil
	h.lastErrPkt = nil
	for sub := range h.subs {
		sub.needFull = true
	}
	select {
	case h.poke <- struct{}{}:
	default:
	}
}

func (s *Server) stopPhoneStream(phoneID string) {
	s.phoneStreams.mu.Lock()
	defer s.phoneStreams.mu.Unlock()
	h := s.phoneStreams.m[phoneID]
	if h == nil {
		return
	}
	delete(s.phoneStreams.m, phoneID)
	h.lastFullPkt = nil
	h.lastErrPkt = nil
	h.cancel()
}

func (s *Server) leavePhoneStream(phoneID string, h *phoneStreamHub, sub *phoneStreamSub) {
	s.phoneStreams.mu.Lock()
	defer s.phoneStreams.mu.Unlock()
	delete(h.subs, sub)
	if len(h.subs) == 0 && s.phoneStreams.m[phoneID] == h {
		delete(s.phoneStreams.m, phoneID)
		h.lastFullPkt = nil
		h.lastErrPkt = nil
		h.cancel()
	}
}

func (h *phoneStreamHub) broadcast(gen uint64, fullPkt, patchPkt []byte, isErr bool) {
	h.s.phoneStreams.mu.Lock()
	defer h.s.phoneStreams.mu.Unlock()
	if h.ctx.Err() != nil || h.gen != gen {
		return
	}
	if isErr {
		h.lastFullPkt = nil
		h.lastErrPkt = fullPkt
	} else if fullPkt != nil {
		h.lastFullPkt = fullPkt
		h.lastErrPkt = nil
	}
	for sub := range h.subs {
		pkt := patchPkt
		if pkt == nil || isErr || sub.needFull {
			pkt = fullPkt
		}
		if pkt == nil {
			continue
		}
		msg := phoneStreamMsg{pkt: pkt, isErr: isErr}
		if isErr {
			select {
			case sub.ch <- msg:
			default:
				select {
				case <-sub.ch:
				default:
				}
				select {
				case sub.ch <- msg:
				default:
				}
			}
			sub.needFull = true
			continue
		}
		select {
		case sub.ch <- msg:
			sub.needFull = false
		default:
			sub.needFull = true
		}
	}
}

func encodeCUStreamDelta(hostName string, seq int64, df *icu.DeltaFrame) ([]byte, error) {
	kind := "patch"
	if df.Full {
		kind = "full"
	}
	hdr := api.CUStreamHeader{
		Seq:   seq,
		Kind:  kind,
		MIME:  cmp.Or(df.MIME, "image/jpeg"),
		W:     df.W,
		H:     df.H,
		Host:  hostName,
		OS:    "android",
		FPS:   1,
		Bytes: df.TotalBytes,
	}
	for _, pt := range df.Patches {
		hdr.Patches = append(hdr.Patches, api.CUStreamPatch{
			X: pt.X, Y: pt.Y, W: pt.W, H: pt.H, Len: len(pt.Data),
		})
	}
	return cuhost.EncodePacket(hdr, df.Patches...)
}

func (h *phoneStreamHub) run() {
	var seq int64
	var prev *image.RGBA
	for {
		if h.ctx.Err() != nil {
			return
		}
		start := time.Now()
		h.s.phoneStreams.mu.Lock()
		hostName, target, runner, gen := h.hostName, h.target, h.runner, h.gen
		h.s.phoneStreams.mu.Unlock()

		img, se, err := h.s.ipo.CaptureLiveFrame(h.ctx, target, runner)
		if h.ctx.Err() != nil {
			return
		}
		h.s.phoneStreams.mu.Lock()
		changed := h.gen != gen
		h.s.phoneStreams.mu.Unlock()
		if changed {
			prev = nil
			continue
		}
		seq++
		switch {
		case se != nil:
			prev = nil
			if pkt, e := cuhost.EncodePacket(api.CUStreamHeader{
				Seq:       seq,
				Kind:      "error",
				Host:      hostName,
				OS:        "android",
				ErrorCode: se.State,
				Error:     se.Message,
				Clear:     se.Clear,
			}); e == nil {
				h.broadcast(gen, pkt, pkt, true)
			}
		case errors.Is(err, context.Canceled):
			prev = nil
			select {
			case <-h.ctx.Done():
				return
			case <-h.poke:
			case <-time.After(2 * time.Second):
			}
			continue
		case err != nil:
			prev = nil
			var ae *ipo.ADBError
			code, msg := "", err.Error()
			if errors.As(err, &ae) {
				code, msg = ae.Code, ae.Message
			} else if errors.Is(err, context.DeadlineExceeded) {
				code, msg = "timeout", "手机响应超时"
			}
			if pkt, e := cuhost.EncodePacket(api.CUStreamHeader{
				Seq:       seq,
				Kind:      "error",
				Host:      hostName,
				OS:        "android",
				ErrorCode: code,
				Error:     msg,
				Clear:     true,
			}); e == nil {
				h.broadcast(gen, pkt, pkt, true)
			}
		default:
			df, encErr := icu.EncodeDeltaFrame(prev, img, 75, prev == nil)
			if encErr != nil {
				prev = nil
				continue
			}
			if !df.Changed {
				if pkt, e := cuhost.EncodePacket(api.CUStreamHeader{
					Seq: seq, Kind: "keepalive", Host: hostName, OS: "android", FPS: 1,
				}); e == nil {
					h.broadcast(gen, nil, pkt, false)
				}
			} else {
				prev = img
				patchPkt, pe := encodeCUStreamDelta(hostName, seq, &df)
				if pe != nil {
					prev = nil
					continue
				}
				fullPkt := patchPkt
				if !df.Full {
					if fdf, fe := icu.EncodeDeltaFrame(nil, img, 75, true); fe == nil {
						if fp, fe2 := encodeCUStreamDelta(hostName, seq, &fdf); fe2 == nil {
							fullPkt = fp
						}
					}
				}
				h.broadcast(gen, fullPkt, patchPkt, false)
			}
		}
		wait := time.Second - time.Since(start)
		if wait <= 0 {
			wait = 100 * time.Millisecond
		}
		select {
		case <-h.ctx.Done():
			return
		case <-h.poke:
			prev = nil
		case <-time.After(wait):
		}
	}
}

func (s *Server) servePhoneStream(w http.ResponseWriter, r *http.Request, c caller, phoneID string) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	release, err := s.admit(c, store.PhoneMachine(phoneID), access.NeedBash, cancel)
	if err != nil {
		s.forbid(w, r, err)
		return
	}
	defer release()

	ph, err := s.st.Phone(phoneID)
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	s.beginCUStreamHeaders(w)
	fl, _ := w.(http.Flusher)

	hub, sub := s.joinPhoneStream(ph)
	defer s.leavePhoneStream(ph.ID, hub, sub)

	for {
		select {
		case <-ctx.Done():
			return
		case <-hub.ctx.Done():
			return
		case msg := <-sub.ch:
			if _, err := w.Write(msg.pkt); err != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
		}
	}
}
