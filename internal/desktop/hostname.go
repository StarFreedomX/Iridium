package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/user"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// The person at the window is this computer's Iridium's owner (docs/node.md "所有者"): a login the
// server makes as it first starts, named after the system account. The name and face chosen on
// the app's first page are given to it once, while it still has the name it was made with.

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

// nameHost gives this computer's Iridium's owner the name and face chosen on the app's first page,
// over its socket (the owner's own way in), while the owner has the system account's name still.
func nameHost(logf func(string, ...any)) {
	cfg, err := config.Load(localPath())
	if err != nil {
		return
	}
	sock := cfg.SocketPath()
	hc := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	res, err := hc.Get("http://ir/v1/internal/me")
	if err != nil {
		logf("host name: %v", err)
		return
	}
	var me struct {
		Name   string `json:"name"`
		Avatar string `json:"avatar"`
		Owner  bool   `json:"owner"`
	}
	err = json.NewDecoder(res.Body).Decode(&me)
	res.Body.Close()
	u, _ := user.Current()
	if err != nil || !me.Owner || me.Name != ownName(u) {
		return
	}
	c, _ := loadConfig()
	n := ""
	if v, err := gate.NormalizeName(c.Me.Name); err == nil && c.Me.Name != "" && v != me.Name {
		n = v
	}
	if n == "" {
		return
	}
	p := map[string]string{"name": n}
	if strings.HasPrefix(c.Me.Avatar, "data:image/") && me.Avatar == "" {
		p["avatar"] = c.Me.Avatar
	}
	body, _ := json.Marshal(p)
	req, _ := http.NewRequest(http.MethodPut, "http://ir/v1/internal/me/profile", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err = hc.Do(req)
	if err != nil {
		logf("host name: %v", err)
		return
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		logf("host name %q: %s", n, fmt.Sprint(res.StatusCode))
		return
	}
	logf("host name: %s", n)
}
