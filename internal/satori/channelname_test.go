package satori

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A channel of no name yet is called by its folder, on a Windows computer too (kumo, 2026-12-23:
// members' channels were called P:\ERAVJ\Codex).
func TestUnnamedChannel(t *testing.T) {
	for _, tc := range []struct {
		ss   api.Session
		want string
	}{
		{api.Session{ID: "c", Cwd: "/home/k/git"}, "git"},
		{api.Session{ID: "c", Cwd: `P:\ERAVJ\Codex`, Computer: "pc"}, "Codex"},
		{api.Session{ID: "c", Cwd: `P:\ERAVJ\Codex`, Computer: "pc", Name: "掉帧排查"}, "掉帧排查"},
	} {
		if got := channelOf(tc.ss).Name; got != tc.want {
			t.Errorf("%s: %q, want %q", tc.ss.Cwd, got, tc.want)
		}
	}
}
