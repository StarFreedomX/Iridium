package cli

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ghenv"
	"github.com/kumoSleeping/iridium/internal/irhelp"
)

// ir github (docs/api.md "GitHub"): what an agent's git and gh run through, put in its environment
// by Iridium (ghenv): git's credential helper (credential), the gh in front of the real one (gh),
// each asking for the token of the person the agent's turn is for. This machine's gh signed in to
// that same account: its own login instead (machineToken). None bound: git's own helpers and gh's
// own login, as without Iridium. IR_GITHUB_USER=<member> asks for another's.
func githubCmd(e adminEnv, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		var l api.GitHubList
		if _, err := e.call("GET", "/v1/internal/github", nil, &l); err != nil {
			return failed(stderr, "github", err)
		}
		for _, b := range l.Bindings {
			mark := " "
			if b.Member == l.Turn {
				mark = "*"
			}
			if b.Node != "" {
				fmt.Fprintf(stdout, "%s %s\t@%s\t[%s]\n", mark, b.Name, b.Login, b.Node)
			} else {
				fmt.Fprintf(stdout, "%s %s\t@%s\n", mark, b.Name, b.Login)
			}
		}
		switch {
		case l.Revoked:
			fmt.Fprintln(stdout, "this turn: permissions revoked (GitHub disabled)")
		case len(l.Warnings) > 0:
			fmt.Fprintf(stdout, "this turn: lookup incomplete (%s)\n", strings.Join(l.Warnings, "; "))
		case l.Ambiguous:
			fmt.Fprintln(stdout, "this turn: multiple GitHub accounts — set IR_GITHUB_USER=<name or @login>")
		case l.Turn == "":
			fmt.Fprintln(stdout, "this turn: the machine's own git and gh login")
		}
		return 0
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, irhelp.Command("github"))
		return 0
	case "credential":
		return githubCredential(e, args[1:], stdout, stderr)
	case "gh":
		return githubGh(e, args[1:], stderr)
	}
	fmt.Fprintln(stderr, "usage: ir github [credential get|store|erase | gh …]")
	return 2
}

// githubToken is the token for this turn (or IR_GITHUB_USER's); ok false: none bound.
func githubToken(e adminEnv) (api.GitHubToken, bool, error) {
	path := "/v1/internal/github/token"
	if u := strings.TrimSpace(os.Getenv(ghenv.UserVar)); u != "" {
		path += "?user=" + url.QueryEscape(u)
	}
	var t api.GitHubToken
	code, err := e.call("GET", path, nil, &t)
	if err != nil {
		return t, false, err
	}
	if code == 204 {
		return t, false, nil
	}
	if code != 200 || t.Token == "" {
		return t, false, fmt.Errorf("incomplete GitHub binding response (HTTP %d)", code)
	}
	return t, true, nil
}

// githubCredential is git's credential helper (gitcredentials(7)): get answers with the turn's
// token; store and erase of it are dropped. With none bound, or for what is not its own, git's
// helpers as they were (ghenv: those before it in the environment's config) answer.
func githubCredential(e adminEnv, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return 2
	}
	op := args[0]
	in, _ := io.ReadAll(io.LimitReader(e.stdin, 64<<10))
	attrs := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(in)))
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			attrs[k] = v
		}
	}
	switch op {
	case "get":
		t, ok, err := githubToken(e)
		if err != nil {
			// Stop just this lookup. Other helpers must not silently pick another account.
			fmt.Fprintln(stdout, "quit=true")
			return failed(stderr, "github", err)
		}
		if ok {
			fmt.Fprintf(stdout, "username=%s\npassword=%s\n", ghenv.Username, cmp.Or(machineToken(realGh(), t.Login), t.Token))
			return 0
		}
		return passCredential("fill", in, stdout)
	case "store", "erase":
		if attrs["username"] == ghenv.Username {
			return 0
		}
		verb := map[string]string{"store": "approve", "erase": "reject"}[op]
		return passCredential(verb, in, io.Discard)
	}
	return 0
}

// passCredential hands what git asked to git's own helpers, the config Iridium put after them
// left out; nothing asked of a person (git does that itself after the helpers).
func passCredential(verb string, in []byte, stdout io.Writer) int {
	cmd := exec.Command("git", "credential", verb)
	cmd.Env = append(ghenv.Without(os.Environ()), "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = strings.NewReader(string(in))
	out, err := cmd.Output()
	if err != nil {
		return 0 // none answered: git goes on as it would have
	}
	_, _ = stdout.Write(out)
	return 0
}

// githubGh runs the real gh (the first on PATH past Iridium's), as the turn's person where one
// is bound; else as it is.
func githubGh(e adminEnv, args []string, stderr io.Writer) int {
	real := realGh()
	if real == "" {
		fmt.Fprintln(stderr, "gh: not installed")
		return 127
	}
	env := os.Environ()
	t, ok, err := githubToken(e)
	if err != nil {
		fmt.Fprintf(stderr, "ir github: %v\n", err)
		return 1
	}
	if ok && machineToken(real, t.Login) == "" {
		env = append(env, "GH_TOKEN="+t.Token)
	}
	cmd := exec.Command(real, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = os.Stdin, os.Stdout, os.Stderr, env
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "gh: %v\n", err)
		return 127
	}
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		for s := range sig {
			_ = cmd.Process.Signal(s)
		}
	}()
	err = cmd.Wait()
	signal.Stop(sig)
	close(sig)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if err != nil {
		return 1
	}
	return 0
}

// githubAPI is where the machine's own token is looked at (a test's server in tests).
var githubAPI = "https://api.github.com"

// machineToken is the token this machine's gh (real) is signed in with, where that is login's
// own account and may do all a binding may (ghenv.Scopes); else "". An organization lets GitHub's
// own gh in where it keeps other OAuth apps, Iridium's too, out: the same account bound to
// Iridium gets a 403 there (kumo, 2026-12-23). Asked here, where gh runs, not of the server: a
// terminal at a Link's host gets its token from the Iridium its turn runs at, another machine.
func machineToken(real, login string) string {
	if real == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, real, "auth", "token", "--hostname", "github.com").Output()
	tok := strings.TrimSpace(string(out))
	if err != nil || tok == "" {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, "GET", githubAPI+"/user", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var who struct {
		Login string `json:"login"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&who) != nil || !strings.EqualFold(who.Login, login) {
		return ""
	}
	has := strings.FieldsFunc(resp.Header.Get("X-OAuth-Scopes"), func(r rune) bool { return r == ',' || r == ' ' })
	if slices.Contains(has, "admin:org") || slices.Contains(has, "write:org") {
		has = append(has, "read:org") // each holds it, and GitHub names the widest alone
	}
	for _, s := range strings.Fields(ghenv.Scopes) {
		if !slices.Contains(has, s) {
			return ""
		}
	}
	return tok
}

// realGh is the gh on PATH that is not Iridium's (ghenv.ShimVar's directory).
func realGh() string {
	shim := os.Getenv(ghenv.ShimVar)
	name := "gh"
	if runtime.GOOS == "windows" {
		name = "gh.exe"
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || (shim != "" && filepath.Clean(dir) == filepath.Clean(shim)) {
			continue
		}
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0) {
			return p
		}
	}
	return ""
}
