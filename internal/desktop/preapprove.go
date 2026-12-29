package desktop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/remote/executor"
)

// Same-machine grant preapproval: when the user clicks Allow in an Iridium page running inside
// this computer's desktop app for this computer's own joined executor, the page records a short-
// lived one-shot ticket for the exact item(s) being granted. When the server's wire.Grant arrives
// moments later, the executor consumes the matching ticket instead of popping a duplicate #ask
// window. Requests from any other device, mismatched items, or expired tickets still open #ask.

const (
	preapprovePrefix = "grant-preapprove-"
	preapproveTTL    = 15 * time.Second
)

var preapproveNow = time.Now

// SelfComputerInfo identifies this computer's desktop-managed join for the calling page's server.
type SelfComputerInfo struct {
	Name        string `json:"name"`
	AlwaysAllow bool   `json:"alwaysAllow"`
}

// PreapproveGrantRequest describes the exact permission item(s) the user just approved on the page.
type PreapproveGrantRequest struct {
	Shell  bool     `json:"shell,omitempty"`
	Path   string   `json:"path,omitempty"`
	Paths  []string `json:"paths,omitempty"`
	All    bool     `json:"all,omitempty"`
	Always bool     `json:"always,omitempty"`
}

// PreapproveGrantResponse is returned by IRApp.PreapproveGrant.
type PreapproveGrantResponse struct {
	OK bool `json:"ok"`
}

// AuthorizeComputerRequest is sent by a server page's computer_connect card when the person clicks
// the explicit authorization button inside this computer's desktop app.
type AuthorizeComputerRequest struct {
	Code  string `json:"code,omitempty"`
	Shell bool   `json:"shell"`
	Path  string `json:"path,omitempty"`
}

// AuthorizeComputerResponse is returned by IRApp.AuthorizeComputer.
type AuthorizeComputerResponse struct {
	OK       bool   `json:"ok"`
	Name     string `json:"name,omitempty"`
	Canceled bool   `json:"canceled,omitempty"`
}

type preapprovedGrant struct {
	Server    string          `json:"server"`
	Items     []executor.Item `json:"items"`
	Always    bool            `json:"always,omitempty"`
	ExpiresAt int64           `json:"expiresAt"` // Unix ms
}

// SelfComputer returns this computer's joined name and AlwaysAllow state on the calling page's
// server. Returns an empty Name when this desktop app has no active join for that server.
func (b *bridge) SelfComputer(ctx context.Context) (*SelfComputerInfo, error) {
	o, err := b.callerOrigin(ctx)
	if err != nil {
		return nil, err
	}
	c, err := loadConfig()
	if err != nil {
		return nil, err
	}
	s := joinedServerForOrigin(c, o)
	if s == nil {
		return &SelfComputerInfo{}, nil
	}
	return &SelfComputerInfo{Name: s.computerName(), AlwaysAllow: s.AlwaysAllow}, nil
}

// PreapproveGrant records a short-lived one-shot ticket allowing the exact requested grant items
// from the calling page's server without popping a second #ask window on this computer.
func (b *bridge) PreapproveGrant(ctx context.Context, req PreapproveGrantRequest) (PreapproveGrantResponse, error) {
	o, err := b.callerOrigin(ctx)
	if err != nil {
		return PreapproveGrantResponse{}, err
	}
	c, err := loadConfig()
	if err != nil {
		return PreapproveGrantResponse{}, err
	}
	s := joinedServerForOrigin(c, o)
	if s == nil {
		return PreapproveGrantResponse{}, errors.New("no joined computer for this server")
	}
	items, err := buildPreapproveItems(req)
	if err != nil {
		return PreapproveGrantResponse{}, err
	}
	if err := writePreapprovedGrant(s.URL, items, req.Always, preapproveTTL); err != nil {
		return PreapproveGrantResponse{}, err
	}
	return PreapproveGrantResponse{OK: true}, nil
}

// AuthorizeComputer enables and scopes this computer's join for the calling page's configured
// non-local server in response to an explicit click on a computer_connect approval card.
func (b *bridge) AuthorizeComputer(ctx context.Context, req AuthorizeComputerRequest) (AuthorizeComputerResponse, error) {
	o, err := b.callerOrigin(ctx)
	if err != nil {
		return AuthorizeComputerResponse{}, err
	}
	c0, err := loadConfig()
	if err != nil {
		return AuthorizeComputerResponse{}, err
	}
	addr := serverOf(c0, o)
	s0 := c0.server(addr)
	if s0 == nil || s0.Local {
		return AuthorizeComputerResponse{}, errors.New("server is not configured for remote join")
	}
	code := strings.TrimSpace(req.Code)
	if code != "" && !joinCodeLike(code) {
		return AuthorizeComputerResponse{}, errors.New("invalid join code")
	}
	paired := hasToken(addr)
	if !paired && code == "" {
		return AuthorizeComputerResponse{}, errors.New("join code required")
	}
	cleanPath := strings.TrimSpace(req.Path)
	if cleanPath != "" {
		if strings.ContainsAny(cleanPath, "\r\n\x00") || !filepath.IsAbs(cleanPath) {
			return AuthorizeComputerResponse{}, errors.New("path must be an absolute path on this computer")
		}
		cleanPath = filepath.Clean(cleanPath)
	}

	// Preserve "login != local grant" (docs/app.md "安全"): any widening of local computer access
	// requested from a server WebView is confirmed through the desktop app's native dialog first.
	wasInactive := s0.Off || c0.ShellModOff
	var wider []string
	host := hostOf(addr)
	if wasInactive {
		wider = append(wider, fmt.Sprintf(say("让这台电脑接入 %s"), host))
	}
	if req.Shell && (wasInactive || s0.NoShell) {
		wider = append(wider, fmt.Sprintf(say("允许 %s 在这台电脑上执行命令"), host))
	}
	if cleanPath == "" {
		if wasInactive || len(s0.Roots) > 0 {
			wider = append(wider, fmt.Sprintf(say("允许 %s 访问这台电脑的全部文件夹"), host))
		}
	} else if wasInactive || (len(s0.Roots) > 0 && !desktopPathCovered(s0.Roots, cleanPath)) {
		wider = append(wider, fmt.Sprintf(say("允许 %s 访问文件夹 %s"), host, cleanPath))
	}
	if len(wider) > 0 {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		ok := b.confirmAuthorize(cctx, strings.Join(wider, "\n"))
		cancel()
		if !ok {
			return AuthorizeComputerResponse{OK: false, Canceled: true}, nil
		}
	}

	if items, err := buildPreapproveItems(PreapproveGrantRequest{
		Shell: req.Shell,
		Path:  cleanPath,
		All:   cleanPath == "",
	}); err == nil {
		_ = writePreapprovedGrant(addr, items, false, preapproveTTL)
	}

	needStart := !c0.joinWanted(*s0) || !paired
	nowMs := preapproveNow().UnixMilli()
	var compName string
	c, err := updateConfig(func(c *Config) {
		s := c.server(addr)
		if s == nil || s.Local {
			return
		}
		wasInactive := s.Off || c.ShellModOff
		c.ShellModOff = false
		s.Off = false
		if wasInactive {
			s.NoShell = !req.Shell
			if cleanPath != "" {
				s.Roots = []string{cleanPath}
			} else {
				s.Roots = nil
			}
		} else {
			if req.Shell {
				s.NoShell = false
			}
			if cleanPath == "" {
				s.Roots = nil
			} else if len(s.Roots) > 0 && !desktopPathCovered(s.Roots, cleanPath) {
				s.Roots = append(s.Roots, cleanPath)
			}
		}
		if needStart && code != "" {
			s.Code = code
			s.Asked = nowMs
		} else if s.Asked == 0 {
			s.Asked = nowMs
		}
		compName = s.computerName()
	})
	if err != nil {
		return AuthorizeComputerResponse{}, err
	}
	if b.u != nil {
		b.u.joins.Sync(c)
		b.u.redraw()
		b.u.tellAppState(c)
	}
	return AuthorizeComputerResponse{OK: true, Name: compName}, nil
}

func (b *bridge) confirmAuthorize(ctx context.Context, q string) bool {
	if b.confirmFn != nil {
		return b.confirmFn(ctx, q)
	}
	if b.u != nil {
		return b.u.confirm(ctx, q)
	}
	return false
}

func desktopPathCovered(roots []string, target string) bool {
	cleanTarget := filepath.Clean(target)
	for _, raw := range roots {
		r := strings.TrimSpace(raw)
		if r == "" {
			continue
		}
		rel, err := filepath.Rel(filepath.Clean(r), cleanTarget)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func joinedServerForOrigin(c Config, origin string) *Server {
	addr := serverOf(c, origin)
	if addr == "" {
		return nil
	}
	s := c.server(addr)
	if s == nil || s.Local || s.Off {
		return nil
	}
	return s
}

func buildPreapproveItems(req PreapproveGrantRequest) ([]executor.Item, error) {
	var items []executor.Item
	if req.Shell {
		items = append(items, executor.Item{Kind: executor.ItemShell})
	}
	if req.All {
		items = append(items, executor.Item{Kind: executor.ItemAll})
	}
	var seen []string
	addPath := func(raw string) error {
		p := strings.TrimSpace(raw)
		if p == "" {
			return nil
		}
		if !filepath.IsAbs(p) {
			return errors.New("preapprove path must be absolute")
		}
		p = filepath.Clean(p)
		if !slices.Contains(seen, p) {
			seen = append(seen, p)
			items = append(items, executor.Item{Kind: executor.ItemFolder, Value: p})
		}
		return nil
	}
	if err := addPath(req.Path); err != nil {
		return nil, err
	}
	for _, p := range req.Paths {
		if err := addPath(p); err != nil {
			return nil, err
		}
	}
	if len(items) == 0 {
		return nil, errors.New("nothing to preapprove")
	}
	return items, nil
}

func writePreapprovedGrant(server string, items []executor.Item, always bool, ttl time.Duration) error {
	d, err := runDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	now := preapproveNow()
	name := preapprovePrefix + strconv.FormatInt(now.UnixNano(), 10) + "-" + strconv.FormatInt(askSeq.Add(1), 10) + "-" + hex.EncodeToString(rnd[:]) + ".json"
	b, err := json.Marshal(preapprovedGrant{
		Server:    server,
		Items:     items,
		Always:    always,
		ExpiresAt: now.Add(ttl).UnixMilli(),
	})
	if err != nil {
		return err
	}
	return writeWhole(filepath.Join(d, name), b)
}

func consumePreapprovedGrant(server string, want []executor.Item) ([]bool, bool, bool) {
	if server == "" || len(want) == 0 {
		return nil, false, false
	}
	d, err := runDir()
	if err != nil {
		return nil, false, false
	}
	ents, err := os.ReadDir(d)
	if err != nil {
		return nil, false, false
	}
	nowMs := preapproveNow().UnixMilli()
	for _, e := range ents {
		name := e.Name()
		if !strings.HasPrefix(name, preapprovePrefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		full := filepath.Join(d, name)
		b, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		var g preapprovedGrant
		if json.Unmarshal(b, &g) != nil || g.ExpiresAt <= nowMs {
			_ = os.Remove(full)
			continue
		}
		if !sameServerURL(g.Server, server) || !grantItemsCovered(g.Items, want) {
			continue
		}
		// Claim atomically by removing the file; only one consumer wins.
		if os.Remove(full) != nil {
			continue
		}
		yes := make([]bool, len(want))
		for i := range yes {
			yes[i] = true
		}
		return yes, g.Always, true
	}
	return nil, false, false
}

func sameServerURL(a, b string) bool {
	if a == b {
		return true
	}
	ua, ea := url.Parse(strings.TrimRight(a, "/"))
	ub, eb := url.Parse(strings.TrimRight(b, "/"))
	if ea != nil || eb != nil {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host) && ua.Path == ub.Path
}

func grantItemsCovered(allowed, want []executor.Item) bool {
	if len(want) == 0 {
		return false
	}
	hasAll := slices.ContainsFunc(allowed, func(it executor.Item) bool { return it.Kind == executor.ItemAll })
	for _, w := range want {
		switch w.Kind {
		case executor.ItemShell, executor.ItemAll:
			if !slices.ContainsFunc(allowed, func(it executor.Item) bool { return it.Kind == w.Kind }) {
				return false
			}
		case executor.ItemFolder:
			if hasAll {
				continue
			}
			cleanW := filepath.Clean(w.Value)
			if !slices.ContainsFunc(allowed, func(it executor.Item) bool {
				return it.Kind == executor.ItemFolder && filepath.Clean(it.Value) == cleanW
			}) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// resolveDesktopAsk handles an executor AskEach request for address: first honoring AlwaysAllow,
// then consuming a matching same-machine one-shot preapproval ticket, and otherwise falling back
// to askEach (the #ask window).
func resolveDesktopAsk(ctx context.Context, address, by string, items []executor.Item, askEach func(context.Context, string, string, []executor.Item) []bool) []bool {
	if c, _ := loadConfig(); c.server(address) != nil && c.server(address).AlwaysAllow {
		yes := make([]bool, len(items))
		for i := range yes {
			yes[i] = true
		}
		return yes
	}
	if yes, always, ok := consumePreapprovedGrant(address, items); ok {
		if always && address != "" {
			_, _ = updateConfig(func(c *Config) {
				if s := c.server(address); s != nil {
					s.AlwaysAllow = true
				}
			})
		}
		return yes
	}
	return askEach(ctx, address, by, items)
}
