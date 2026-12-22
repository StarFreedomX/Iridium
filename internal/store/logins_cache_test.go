package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/gate"
)

// Logins and Login are kept once read: every write of a login is seen by the next read.
func TestLoginsKeptTillChanged(t *testing.T) {
	t.Parallel()
	s, err := Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := time.Unix(100, 0)
	ok := func(done bool, err error) {
		t.Helper()
		if err != nil || !done {
			t.Fatal(done, err)
		}
	}
	// want reads the login by both ways; nil: there is none.
	want := func(what, app string, is func(AppLogin) bool) {
		t.Helper()
		l, there, err := s.Login(app, "u")
		all, e := s.Logins()
		if err != nil || e != nil {
			t.Fatal(what, err, e)
		}
		if is == nil {
			if there || len(all) != 0 {
				t.Fatalf("%s: still there: %+v, %+v", what, l, all)
			}
			return
		}
		if !there || !is(l) || len(all) != 1 || all[0] != l {
			t.Fatalf("%s: %+v, %+v", what, l, all)
		}
	}
	want("none", "bot", nil)
	ok(s.AddLogin("bot", "u", "one", 3, at))
	want("added", "bot", func(l AppLogin) bool { return l.Name == "one" && l.ApprovedAt.IsZero() })
	ok(s.ApproveLogin("bot", "u", at))
	want("approved", "bot", func(l AppLogin) bool { return l.ApprovedAt.Equal(at) })
	ok(s.RenameLogin("bot", "u", "two"))
	want("renamed", "bot", func(l AppLogin) bool { return l.Name == "two" })
	ok(s.SetLoginAgent("bot", "u", "claude", "Opus"))
	want("agent", "bot", func(l AppLogin) bool { return l.Agent == "claude" && l.Runs == "Opus" })
	if err := s.TouchLogin("bot", "u", at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	want("touched", "bot", func(l AppLogin) bool { return l.LastActive.Equal(at.Add(time.Hour)) })
	if _, err := s.RewriteMemberID("bot", "bot2"); err != nil {
		t.Fatal(err)
	}
	want("its app renamed", "bot2", func(l AppLogin) bool { return l.App == "bot2" })
	ok(s.DeleteLogin("bot2", "u"))
	want("deleted", "bot2", nil)
	ok(s.AddApprovedLogin("bot", "u", "one", at))
	want("added approved", "bot", func(l AppLogin) bool { return !l.ApprovedAt.IsZero() })
	if err := s.Gate().Apply(gate.Change{DeleteEndpoints: []string{"bot"}}); err != nil {
		t.Fatal(err)
	}
	want("its app deleted", "bot", nil)
}
