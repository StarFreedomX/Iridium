package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/user"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// The person at the window logs in at this computer's Iridium as anyone does there, a device's
// login (docs/node.md "本机"; kumo, 2026-12-07: no owner): the first time the app shows it, as the
// name and face chosen on the app's first page (an existing login so named, else a new one), over
// the socket, its cookie set in the app's pages. Logged out after, the page asks who.

// ownName is the system account's name to give the host: its full name, else the login name;
// each only as a name Iridium takes (gate.NormalizeName). "": none.
func ownName(u *user.User) string {
	if u == nil {
		return ""
	}
	for _, n := range []string{strings.TrimSpace(strings.Split(u.Name, ",")[0]), u.Username} {
		if n, err := gate.NormalizeName(n); err == nil {
			return n
		}
	}
	return ""
}

// windowLoginAsk asks this computer's Iridium, over its socket, for a local login of its
// window's; status: the daemon's answer.
var windowLoginAsk = func(ctx context.Context, me Me) (api.LocalLoginReply, int, error) {
	var got api.LocalLoginReply
	cfg, err := config.Load(localPath())
	if err != nil {
		return got, 0, err
	}
	sock := cfg.SocketPath()
	hc := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	ask := api.LocalLogin{Window: true}
	if n, err := gate.NormalizeName(me.Name); err == nil && me.Name != "" {
		ask.Name = n
		if strings.HasPrefix(me.Avatar, "data:image/") {
			ask.Avatar = me.Avatar
		}
	}
	body, _ := json.Marshal(ask)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://ir/v1/internal/local/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := hc.Do(req)
	if err != nil {
		return got, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return got, res.StatusCode, fmt.Errorf("window login: %s", res.Status)
	}
	err = json.NewDecoder(res.Body).Decode(&got)
	if err == nil && got.Token == "" {
		err = fmt.Errorf("window login: no token")
	}
	return got, res.StatusCode, err
}

// windowLogin logs this computer's window in at its Iridium (at address) once, the first time;
// changed: its cookie was set now (its pages are to load again). Where the daemon cannot tell
// whom (several people there, 409), the page asks, and the app never again.
func windowLogin(address string, logf func(string, ...any)) (changed bool) {
	c, _ := loadConfig()
	if s := c.local(); s == nil || s.URL != address || c.WindowLogin {
		return false
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, status, err := windowLoginAsk(ctx, c.Me)
	if err != nil {
		logf("%v", err)
		if status == http.StatusConflict {
			_, _ = updateConfig(func(c *Config) { c.WindowLogin = true })
		}
		return false
	}
	ck := mygo.Cookie{
		Name: localLoginCookie, Value: got.Token, Domain: strings.ToLower(u.Hostname()), Path: "/",
		Expires: time.Now().Add(180 * 24 * time.Hour), HTTPOnly: true, SameSite: mygo.CookieSameSiteStrict,
	}
	if err := setCookie(ck); err != nil {
		logf("window login: setting its cookie: %v", err)
		return false
	}
	_, _ = updateConfig(func(c *Config) { c.WindowLogin = true })
	logf("window login: %s", got.Name)
	return true
}

// localLoginCookie is the page's local login's cookie (webapp.LocalLoginCookie).
const localLoginCookie = "ir_local_login"
