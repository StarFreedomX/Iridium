package desktop

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/launchd"
)

// loginEnv takes the environment the person's login shell sets up: an app started from the Finder
// or the Dock gets launchd's (PATH /usr/bin:/bin:/usr/sbin:/sbin), with none of what the shell's
// files add (Homebrew, npm's and ~/.local/bin, the agents' keys), and found no agents to offer
// (kumo, 2026-11-20). What the shell says goes in; PATH is the shell's. Not on Windows, whose
// programs get the person's own environment.
func loginEnv(logf func(string, ...any)) {
	if isWindows {
		return
	}
	sh, env, err := shellEnv(context.Background(), 8*time.Second)
	if err != nil {
		logf("login shell %s: %v", sh, err)
		return
	}
	n := 0
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" || strings.HasPrefix(k, "IRIDIUM_") || strings.HasPrefix(k, "IR_APP_") {
			continue
		}
		switch k {
		case "PWD", "OLDPWD", "SHLVL", "_", "TERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERM_SESSION_ID":
			continue
		}
		if _, set := os.LookupEnv(k); set && k != "PATH" {
			continue
		}
		os.Setenv(k, v)
		n++
	}
	logf("login shell %s: %d variables, PATH %s", sh, n, os.Getenv("PATH"))
}

// LoginPath takes the login shell's PATH where this process has only launchd's. loginEnv gives the
// shell 8 seconds, the window waiting for it: too few as a Mac starts up (nvm, conda and Homebrew
// off a cold disk), and ir start, run by the app, wrote launchd's PATH into the service, whose
// commands found no node or pnpm from then on (StarFreedomX, 2026-12-24). So ir start asks again,
// no window waiting; the runtime too, for a service written so before.
func LoginPath(ctx context.Context, logf func(string, ...any)) {
	if os.Getenv("PATH") != launchd.DefaultPath {
		return
	}
	sh, env, err := shellEnv(ctx, 30*time.Second)
	if err != nil {
		logf("login shell %s: %v", sh, err)
		return
	}
	for _, kv := range env {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok && p != "" {
			os.Setenv("PATH", p)
		}
	}
	logf("login shell %s: PATH %s", sh, os.Getenv("PATH"))
}

// shellEnv is the environment the person's login shell, sh, sets up (NAME=VALUE), had within limit.
func shellEnv(ctx context.Context, limit time.Duration) (sh string, env []string, err error) {
	sh = os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
		if _, err := os.Stat(sh); err != nil {
			sh = "/bin/sh"
		}
	}
	const start, end = "__ir_app_env_start__", "__ir_app_env_end__"
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	// Interactive and login, as a terminal's: what .zshrc and .zprofile add both.
	cmd := exec.CommandContext(ctx, sh, "-ilc", "printf '%s\\0' "+start+"; env -0; printf '%s\\0' "+end)
	cmd.Stdin = nil
	cmd.WaitDelay = 2 * time.Second // what the shell's files leave running holds its output open
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return sh, nil, err
	}
	i := bytes.Index(out, []byte(start+"\x00"))
	j := bytes.LastIndex(out, []byte(end+"\x00"))
	if i < 0 || j < i {
		return sh, nil, errors.New("no environment")
	}
	return sh, strings.Split(string(out[i+len(start)+1:j]), "\x00"), nil
}
