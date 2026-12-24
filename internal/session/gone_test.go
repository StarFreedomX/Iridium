package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/hub"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A session whose folder is removed goes to the archive for it (Gone), kept in the store, and
// comes back when the folder does; archived by hand meanwhile, it stays archived. An agent at
// work there is not stopped: the row is gone once its turn ends. One not running is not started
// there: its start says the folder.
func TestFolderGone(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	ctx := context.Background()
	dir := filepath.Join(r.cwd, "proj")
	os.MkdirAll(dir, 0o700)
	id, err := r.m.Create(ctx, api.NewSession{Cwd: dir, Text: "hello"}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the reply", func(s *api.SessionState) bool {
		return s.Last != nil && s.Last.Text == "ok: hello" && s.Status == api.StatusIdle
	})
	row := func() api.Session {
		t.Helper()
		l, err := r.m.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range l {
			if s.ID == id {
				return s
			}
		}
		t.Fatalf("%s not listed", id)
		return api.Session{}
	}
	check := func() {
		t.Helper()
		r.m.SettleList()
		r.m.CheckFolders(ctx)
		r.m.SettleList()
	}
	check()
	if s := row(); s.Gone || s.Archived {
		t.Fatalf("its folder there: %+v", s)
	}

	// Gone: archived for it, in the store too.
	os.RemoveAll(dir)
	check()
	if s := row(); !s.Gone || !s.Archived {
		t.Fatalf("its folder gone: %+v", s)
	}
	if s, _ := r.m.State(id); !s.Gone || !s.Archived {
		t.Fatalf("its state, folder gone: %+v", s.Session)
	}
	kept, _ := r.store.GoneFolders()
	if kept[store.GoneFolder{Path: dir}] == 0 {
		t.Fatalf("not kept gone: %v", kept)
	}
	// The first list a daemon starting again makes, no folder looked at yet: gone in it already.
	r.m.Stop(ctx, id)
	r.waitState(id, "stopped", func(s *api.SessionState) bool { return !s.Live })
	r.m.Close()
	o := r.options()
	o.Hub = hub.New()
	if r.m, err = New(o); err != nil {
		t.Fatal(err)
	}
	r.m.Load()
	if s := row(); !s.Gone {
		t.Fatalf("shown back by a restart: %+v", s)
	}
	r.again()
	// Brought back by hand while gone: said so, still in the archive.
	if err := r.m.ArchiveTree(ctx, id, false); !errors.Is(err, ErrFolderGone) {
		t.Fatalf("restored with its folder gone: %v", err)
	}
	// Not started there.
	if _, err := r.m.Send(ctx, id, "again", "网页"); !errors.Is(err, ErrFolderGone) {
		t.Fatalf("woken with its folder gone: %v", err)
	}

	// Back.
	os.MkdirAll(dir, 0o700)
	if gone, err := r.m.Recheck(ctx, id); err != nil || gone {
		t.Fatalf("rechecked: %v %v", gone, err)
	}
	if s := row(); s.Gone || s.Archived {
		t.Fatalf("its folder back: %+v", s)
	}
	if kept, _ := r.store.GoneFolders(); len(kept) != 0 {
		t.Fatalf("still kept gone: %v", kept)
	}

	// Archived by hand while gone: stays archived once back.
	os.RemoveAll(dir)
	check()
	if err := r.m.ArchiveTree(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o700)
	check()
	if s := row(); s.Gone || !s.Archived {
		t.Fatalf("archived by hand, its folder back: %+v", s)
	}
	if err := r.m.ArchiveTree(ctx, id, false); err != nil {
		t.Fatal(err)
	}

	// At work as it goes: not gone (nor stopped) till its turn ends.
	release := filepath.Join(t.TempDir(), "release")
	if _, err := r.m.Send(ctx, id, release+" UNTIL", "网页"); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "at work", func(s *api.SessionState) bool { return s.Status == api.StatusRunning })
	os.RemoveAll(dir)
	check()
	if s := row(); s.Gone || s.Archived {
		t.Fatalf("at work, its folder gone: %+v", s)
	}
	os.WriteFile(release, nil, 0o600)
	r.waitState(id, "gone once its turn ended", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Gone })
	r.m.SettleList()
	if s := row(); !s.Gone || !s.Archived {
		t.Fatalf("its turn over, folder gone: %+v", s)
	}
}
