package server

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/cmdline"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

const (
	adbTimeout     = 10 * time.Second
	minAndroidSDK  = 30
	phonePropsExpr = "getprop ro.build.version.sdk; getprop ro.build.version.release; getprop ro.product.model"
)

var (
	errNoADB      = errors.New("adb not found") // internal: mapped to api.PhoneNoADB
	phoneSerialRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
)

// adbStartError marks failures where a command could not be launched on the target computer.
type adbStartError struct{ err error } // internal: wraps underlying rpc/capability error

func (e adbStartError) Error() string { return e.err.Error() }
func (e adbStartError) Unwrap() error { return e.err }

type adbExec interface {
	run(ctx context.Context, adbPath string, args ...string) (string, error)
}

type hostADBExec struct{}

func (hostADBExec) run(ctx context.Context, adbPath string, args ...string) (string, error) {
	prog, err := exec.LookPath(cmp.Or(adbPath, "adb"))
	if err != nil {
		return "", errNoADB
	}
	cmd := exec.CommandContext(ctx, prog, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
			return "", errNoADB
		}
		return stdout.String() + "\n" + stderr.String(), err
	}
	return stdout.String(), nil
}

type remoteADBExec struct {
	s       *Server
	machine string
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func (r remoteADBExec) run(ctx context.Context, adbPath string, args ...string) (string, error) {
	if r.s.Remote == nil {
		return "", session.ErrOffline
	}
	mc := r.s.Remote.Find(r.machine)
	if mc == nil {
		return "", session.ErrOffline
	}
	hi, ok := mc.Hello()
	if !ok || hi == nil {
		return "", session.ErrOffline
	}
	if !hi.ShellOn() {
		return "", session.ErrNoShell
	}
	if !mc.Has(wire.CapRun) {
		return "", adbStartError{errNoTerm}
	}
	var shell, line string
	if hi.OS != "windows" {
		shell = cmdline.Sh
		qArgs := make([]string, len(args))
		for i, a := range args {
			qArgs[i] = shQuote(a)
		}
		if adbPath == "" {
			line = "command -v adb >/dev/null 2>&1 || exit 127; adb " + strings.Join(qArgs, " ")
		} else {
			q := shQuote(adbPath)
			line = "[ -f " + q + " ] && [ -x " + q + " ] || exit 127; " + q + " " + strings.Join(qArgs, " ")
		}
	} else {
		if !mc.Has(wire.CapRunPS) {
			return "", adbStartError{session.ErrNoPS}
		}
		shell = cmdline.PS
		qArgs := make([]string, len(args))
		for i, a := range args {
			qArgs[i] = psQuote(a)
		}
		if adbPath == "" {
			line = "$p = Get-Command adb -ErrorAction SilentlyContinue; if (-not $p) { exit 127 }; & $p.Source " + strings.Join(qArgs, " ")
		} else {
			q := psQuote(adbPath)
			line = "if (-not (Test-Path -LiteralPath " + q + " -PathType Leaf)) { exit 127 }; & " + q + " " + strings.Join(qArgs, " ")
		}
	}
	run, err := mc.Run(ctx, shell, line, "", nil)
	if err != nil {
		switch {
		case errors.Is(err, wire.ErrOffline):
			return "", session.ErrOffline
		case wire.IsCode(err, wire.CodeDenied):
			return "", session.ErrNoShell
		default:
			return "", adbStartError{err}
		}
	}
	var stdout, stderr strings.Builder
	for {
		ev, err := run.Next(ctx)
		if errors.Is(err, io.EOF) {
			return stdout.String(), nil
		}
		if err != nil {
			stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = run.Stop(stopCtx)
			cancel()
			return "", err
		}
		if ev.Gone {
			return "", session.ErrOffline
		}
		if ev.Data != "" {
			if ev.Err {
				stderr.WriteString(ev.Data)
			} else {
				stdout.WriteString(ev.Data)
			}
		}
		if ev.Exit != nil {
			if ev.Exit.Code != nil && *ev.Exit.Code == 127 {
				return "", errNoADB
			}
			if ev.Exit.Code == nil || *ev.Exit.Code != 0 {
				code := -1
				if ev.Exit.Code != nil {
					code = *ev.Exit.Code
				}
				return stdout.String() + "\n" + stderr.String(), fmt.Errorf("adb exit %d", code)
			}
			return stdout.String(), nil
		}
	}
}

func (s *Server) adbOn(machine string) adbExec {
	if s.adbExecFor != nil {
		return s.adbExecFor(machine)
	}
	if machine == store.Host {
		return hostADBExec{}
	}
	return remoteADBExec{s: s, machine: machine}
}

func validADBPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return "", fault.New(fault.BadPath, "adb path contains control characters")
		}
	}
	return p, nil
}

func validPhoneSerial(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !phoneSerialRe.MatchString(s) {
		return "", fault.New(fault.BadSerial, "invalid adb serial")
	}
	return s, nil
}

type adbDeviceRow struct {
	serial string
	state  api.PhoneState
	reason string
	model  string
	online bool
}

func parseADBDevices(out string) []adbDeviceRow {
	var rows []adbDeviceRow
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "List of devices attached") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		row := adbDeviceRow{serial: fields[0]}
		status := fields[1]
		switch {
		case status == "device":
			row.online = true
			row.state = api.PhoneReady
		case status == "unauthorized":
			row.state = api.PhoneUnauthorized
		case status == "no" && len(fields) >= 3 && fields[2] == "permissions":
			row.state = api.PhoneDisconnected
			row.reason = "no_usb_permission"
		default:
			row.state = api.PhoneDisconnected
			row.reason = "offline"
		}
		for _, f := range fields[2:] {
			if v, ok := strings.CutPrefix(f, "model:"); ok && v != "" {
				row.model = strings.ReplaceAll(v, "_", " ")
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func probeDeviceProps(ctx context.Context, execer adbExec, adbPath, serial, fallbackModel string) (api.PhoneState, string, string) {
	pctx, cancel := context.WithTimeout(ctx, adbTimeout)
	defer cancel()
	out, err := execer.run(pctx, adbPath, "-s", serial, "shell", phonePropsExpr)
	if err != nil {
		var se adbStartError
		low := strings.ToLower(out)
		switch {
		case errors.Is(err, session.ErrOffline):
			return api.PhoneComputerOffline, "", fallbackModel
		case errors.Is(err, session.ErrNoShell):
			return api.PhoneNoShell, "", fallbackModel
		case errors.Is(err, errNoADB):
			return api.PhoneNoADB, "", fallbackModel
		case errors.As(err, &se):
			return api.PhoneDisconnected, "command_failed", fallbackModel
		case strings.Contains(low, "unauthorized"):
			return api.PhoneUnauthorized, "", fallbackModel
		case strings.Contains(low, "no permissions"):
			return api.PhoneDisconnected, "no_usb_permission", fallbackModel
		default:
			return api.PhoneDisconnected, "offline", fallbackModel
		}
	}
	var vals []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(strings.TrimSuffix(l, "\r"))
		if strings.HasPrefix(l, "*") {
			continue
		}
		vals = append(vals, l)
	}
	var sdk int
	var release, model string
	if len(vals) > 0 {
		sdk, _ = strconv.Atoi(vals[0])
	}
	if len(vals) > 1 {
		release = vals[1]
	}
	if len(vals) > 2 {
		model = vals[2]
	}
	if model == "" {
		model = fallbackModel
	}
	if sdk > 0 && sdk < minAndroidSDK {
		reason := ""
		if release != "" {
			reason = "Android " + release
		}
		return api.PhoneTooOld, reason, model
	}
	return api.PhoneReady, "", model
}

type adbGroupResult struct {
	state  api.PhoneState
	reason string
	start  error
	rows   map[string]adbDeviceRow
	order  []string
}

func (s *Server) listADBGroup(ctx context.Context, machine, adbPath string) adbGroupResult {
	pctx, cancel := context.WithTimeout(ctx, adbTimeout)
	defer cancel()
	execer := s.adbOn(machine)
	out, err := execer.run(pctx, adbPath, "devices", "-l")
	if err != nil {
		var se adbStartError
		switch {
		case errors.Is(err, errNoADB):
			return adbGroupResult{state: api.PhoneNoADB}
		case errors.Is(err, session.ErrOffline):
			return adbGroupResult{state: api.PhoneComputerOffline}
		case errors.Is(err, session.ErrNoShell):
			return adbGroupResult{state: api.PhoneNoShell}
		case errors.As(err, &se):
			return adbGroupResult{state: api.PhoneDisconnected, reason: "command_failed", start: se.err}
		default:
			return adbGroupResult{state: api.PhoneDisconnected}
		}
	}
	parsed := parseADBDevices(out)
	res := adbGroupResult{
		state: api.PhoneReady,
		rows:  make(map[string]adbDeviceRow, len(parsed)),
		order: make([]string, 0, len(parsed)),
	}
	for _, row := range parsed {
		if _, dup := res.rows[row.serial]; !dup {
			res.order = append(res.order, row.serial)
		}
		res.rows[row.serial] = row
	}
	return res
}

func resolvePhoneFromGroup(ctx context.Context, execer adbExec, adbPath, serial string, grp adbGroupResult) (api.PhoneState, string, string) {
	if grp.state != api.PhoneReady {
		return grp.state, grp.reason, ""
	}
	row, ok := grp.rows[serial]
	if !ok {
		return api.PhoneDisconnected, "", ""
	}
	if !row.online {
		return row.state, row.reason, row.model
	}
	return probeDeviceProps(ctx, execer, adbPath, serial, row.model)
}

func (s *Server) probeOnePhone(ctx context.Context, p store.Phone) (api.PhoneState, string, string) {
	grp := s.listADBGroup(ctx, p.Machine, p.ADB)
	return resolvePhoneFromGroup(ctx, s.adbOn(p.Machine), p.ADB, p.Serial, grp)
}

func (s *Server) phoneMachineName(machine string) string {
	if machine == store.Host {
		return s.ownName()
	}
	if info, ok := s.gate().Endpoint(machine); ok {
		return cmp.Or(info.Name, info.ID)
	}
	return machine
}

func (s *Server) parsePhoneMachine(raw string) (id string, ok bool) {
	m := strings.TrimSpace(raw)
	if m == store.Host || m == "local" {
		return store.Host, true
	}
	info, found := s.computerInfo(m)
	if !found {
		return "", false
	}
	return info.ID, true
}

func (s *Server) checkPhoneName(raw, exceptID string) (string, error) {
	n, err := gate.NormalizeName(raw)
	if err != nil {
		return "", err
	}
	k := gate.NameKey(n)
	for _, e := range s.gate().Access().Endpoints {
		if e.Kind == gate.KindChannel && e.Type == api.TypeComputer && gate.NameKey(e.Name) == k {
			return "", gate.ErrNameTaken
		}
	}
	if s.st.PhoneNameTaken(n, exceptID) {
		return "", gate.ErrNameTaken
	}
	return n, nil
}

func (s *Server) phoneError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, gate.ErrNameTaken):
		refuse(w, fault.NameTaken, "name is already taken by a computer or phone")
	case errors.Is(err, store.ErrPhoneTaken):
		refuse(w, fault.PhoneTaken, "that phone is added on that computer already")
	case errors.Is(err, store.ErrNoPhone):
		refuse(w, fault.NoSuchPhone, "no such phone")
	default:
		s.gateDone(w, r, err)
	}
}

func (s *Server) phoneAPI(p store.Phone, state api.PhoneState, reason, model string, use, manage bool) api.Phone {
	adb := ""
	if manage {
		adb = p.ADB
	}
	return api.Phone{
		ID:          p.ID,
		Name:        p.Name,
		Machine:     p.Machine,
		MachineName: s.phoneMachineName(p.Machine),
		Serial:      p.Serial,
		Model:       model,
		ADB:         adb,
		State:       state,
		Reason:      reason,
		Master:      s.phoneMaster(p.Machine),
		Use:         use,
		Manage:      manage,
	}
}

func (s *Server) phoneMaster(machine string) string {
	if list, err := s.st.AccessList(machine); err == nil {
		return list.Master
	}
	return ""
}

func (s *Server) phoneRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/internal/phones", s.listPhones)
	mux.HandleFunc("GET /v1/internal/phones/attached", s.attachedPhones)
	mux.HandleFunc("POST /v1/internal/phones", s.createPhone)
	mux.HandleFunc("PATCH /v1/internal/phones/{id}", s.patchPhone)
	mux.HandleFunc("DELETE /v1/internal/phones/{id}", s.deletePhone)
}

func (s *Server) listPhones(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !c.Host() && !c.Web() && !c.socket && !c.commandSocket {
		s.forbid(w, r, access.ErrManage)
		return
	}
	all, err := s.st.Phones()
	if err != nil {
		s.error(w, r, err)
		return
	}
	type visible struct {
		p      store.Phone
		use    bool
		manage bool
	}
	var vis []visible
	for _, p := range all {
		use := s.may(c, store.PhoneMachine(p.ID), access.NeedBash) == nil
		manage := s.canManagePhone(c, p)
		if use || manage {
			vis = append(vis, visible{p: p, use: use, manage: manage})
		}
	}
	if len(vis) == 0 {
		reply(w, http.StatusOK, api.Phones{Phones: []api.Phone{}})
		return
	}
	type grpKey struct{ machine, adb string }
	uniqueKeys := make([]grpKey, 0, len(vis))
	seen := make(map[grpKey]bool, len(vis))
	for _, v := range vis {
		k := grpKey{machine: v.p.Machine, adb: v.p.ADB}
		if !seen[k] {
			seen[k] = true
			uniqueKeys = append(uniqueKeys, k)
		}
	}
	grpResults := make([]adbGroupResult, len(uniqueKeys))
	var wg sync.WaitGroup
	for i, k := range uniqueKeys {
		wg.Add(1)
		go func(idx int, key grpKey) {
			defer wg.Done()
			grpResults[idx] = s.listADBGroup(r.Context(), key.machine, key.adb)
		}(i, k)
	}
	wg.Wait()
	groups := make(map[grpKey]adbGroupResult, len(uniqueKeys))
	for i, k := range uniqueKeys {
		groups[k] = grpResults[i]
	}
	out := make([]api.Phone, len(vis))
	for i, v := range vis {
		wg.Add(1)
		go func(idx int, item visible) {
			defer wg.Done()
			p := item.p
			grp := groups[grpKey{machine: p.Machine, adb: p.ADB}]
			state, reason, probedModel := resolvePhoneFromGroup(r.Context(), s.adbOn(p.Machine), p.ADB, p.Serial, grp)
			model := p.Model
			if probedModel != "" {
				if model == "" {
					_ = s.st.SetPhoneModel(p.ID, probedModel)
				}
				model = probedModel
			}
			out[idx] = s.phoneAPI(p, state, reason, model, item.use, item.manage)
		}(i, v)
	}
	wg.Wait()
	reply(w, http.StatusOK, api.Phones{Phones: out})
}

func (s *Server) attachedPhones(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !c.person() {
		s.forbid(w, r, errApprove)
		return
	}
	rawMachine := strings.TrimSpace(r.URL.Query().Get("machine"))
	if rawMachine == "" {
		refuse(w, fault.BadRequest, "missing machine")
		return
	}
	machine, ok := s.parsePhoneMachine(rawMachine)
	if !ok {
		refuse(w, fault.NoSuchComputer, "no such computer")
		return
	}
	if !s.canManageComputerPhones(c, machine) {
		s.forbid(w, r, access.ErrManage)
		return
	}
	adbPath, err := validADBPath(r.URL.Query().Get("adb"))
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	grp := s.listADBGroup(r.Context(), machine, adbPath)
	if grp.start != nil {
		s.phoneError(w, r, grp.start)
		return
	}
	if grp.state != api.PhoneReady {
		reply(w, http.StatusOK, api.AttachedPhones{State: grp.state, Devices: []api.AttachedPhone{}})
		return
	}
	existing := map[string]string{}
	if phones, err := s.st.Phones(); err == nil {
		for _, p := range phones {
			if p.Machine == machine {
				existing[p.Serial] = p.ID
			}
		}
	}
	devices := make([]api.AttachedPhone, len(grp.order))
	execer := s.adbOn(machine)
	var wg sync.WaitGroup
	for i, serial := range grp.order {
		wg.Add(1)
		go func(idx int, sr string) {
			defer wg.Done()
			state, reason, model := resolvePhoneFromGroup(r.Context(), execer, adbPath, sr, grp)
			devices[idx] = api.AttachedPhone{
				Serial:  sr,
				Model:   model,
				State:   state,
				Reason:  reason,
				PhoneID: existing[sr],
			}
		}(i, serial)
	}
	wg.Wait()
	reply(w, http.StatusOK, api.AttachedPhones{State: api.PhoneReady, Devices: devices})
}

func (s *Server) createPhone(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !c.person() {
		s.forbid(w, r, errApprove)
		return
	}
	var req api.NewPhone
	if !readJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Machine) == "" {
		refuse(w, fault.BadRequest, "missing machine")
		return
	}
	machine, ok := s.parsePhoneMachine(req.Machine)
	if !ok {
		refuse(w, fault.NoSuchComputer, "no such computer")
		return
	}
	if !s.canManageComputerPhones(c, machine) {
		s.forbid(w, r, access.ErrManage)
		return
	}
	serial, err := validPhoneSerial(req.Serial)
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	adbPath, err := validADBPath(req.ADB)
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	name, err := s.checkPhoneName(req.Name, "")
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	state, reason, model := s.probeOnePhone(r.Context(), store.Phone{Machine: machine, Serial: serial, ADB: adbPath})
	created, err := s.st.CreatePhone(store.Phone{
		Machine: machine,
		Serial:  serial,
		Name:    name,
		Model:   model,
		ADB:     adbPath,
	})
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	s.terminalsChanged()
	reply(w, http.StatusOK, s.phoneAPI(created, state, reason, created.Model, s.may(c, store.PhoneMachine(created.ID), access.NeedBash) == nil, true))
}

func (s *Server) patchPhone(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !c.person() {
		s.forbid(w, r, errApprove)
		return
	}
	p, err := s.st.Phone(r.PathValue("id"))
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	if !s.canManagePhone(c, p) {
		s.forbid(w, r, access.ErrManage)
		return
	}
	var req api.PhonePatch
	if !readJSON(w, r, &req) {
		return
	}
	name, serial, adbPath, model := p.Name, p.Serial, p.ADB, p.Model
	serialChanged, adbChanged := false, false
	if req.Name != nil {
		n, err := s.checkPhoneName(*req.Name, p.ID)
		if err != nil {
			s.phoneError(w, r, err)
			return
		}
		name = n
	}
	if req.Serial != nil {
		sr, err := validPhoneSerial(*req.Serial)
		if err != nil {
			s.phoneError(w, r, err)
			return
		}
		if sr != p.Serial {
			serialChanged = true
			model = ""
		}
		serial = sr
	}
	if req.ADB != nil {
		ap, err := validADBPath(*req.ADB)
		if err != nil {
			s.phoneError(w, r, err)
			return
		}
		if ap != p.ADB {
			adbChanged = true
		}
		adbPath = ap
	}
	var state api.PhoneState
	var reason, outModel string
	if serialChanged || adbChanged {
		var probedModel string
		state, reason, probedModel = s.probeOnePhone(r.Context(), store.Phone{ID: p.ID, Machine: p.Machine, Serial: serial, ADB: adbPath})
		if serialChanged || (model == "" && probedModel != "") {
			model = probedModel
		}
		outModel = model
		if probedModel != "" {
			outModel = probedModel
		}
	}
	updated, err := s.st.UpdatePhone(p.ID, name, serial, model, adbPath)
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	if !serialChanged && !adbChanged {
		outModel = updated.Model
	}
	reply(w, http.StatusOK, s.phoneAPI(updated, state, reason, outModel, s.may(c, store.PhoneMachine(updated.ID), access.NeedBash) == nil, true))
}

func (s *Server) deletePhone(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !c.person() {
		s.forbid(w, r, errApprove)
		return
	}
	p, err := s.st.Phone(r.PathValue("id"))
	if err != nil {
		s.phoneError(w, r, err)
		return
	}
	if !s.canManagePhone(c, p) {
		s.forbid(w, r, access.ErrManage)
		return
	}
	if err := s.st.DeletePhone(p.ID); err != nil {
		s.phoneError(w, r, err)
		return
	}
	s.recheckLeases()
	s.terminalsChanged()
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}
