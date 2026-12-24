package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// 申请连接 (docs/app.md "申请连接"), 申请账号 (docs/web.md): what a desktop app or a login page with
// no login here applies for (webapp/ask.go), kept in the store till a person here answers it and
// the applicant has received what it asked for, or takes it back. One waiting is a connect need.

const (
	connectPrefix = "connect-ask:"
	connectNeed   = "connect:"
	// connectKept is how long an answered application waits for its app.
	connectKept = 30 * 24 * time.Hour
	// connectPending is how many wait at once: more than pairings, for with 允许申请 off no one is
	// told of them.
	connectPending = 200
)

// connectAsk is an application as kept. No secret is: its app's secret by its hash, the Link's
// TOKEN made anew for each poll.
type connectAsk struct {
	webapp.Ask
	Computer string         `json:"computer"`
	Page     webapp.AskPage `json:"page,omitzero"`
	Client   string         `json:"client"`
	Verifier []byte         `json:"verifier"`
	Code     string         `json:"code"`
	At       int64          `json:"at"`

	State  string           `json:"state"`
	Ended  int64            `json:"ended,omitempty"`
	Login  string           `json:"login,omitempty"`
	Member bool             `json:"member,omitempty"`
	By     webapp.AskPerson `json:"by,omitzero"`
	Linked bool             `json:"linked,omitempty"` // its Iridium is an app here by this
}

func (a connectAsk) shares() bool { return a.Way != webapp.AskUse }

// connects are the applications (webapp.Asks).
type connects struct {
	s  *Server
	mu sync.Mutex
}

func (x *connects) all() map[string]connectAsk {
	rows, err := x.s.st.KeptUnder(connectPrefix)
	if err != nil {
		x.s.logf("server: reading applications: %v", err)
	}
	out := make(map[string]connectAsk, len(rows))
	for k, v := range rows {
		var a connectAsk
		if json.Unmarshal([]byte(v), &a) == nil {
			out[strings.TrimPrefix(k, connectPrefix)] = a
		}
	}
	return out
}

func (x *connects) get(id string) (connectAsk, bool) {
	var a connectAsk
	v := x.s.st.Kept(connectPrefix + id)
	return a, v != "" && json.Unmarshal([]byte(v), &a) == nil
}

func (x *connects) keep(id string, a connectAsk) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return x.s.st.Keep(connectPrefix+id, string(b))
}

// Ask keeps application a: its names are judged now, as a pairing's are.
func (x *connects) Ask(a webapp.Ask) (string, string, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	s := x.s
	if !slices.Contains([]string{webapp.AskUse, webapp.AskShare, webapp.AskBoth}, a.Way) {
		return "", "", fault.New(fault.BadRequest, "way: use, share or both")
	}
	if !slices.Contains([]string{"darwin", "windows", "linux", "android"}, a.OS) {
		a.OS = ""
	}
	var err error
	if a.Way == webapp.AskShare {
		a.Name, err = gate.NormalizeName(a.Name) // a name on the card alone
	} else {
		a.Name, err = s.web().CheckLoginName(a.Name)
	}
	if err != nil {
		return "", "", err
	}
	if a.Way == webapp.AskUse {
		a.Node = ""
	} else {
		if !ident.ValidNode(a.Node) || a.Node == s.self {
			return "", "", fault.New(fault.BadNode, "valid peer node ID required")
		}
		if _, there := s.gate().Endpoint(a.Node); there {
			return "", "", webapp.ErrAskLinked
		}
		if _, err := s.gate().CheckName(appName(a.Computer), linkAppType); err != nil {
			return "", "", webapp.ErrAskComputer
		}
	}
	now, pending, mine := time.Now(), 0, 0
	for id, o := range x.all() {
		switch {
		case o.State != "pending":
			if now.Sub(time.UnixMilli(o.Ended)) > connectKept {
				_ = s.st.ForgetKept(connectPrefix + id)
			}
			continue
		case o.Way != webapp.AskShare && a.Way != webapp.AskShare && gate.NameKey(o.Name) == gate.NameKey(a.Name):
			return "", "", gate.ErrNameTaken
		case o.Client == a.Client:
			mine++
		}
		pending++
	}
	if mine >= pairPendingSource || pending >= connectPending {
		return "", "", webapp.ErrTooManyAsks
	}
	id := gate.NewID(10)
	k := connectAsk{Ask: a, Computer: a.Computer, Page: a.Page, Client: a.Client, Verifier: a.Verifier, Code: pairCode(), At: now.UnixMilli(), State: "pending"}
	if err := x.keep(id, k); err != nil {
		return "", "", err
	}
	s.asks.poke()
	return id, k.Code, nil
}

// known is application id, if sum is its app's secret's.
func (x *connects) known(id string, sum []byte) (connectAsk, bool) {
	a, ok := x.get(id)
	return a, ok && subtle.ConstantTimeCompare(a.Verifier, sum) == 1
}

// Asked is how application id stands. Allowed with a Link, each time a TOKEN of its own: the one
// before is void.
func (x *connects) Asked(id string, sum []byte) (webapp.AskState, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	a, ok := x.known(id, sum)
	if !ok {
		return webapp.AskState{}, false
	}
	st := webapp.AskState{State: a.State, Login: a.Login, Member: a.Member, By: a.By, Page: a.Page.On}
	if a.Login != "" {
		st.Who = x.s.personID(a.Login)
	}
	if a.Linked {
		_, tok, err := (linkLocal{x.s}).Back(a.Node, a.Computer, connectOffers())
		if err != nil {
			x.s.logf("server: application %s: %v", id, err)
			return webapp.AskState{State: "pending"}, true
		}
		st.Link = &webapp.AskLink{Node: x.s.self, Token: tok}
	}
	return st, true
}

// CloseAsk ends application id: taken back while it waits, or received.
func (x *connects) CloseAsk(id string, sum []byte) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	if _, ok := x.known(id, sum); !ok {
		return false
	}
	_ = x.s.st.ForgetKept(connectPrefix + id)
	x.s.asks.poke()
	return true
}

func connectOffers() []api.PairLogin {
	out := make([]api.PairLogin, 0, len(api.Agents))
	for _, k := range api.Agents {
		out = append(out, api.PairLogin{ID: string(k), Name: string(k)})
	}
	return out
}

// open reports whether an application may be allowed (Settings.Apply).
func (x *connects) open() bool {
	x.s.cmu.Lock()
	defer x.s.cmu.Unlock()
	return x.s.cfg.Public.Apply
}

func (s *Server) connectNeeds() []api.Need {
	var out []api.Need
	for id, a := range s.connects.all() {
		if a.State == "pending" {
			out = append(out, connectNeedOf(id, a))
		}
	}
	return out
}

func connectNeedOf(id string, a connectAsk) api.Need {
	return api.Need{ID: connectNeed + id, Kind: api.NeedConnect, Name: a.Name, Asker: a.Name, Code: a.Code, CreatedAt: a.At,
		Connect: &api.ConnectAsk{Way: a.Way, Computer: a.Computer, OS: a.OS, Node: a.Node, Page: a.Page.On, Browser: a.Page.Browser, Place: a.Page.Place}}
}

func (s *Server) answerConnect(w http.ResponseWriter, r *http.Request, c caller, need string, ans api.NeedAnswer) {
	if !s.mayHandleNeed(c, api.Need{Kind: api.NeedConnect}) {
		s.forbid(w, r, needRefusal(c, api.Need{Kind: api.NeedConnect}))
		return
	}
	x, id := &s.connects, strings.TrimPrefix(need, connectNeed)
	x.mu.Lock()
	defer x.mu.Unlock()
	a, ok := x.get(id)
	if !ok || a.State != "pending" {
		refuse(w, fault.NoSuchNeed, "no such need waiting")
		return
	}
	st := api.NeedState{ID: need, Kind: api.NeedConnect, Name: a.Name, State: "denied"}
	if ans.Allow {
		if !x.open() {
			refuse(w, fault.ApplyOff, "允许申请 is off: the application can be deleted, not allowed")
			return
		}
		row := store.Access{Admin: ans.Member, Bash: ans.Member, Harness: []string{}}
		slot, err := s.slotOf(c, row, nil)
		if err != nil {
			s.error(w, r, err)
			return
		}
		if err := s.connectAllowed(c, &a, slot); err != nil {
			// It waits on: the name taken since is to be freed, or the application turned down.
			name := a.Name
			if errors.Is(err, serverlink.ErrNameTaken) {
				name = a.Computer
			}
			s.nameRefused(w, r, name, err)
			return
		}
		st.State = "allowed"
	}
	a.State, a.Ended = st.State, time.Now().UnixMilli()
	if err := x.keep(id, a); err != nil {
		s.error(w, r, err)
		return
	}
	s.logf("server: %s answered application %s of %s (%s): %s", c.Name, id, a.Name, a.Way, st.State)
	s.asks.poke()
	s.terminalsChanged()
	reply(w, http.StatusOK, api.NeedReply{NeedState: st})
}

// connectAllowed makes what a asks for: its Iridium an app here, owned by who allowed it; its
// login, of slot.
func (s *Server) connectAllowed(c caller, a *connectAsk, slot inviteSlot) error {
	login, name, ok := s.linkAskCaller(c)
	if !ok {
		return errApprove
	}
	a.By.Name = name
	if login != api.HostID {
		a.By.ID = s.personID(login)
	}
	if a.shares() {
		if _, there := s.gate().Endpoint(a.Node); there {
			return fault.New(fault.AlreadyLinked, "that Iridium is linked here already")
		}
		if _, _, err := (linkLocal{s}).Back(a.Node, a.Computer, connectOffers()); err != nil {
			return err
		}
		a.Linked = true
		if owner := s.pairerOf(c); owner != "" {
			if _, err := s.gate().SetOwner(a.Node, owner); err != nil {
				return errors.Join(err, s.gate().Revoke(a.Node))
			}
		}
	}
	if a.Way == webapp.AskShare {
		return nil
	}
	b, err := json.Marshal(slot)
	if err != nil {
		return err
	}
	info, err := s.web().Admit(a.Name, b)
	if err != nil {
		if a.Linked {
			_ = s.gate().Revoke(a.Node)
		}
		return err
	}
	a.Login, a.Member = info.ID, slot.Admin
	return nil
}
