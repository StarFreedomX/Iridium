package desktop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// 申请连接 (docs/app.md "申请连接"; internal/webapp/ask.go): with no login at an Iridium this app
// applies for one, or to share this computer there, or both. The application is kept in the
// settings with its secret; the app asks after it, however long, and once it is allowed links this
// computer's own Iridium there. The login is entered as the person opens it.

// ConnectAsk is an application of this app's to an Iridium (Server.Ask).
type ConnectAsk struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Way    string `json:"way"` // webapp.AskUse, AskShare, AskBoth
	// Member: who accepts is made a Member of this computer (share, both). Said to nobody there.
	Member bool `json:"member,omitempty"`
	// State: "" waiting, "denied" or "allowed" (and linked). Given: allowed as a Member there.
	State string `json:"state,omitempty"`
	Given bool   `json:"given,omitempty"`
}

// askEvery is how often an application is asked after: at first, and once it has waited a while.
var askEvery = func(waited time.Duration) time.Duration {
	if waited < 10*time.Minute {
		return 3 * time.Second
	}
	return 30 * time.Second
}

// askPoll is what a poll says of an application.
type askPoll struct {
	Status, Ticket, Name, Who string
	By                        webapp.AskPerson
	Link                      *webapp.AskLink
	Member                    bool
}

func (a ConnectAsk) poll(ctx context.Context, s Server) (askPoll, error) {
	var p askPoll
	err := post(ctx, s.URL+"/_ir/api/app/poll", map[string]string{"id": a.ID, "secret": a.Secret, "name": s.computerName()}, &p)
	return p, err
}

func (a ConnectAsk) close(ctx context.Context, address string) error {
	return post(ctx, address+"/_ir/api/app/close", map[string]string{"id": a.ID, "secret": a.Secret}, nil)
}

// connect applies to address, answering page p.
func (u *ui) connect(p *mygo.Page, arg string) {
	var req struct {
		URL string `json:"url"`
		ConnectAsk
	}
	c, _ := loadConfig()
	if json.Unmarshal([]byte(arg), &req) != nil || c.server(req.URL) == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, err := sendAsk(ctx, c, *c.server(req.URL), ConnectAsk{Name: req.Name, Way: req.Way, Member: req.Member && req.Way != webapp.AskUse})
	if err != nil {
		reply(p, map[string]string{"error": err.Error(), "server": req.URL})
		return
	}
	u.setAsk(req.URL, &a)
	go u.followAsk(req.URL)
}

// sendAsk makes application a at s.
func sendAsk(ctx context.Context, c Config, s Server, a ConnectAsk) (ConnectAsk, error) {
	ask := webapp.Ask{Name: a.Name, Way: a.Way, OS: runtime.GOOS}
	if a.Way != webapp.AskUse {
		own, done, ok := ownSite(c)
		if !ok {
			return a, errors.New("本机服务未运行")
		}
		defer done()
		var me api.Me
		if err := own.do(ctx, "GET", "me", nil, &me); err != nil || !ident.ValidNode(me.Node) {
			return a, errors.New("本机服务未运行")
		}
		links, err := readOwnLinks(ctx, own)
		if err != nil {
			return a, errors.New("本机服务未运行")
		}
		if _, there := links.at[s.URL]; there {
			return a, errors.New("本机已共享给该服务器")
		}
		ask.Node = me.Node
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	a.Secret = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(a.Secret))
	var out struct {
		ID, Code string
		Asked    bool
	}
	err := post(ctx, s.URL+"/_ir/api/app/start", map[string]any{
		"name": s.computerName(), "verifier": base64.RawURLEncoding.EncodeToString(sum[:]), "ask": ask}, &out)
	if err != nil {
		return a, errors.New(askFault(err))
	}
	if !out.Asked || out.ID == "" {
		return a, errors.New("对方版本不支持申请")
	}
	a.ID, a.Code = out.ID, out.Code
	return a, nil
}

// askFault is why an application was not taken, as the page says it.
func askFault(err error) string {
	var g *gateError
	if !errors.As(err, &g) {
		return "无法连接服务器"
	}
	switch {
	case g.NameError == "taken":
		return "名字已被占用"
	case g.NameError != "":
		return "名字不可用"
	case g.Code == "already_linked":
		return "本机已共享给该服务器"
	case g.Code == "computer_taken":
		return "电脑名已被占用"
	case g.Status == http.StatusTooManyRequests:
		return "申请过多"
	}
	return "发送失败"
}

// setAsk keeps address's application (nil: none) and tells the app's own pages.
func (u *ui) setAsk(address string, a *ConnectAsk) {
	c, err := updateConfig(func(c *Config) {
		if s := c.server(address); s != nil {
			s.Ask = a
		}
	})
	if err == nil {
		u.tellHomes(c)
	}
}

// tellHomes tells every app page open on its servers what is in the list.
func (u *ui) tellHomes(c Config) {
	u.mu.Lock()
	var ps []*pane
	for _, m := range u.mains {
		if m.shown == "" && m.view != "console" && m.home != nil {
			ps = append(ps, m.home)
		}
	}
	u.mu.Unlock()
	for _, hp := range ps {
		if p := hp.page(); p != nil {
			reply(p, u.pageState(c))
		}
	}
}

// followed are the applications asked after, by address: one wait each.
var followed sync.Map

// followAsks asks after every application kept (the app's start).
func (u *ui) followAsks() {
	c, _ := loadConfig()
	for _, s := range c.Servers {
		if s.Ask != nil && s.Ask.State == "" {
			go u.followAsk(s.URL)
		}
	}
}

func (u *ui) followAsk(address string) {
	if _, on := followed.LoadOrStore(address, true); on {
		return
	}
	defer followed.Delete(address)
	for began := time.Now(); ; time.Sleep(askEvery(time.Since(began))) {
		c, err := loadConfig()
		if err != nil {
			continue
		}
		s := c.server(address)
		if s == nil || s.Ask == nil || s.Ask.State != "" {
			return // taken back, or its Iridium removed
		}
		a := *s.Ask
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		next, err := settleAsk(ctx, c, *s)
		cancel()
		if err != nil {
			appLog()("application to %s: %v", hostOf(address), err)
		}
		if next == a {
			continue
		}
		c, err = updateConfig(func(c *Config) {
			if s := c.server(address); s != nil && s.Ask != nil && s.Ask.ID == a.ID {
				s.Ask = &next
			}
		})
		if err == nil {
			u.tellHomes(c)
		}
	}
}

// settleAsk asks after s's application and does what it allows: this computer's Iridium linked to
// s's. What it says is the application as it stands now.
func settleAsk(ctx context.Context, c Config, s Server) (ConnectAsk, error) {
	a := *s.Ask
	p, err := a.poll(ctx, s)
	var g *gateError
	switch {
	case errors.As(err, &g) && g.Status == http.StatusNotFound:
		a.State = "denied" // gone there
		return a, nil
	case err != nil:
		return a, err
	case p.Status == "denied":
		a.State = "denied"
		return a, a.close(ctx, s.URL)
	case p.Status != "allowed":
		return a, nil
	}
	if p.Link != nil {
		if err := linkAsked(ctx, c, s, a, p); err != nil {
			return a, err
		}
	}
	a.State, a.Given = "allowed", p.Member
	if a.Way == webapp.AskShare {
		return a, a.close(ctx, s.URL) // received; a login's is ended as it is entered
	}
	return a, nil
}

// linkAsked links this computer's own Iridium to s's with what p gave: the login made for this
// person there has all of it, who accepted what was said here.
func linkAsked(ctx context.Context, c Config, s Server, a ConnectAsk, p askPoll) error {
	own, done, ok := ownSite(c)
	if !ok {
		return errors.New("this computer's own Iridium is off")
	}
	defer done()
	if node, _, ok := ident.Login(p.Who); p.Who != "" && (!ok || node != p.Link.Node) {
		return errors.New("a login of another node")
	}
	var users []api.MachineMember
	member := func(who string) {
		if who != "" {
			g := linkOwner
			users = append(users, api.MachineMember{Who: who, Admin: g.Admin, Bash: g.Bash, All: g.All, Harness: g.Harness})
		}
	}
	member(p.Who)
	if a.Member {
		member(p.By.ID)
	}
	return own.do(ctx, "POST", "serverlinks", api.NewServerLink{URL: s.URL, Token: p.Link.Token, Users: users}, nil)
}

// enterAsked opens address with the login its application was given.
func (u *ui) enterAsked(p *mygo.Page, address string) {
	c, _ := loadConfig()
	s := c.server(address)
	if s == nil || s.Ask == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	got, err := s.Ask.poll(ctx, *s)
	var g *gateError
	switch {
	case errors.As(err, &g) && g.Status == http.StatusNotFound:
		u.setAsk(address, nil) // left too long: its login is there
		reply(p, map[string]string{"error": "申请已过期", "server": address})
	case err != nil || got.Ticket == "":
		reply(p, map[string]string{"error": "无法连接服务器", "server": address})
	default:
		// The application stays till the page there says who the window is ("me"): a ticket lost,
		// it is opened again.
		u.entered(p, address, finishLink(address, got.Ticket), got.Name)
	}
}

// dropAsk takes address's application back there, and from here.
func (u *ui) dropAsk(address string) {
	c, _ := loadConfig()
	s := c.server(address)
	if s == nil || s.Ask == nil {
		return
	}
	a := *s.Ask
	u.setAsk(address, nil)
	if a.State != "denied" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = a.close(ctx, address)
		}()
	}
}
