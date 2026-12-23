package cli

import (
	"bytes"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// ir link between two machines' terminals: asked, listed, denied, accepted.
func TestLinkCommand(t *testing.T) {
	defer func(d time.Duration) { linkPoll = d }(linkPoll)
	linkPoll = 20 * time.Millisecond
	box, boxAgent, _ := daemonAt(t)
	hub, hubAgent, at := daemonAt(t)
	for name, e := range map[string]adminEnv{"box": box, "hub": hub} {
		if _, err := e.call(http.MethodPut, "/v1/internal/name", api.OwnName{Name: name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"link"}, {"link", "nowhere"}, {"link", at, "--share", "--both"}, {"link", at, "--member"}, {"link", "deny", "x", "--member"}, {"link", at, "--what"}} {
		if code, _, _ := runAs(box, args...); code != 2 {
			t.Errorf("ir %s: %d, want 2", strings.Join(args, " "), code)
		}
	}
	// No login there to use the other as; an agent asks for none.
	if code, _, errs := runAs(box, "link", at); code != 1 || !strings.Contains(errs, "no login") {
		t.Fatalf("no login: %d %q", code, errs)
	}
	if code, _, _ := runAs(boxAgent, "link", at, "--share"); code != 1 {
		t.Fatalf("by an agent: %d", code)
	}

	codes := regexp.MustCompile(`ir link accept (\S+)`)
	ask := func() (code string, done func() (int, string)) {
		t.Helper()
		var out syncBuffer
		end := make(chan int, 1)
		go func() { end <- linkCmd(box, []string{at, "--share"}, &out, &out) }()
		for until := time.Now().Add(15 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if m := codes.FindStringSubmatch(out.String()); m != nil {
				code = m[1]
				break
			}
			if time.Now().After(until) {
				t.Fatalf("no code: %q", out.String())
			}
		}
		return code, func() (int, string) {
			t.Helper()
			select {
			case c := <-end:
				return c, out.String()
			case <-time.After(15 * time.Second):
				t.Fatalf("still waits: %q", out.String())
				return 0, ""
			}
		}
	}

	_, done := ask()
	code, out, errs := runAs(hub, "link", "ls")
	if code != 0 || !strings.Contains(out, "待接受") || !strings.Contains(out, "box") {
		t.Fatalf("ls: %d %q %q", code, out, errs)
	}
	f := strings.Fields(out)
	id := f[len(f)-1]
	if code, _, _ := runAs(hub, "link", "accept", id, "--member"); code != 2 {
		t.Fatalf("Member where nothing here is used: %d", code)
	}
	if code, _, _ := runAs(hubAgent, "link", "accept", id); code != 1 {
		t.Fatalf("accepted by an agent: %d", code)
	}
	if code, out, errs := runAs(hub, "link", "deny", id); code != 0 || !strings.Contains(out, "已拒绝  box") {
		t.Fatalf("deny: %d %q %q", code, out, errs)
	}
	if code, out := done(); code != 1 || !strings.Contains(out, "对方已拒绝") {
		t.Fatalf("denied: %d %q", code, out)
	}

	private, done := ask()
	if code, out, errs := runAs(hub, "link", "accept", private); code != 0 || !strings.Contains(out, "已接受  box") {
		t.Fatalf("accept: %d %q %q", code, out, errs)
	}
	if code, out := done(); code != 0 || !strings.Contains(out, "已连接  hub") {
		t.Fatalf("accepted: %d %q", code, out)
	}
}
