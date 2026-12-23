package webapp

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"time"

	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// 申请连接 (docs/app.md "申请连接"; kumo, 2026-12-23): the desktop app of one with no login here
// applies for one, or to share its computer, by the same request as its login (app/start {ask}).
// A browser's login page applies for a login alone (申请账号, docs/web.md; kumo, 2026-12-23).
// A person here answers it (设置 › 请求); the app polls with its secret as for a login, for as long
// as it takes: an application waits till it is answered or taken back, kept by the server (Asks),
// not here. Allowed, a poll gives what was asked for: a ticket for the login made (use, both),
// this Iridium's Link TOKEN (share, both). app/close ends it: taken back, or all of it received.

// What an application asks for.
const (
	AskUse   = "use"   // a login here
	AskShare = "share" // the applicant's Iridium linked to this one
	AskBoth  = "both"
)

// Ask is an application. Computer, OS, Node: the applicant's computer and its Iridium's node ID
// ("" for AskUse). Page: a login page's, which has no computer.
type Ask struct {
	Name     string  `json:"name"`
	Way      string  `json:"way"`
	OS       string  `json:"os,omitempty"`
	Node     string  `json:"node,omitempty"`
	Computer string  `json:"-"`
	Page     AskPage `json:"-"`
	Client   string  `json:"-"` // gate.ClientKey
	Verifier []byte  `json:"-"` // SHA-256 of the applicant's secret
}

// AskPage is the login page an application was made on; not On: the desktop app's.
type AskPage struct {
	On      bool   `json:"on,omitempty"`
	Browser string `json:"browser,omitempty"` // platformOf
	Place   string `json:"place,omitempty"`   // placeOf
}

// AskState is how an application stands: "pending", "denied" or "allowed". Login: the one made for
// it, Who its person ("<node>/<login>"), Member whether it is one. By: who allowed it. Link: what the applicant links here with.
// Page: it was made on a login page.
type AskState struct {
	State  string
	Login  string
	Who    string
	Member bool
	By     AskPerson
	Link   *AskLink
	Page   bool
}

type AskPerson struct {
	ID   string `json:"id,omitempty"` // "<node>/<login>"; "" this machine's own window
	Name string `json:"name,omitempty"`
}

type AskLink struct {
	Node  string `json:"node"`
	Token string `json:"token"`
}

// Asks keeps the applications (the server's). sum: the SHA-256 of the secret the caller says.
type Asks interface {
	Ask(a Ask) (id, code string, err error)
	Asked(id string, sum []byte) (AskState, bool)
	CloseAsk(id string, sum []byte) bool
}

// ErrAskLinked: the applicant's Iridium is linked here already.
var ErrAskLinked = fault.New(fault.AlreadyLinked, "webapp: that Iridium is linked here already")

// ErrAskComputer: another Iridium linked here has the computer's name.
var ErrAskComputer = fault.New(fault.ComputerTaken, "webapp: the computer's name is taken here")

// ErrTooManyAsks: too many applications wait.
var ErrTooManyAsks = fault.New(fault.TooMany, "webapp: too many applications waiting")

func (w *Web) startAsk(rw http.ResponseWriter, a Ask) {
	id, code, err := w.cfg.Asks.Ask(a)
	switch {
	case err == nil:
		w.log.Info("webapp: connection asked", "name", a.Name, "way", a.Way, "computer", a.Computer, "browser", a.Page.Browser, "client", a.Client)
		writeJSON(rw, http.StatusOK, map[string]any{"id": id, "code": code, "asked": true})
	case gate.NameCode(err) != "":
		writeJSON(rw, http.StatusConflict, joinReply{NameError: gate.NameCode(err)})
	case errors.Is(err, ErrAskLinked):
		writeJSON(rw, http.StatusConflict, apiError{"already_linked"})
	case errors.Is(err, ErrAskComputer):
		writeJSON(rw, http.StatusConflict, apiError{"computer_taken"})
	case errors.Is(err, ErrTooManyAsks):
		writeJSON(rw, http.StatusTooManyRequests, apiError{"too_many"})
	default:
		writeJSON(rw, http.StatusBadRequest, apiError{"bad_request"})
	}
}

// pollAsk answers a poll for an application; false: none of that id and secret. Each poll of an
// allowed one gives a new ticket (the one before may have been lost with the app).
func (w *Web) pollAsk(rw http.ResponseWriter, r *http.Request, req appPollRequest, now time.Time) bool {
	if w.cfg.Asks == nil {
		return false
	}
	sum := sha256.Sum256([]byte(req.Secret))
	st, ok := w.cfg.Asks.Asked(req.ID, sum[:])
	if !ok {
		return false
	}
	out := map[string]any{"status": st.State}
	if st.State == "allowed" {
		out["by"] = st.By
		if st.Link != nil {
			out["link"] = st.Link
		}
		if st.Login != "" {
			info, live := w.core.Endpoint(st.Login)
			if !live {
				return false // removed since
			}
			t := gate.NewSecret()
			l := &appLogin{name: req.Name, app: true, platform: req.Name, device: DeviceComputer, place: w.placeOf(r),
				answered: true, allowed: true, login: st.Login, ticket: gate.HashSecret(t), expires: now.Add(AppTicketTTL),
				via: ViaIssue, done: func() { w.cfg.Asks.CloseAsk(req.ID, sum[:]) }}
			if st.Page {
				l.name, l.app, l.platform, l.device = "", false, platformOf(r.UserAgent()), deviceOfBrowser(r)
			}
			w.apps.mu.Lock()
			w.apps.m["ask:"+req.ID] = l
			w.apps.mu.Unlock()
			out["ticket"], out["name"], out["who"], out["member"] = t, info.Name, st.Who, st.Member
		}
	}
	writeJSON(rw, http.StatusOK, out)
	return true
}

func (w *Web) apiAppClose(rw http.ResponseWriter, r *http.Request) {
	var req appPollRequest
	if !decodeJSON(rw, r, &req) {
		return
	}
	sum := sha256.Sum256([]byte(req.Secret))
	if w.cfg.Asks == nil || !w.cfg.Asks.CloseAsk(req.ID, sum[:]) {
		writeJSON(rw, http.StatusNotFound, apiError{"expired"})
		return
	}
	writeJSON(rw, http.StatusOK, map[string]bool{"ok": true})
}

// Admit makes a login of this node named raw with no device yet, of perms (Joined.Perms): an
// application allowed.
func (w *Web) Admit(raw string, perms []byte) (gate.EndpointInfo, error) {
	if !w.public {
		return gate.EndpointInfo{}, ErrNotPublic
	}
	w.mu.Lock()
	name, err := w.checkNameLocked(raw, "")
	if err != nil {
		w.mu.Unlock()
		return gate.EndpointInfo{}, err
	}
	info, err := w.core.CreateWebLogin(name)
	if err != nil {
		w.mu.Unlock()
		return info, err
	}
	err = w.commitLocked(Change{DeleteInvites: w.setupInvitesLocked(), Creds: []Cred{{Login: info.ID}}})
	w.mu.Unlock()
	if err != nil {
		w.core.Revoke(info.ID)
		return info, err
	}
	w.removeSetupFile()
	w.log.Info("webapp: login admitted", "endpoint", info.ID, "name", info.Name)
	if w.cfg.OnJoin != nil {
		w.cfg.OnJoin(Joined{Endpoint: info, Perms: perms})
	}
	return info, nil
}
