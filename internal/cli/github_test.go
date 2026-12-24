//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/ghenv"
)

// The turn's person bound to an account this machine's gh is signed in to as well: git and gh go
// by the machine's own login; any other account's, or one that may do less, is never used.
func TestGitHubMachineLogin(t *testing.T) {
	var login, scopes string
	status := http.StatusOK
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" || r.Header.Get("Authorization") != "Bearer machine-tok" {
			t.Errorf("asked GitHub %s", r.URL.Path)
		}
		w.Header().Set("X-OAuth-Scopes", scopes)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"login":"` + login + `"}`))
	}))
	defer hub.Close()
	was := githubAPI
	githubAPI = hub.URL
	defer func() { githubAPI = was }()

	ir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"member":"n/kumo","login":"Kumo","token":"bound-tok"}`))
	}))
	defer ir.Close()
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", ir.Listener.Addr().String())
	}}}

	// A gh that is signed in, and writes down the GH_TOKEN it was run with.
	dir := t.TempDir()
	ran := filepath.Join(dir, "ran")
	script := "#!/bin/sh\nif [ \"$1 $2\" = 'auth token' ]; then echo machine-tok; else printf '%s' \"own${GH_TOKEN:+ $GH_TOKEN}\" >'" + ran + "'; fi\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv(ghenv.ShimVar, "")
	t.Setenv(ghenv.UserVar, "")
	t.Setenv("GH_TOKEN", "")
	// Run once first: macOS looks a program just written over before it runs, which may take
	// longer than gh is given to answer.
	if err := exec.Command(filepath.Join(dir, "gh"), "auth", "token").Run(); err != nil {
		t.Fatal(err)
	}

	all := "gist, read:org, repo, workflow"
	for name, c := range map[string]struct {
		login, scopes string
		status        int
		machine       bool
	}{
		"same account":       {"kumo", all, 200, true},
		"wider org scope":    {"kumo", "admin:org, repo, workflow", 200, true},
		"another account":    {"someone", all, 200, false},
		"no workflow":        {"kumo", "gist, read:org, repo", 200, false},
		"scopes not told":    {"kumo", "", 200, false},
		"signed out of late": {"kumo", all, 401, false},
	} {
		login, scopes, status = c.login, c.scopes, c.status
		pass, env := "bound-tok", "own bound-tok"
		if c.machine {
			pass, env = "machine-tok", "own"
		}
		e := adminEnv{client: client, agent: true, stdin: strings.NewReader("protocol=https\nhost=github.com\n\n")}
		var out, errs bytes.Buffer
		if code := githubCmd(e, []string{"credential", "get"}, &out, &errs); code != 0 || !strings.Contains(out.String(), "password="+pass+"\n") {
			t.Errorf("%s: git: %d %q %q", name, code, out.String(), errs.String())
		}
		if code := githubCmd(e, []string{"gh", "repo", "view"}, &out, &errs); code != 0 {
			t.Errorf("%s: gh: %d %q", name, code, errs.String())
		}
		if got, _ := os.ReadFile(ran); string(got) != env {
			t.Errorf("%s: gh ran as %q, want %q", name, got, env)
		}
	}
}
