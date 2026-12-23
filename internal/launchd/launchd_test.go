package launchd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Load tries bootstrap again while launchd is still ending the job of before.
func TestLoadWaitsForTheJobBefore(t *testing.T) {
	wait, every := loadWait, loadEvery
	t.Cleanup(func() { loadWait, loadEvery = wait, every })
	loadWait, loadEvery = time.Minute, time.Millisecond
	var calls []string
	run := func(_ context.Context, args ...string) error {
		calls = append(calls, args[0])
		if args[0] == "bootstrap" && len(calls) < 4 {
			return errors.New("Bootstrap failed: 5: Input/output error")
		}
		return nil
	}
	if err := Load(context.Background(), run, "gui/501", "iridium", "/x.plist"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(calls, " "); got != "bootout bootstrap bootstrap bootstrap" {
		t.Fatal(got)
	}
	// One that never loads is said, once the time is up.
	loadWait = 0
	bad := errors.New("no")
	if err := Load(context.Background(), func(context.Context, ...string) error { return bad }, "gui/501", "iridium", "/x.plist"); err != bad {
		t.Fatal(err)
	}
}
