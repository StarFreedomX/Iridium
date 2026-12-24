package procmon

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OwnUnit is the systemd service this process is the main one of, without its .service; "" for none.
func OwnUnit() string {
	if os.Getenv("SYSTEMD_EXEC_PID") != strconv.Itoa(os.Getpid()) {
		return ""
	}
	raw, _ := os.ReadFile("/proc/self/cgroup")
	for line := range strings.SplitSeq(string(raw), "\n") {
		if path, cut := strings.CutPrefix(line, "0::"); cut {
			if name, service := strings.CutSuffix(filepath.Base(path), ".service"); service {
				return name
			}
		}
	}
	return ""
}

// Scopes finds the scopes of this account's systemd that hold what an Iridium's sessions started
// beside their own units: a terminal's (platform.Scoper), and what an agent runs by systemd-run
// --scope. Each is known by the environment of a process in it, read once a scope.
type Scopes struct {
	// Socket is the Iridium's (IRIDIUM_SOCKET), Known whether it has a session of that ID: another
	// Iridium of the same account is not taken for it.
	Socket string
	Known  func(session string) bool
	Root   string // where to look; "" the user manager's own cgroup

	mu   sync.Mutex
	at   time.Time
	last map[string][]string
	seen map[string]scopeOf // by directory
	proc string             // "/proc", else a test's
}

type scopeOf struct {
	ours    bool
	session string
}

// scopesFor: how long one look serves, as one sample asks for each session's.
const scopesFor = time.Second

// Of is the cgroup directories of session's scopes; "" is those of no session, a person's terminal.
func (s *Scopes) Of(session string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look()
	return s.last[session]
}

// Rest is the scopes whose session is not one of live: an agent's that has ended.
func (s *Scopes) Rest(live map[string]bool) (dirs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look()
	for session, d := range s.last {
		if !live[session] {
			dirs = append(dirs, d...)
		}
	}
	return dirs
}

func (s *Scopes) look() {
	if time.Since(s.at) < scopesFor {
		return
	}
	s.at = time.Now()
	root, proc := s.Root, s.proc
	if root == "" {
		uid := strconv.Itoa(os.Getuid())
		root = filepath.Join(defaultCgroupRoot, "user.slice", "user-"+uid+".slice", "user@"+uid+".service")
	}
	if proc == "" {
		proc = "/proc"
	}
	found, seen := map[string][]string{}, map[string]scopeOf{}
	for _, dir := range scopeDirs(root) {
		of, known := s.seen[dir]
		if !known {
			if of, known = s.read(proc, dir); !known {
				continue // no process to read yet, or none any more
			}
		}
		seen[dir] = of
		if of.ours {
			found[of.session] = append(found[of.session], dir)
		}
	}
	s.last, s.seen = found, seen
}

// scopeDirs are the scopes in root's slices.
func scopeDirs(root string) (dirs []string) {
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		switch p := filepath.Join(root, e.Name()); filepath.Ext(p) {
		case ".scope":
			dirs = append(dirs, p)
		case ".slice":
			dirs = append(dirs, scopeDirs(p)...)
		}
	}
	return dirs
}

func (s *Scopes) read(proc, dir string) (of scopeOf, ok bool) {
	for _, pid := range cgroupPIDs(dir) {
		raw, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "environ"))
		if err != nil || len(raw) == 0 {
			continue
		}
		socket, term := "", false
		for kv := range strings.SplitSeq(string(raw), "\x00") {
			switch k, v, _ := strings.Cut(kv, "="); k {
			case "IRIDIUM_SOCKET":
				socket = v
			case "IRIDIUM_SESSION":
				of.session = v
			case "IRIDIUM_TERM":
				term = true
			}
		}
		switch {
		case socket != "":
			of.ours = socket == s.Socket
		case of.session != "":
			of.ours = s.Known != nil && s.Known(of.session)
		default:
			of.ours = term
		}
		return of, true
	}
	return of, false
}
