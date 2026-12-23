//go:build !windows

package join

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/joinscript"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
	"github.com/kumoSleeping/iridium/internal/version"
)

// sumsOf is a SHA256SUMS of these files.
func sumsOf(files map[string][]byte) []byte {
	var b strings.Builder
	for name, f := range files {
		s := sha256.Sum256(f)
		b.WriteString(hex.EncodeToString(s[:]) + "  " + name + "\n")
	}
	return []byte(b.String())
}

// iridium (executor only) fetches its release archive from GitHub, or with Proxy through the
// Iridium, checks it against SHA256SUMS and takes the binary out; one that does not match is not
// put in place.
func TestUpdateArchive(t *testing.T) {
	newer := []byte("#!/bin/sh\necho 'iridium v1.0.1'\n")
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct {
		name string
		b    []byte
	}{{"./README.md", []byte("readme")}, {"./" + binaryIn(runtime.GOOS), newer}} {
		tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.b)), Typeflag: tar.TypeReg})
		tw.Write(f.b)
	}
	tw.Close()
	gz.Close()
	archive := joinscript.ArchiveName(runtime.GOOS, runtime.GOARCH)
	sums := sumsOf(map[string][]byte{archive: buf.Bytes()})
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/gh/v1.0.1/"), joinscript.BinaryPrefix) {
		case "SHA256SUMS":
			w.Write(sums)
		case archive:
			w.Write(buf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	was := releases
	releases = func(v string) string { return srv.URL + "/gh/" + v + "/" }
	defer func() { releases = was }()
	for _, proxy := range []bool{false, true} {
		paths = nil
		dir := t.TempDir()
		exe := filepath.Join(dir, "iridium")
		os.WriteFile(exe, []byte("old"), 0o755)
		o := Options{URL: srv.URL, Out: io.Discard, Proxy: proxy, Prog: Program{Name: "iridium --join", Self: "ir-app", Update: true}}
		if err := o.fetchSelf(context.Background(), exe, "v1.0.1"); err != nil {
			t.Fatal(proxy, err)
		}
		if b, _ := os.ReadFile(exe); !bytes.Equal(b, newer) {
			t.Fatalf("in place: %q", b)
		}
		if ents, _ := os.ReadDir(dir); len(ents) != 1 {
			t.Errorf("left beside it: %v", ents)
		}
		want := "/gh/v1.0.1/" + archive
		if proxy {
			want = joinscript.BinaryPrefix + archive
		}
		if !slices.Contains(paths, want) {
			t.Errorf("proxy %v fetched %v, not %s", proxy, paths, want)
		}
		// Through the Iridium only: a computer behind it may not reach GitHub.
		for _, p := range paths {
			if proxy && !strings.HasPrefix(p, joinscript.BinaryPrefix) {
				t.Errorf("by the proxy, yet fetched %s", p)
			}
		}
	}
	// One that says another version is not put in place.
	releases = func(string) string { return srv.URL + "/gh/v1.0.1/" }
	{
		exe := filepath.Join(t.TempDir(), "iridium")
		os.WriteFile(exe, []byte("old"), 0o755)
		o := Options{URL: srv.URL, Out: io.Discard, Prog: Program{Name: "iridium --join", Self: "ir-app", Update: true}}
		if err := o.fetchSelf(context.Background(), exe, "v1.0.2"); err == nil || !strings.Contains(err.Error(), "not iridium v1.0.2") {
			t.Fatalf("another version: %v", err)
		}
		if b, _ := os.ReadFile(exe); string(b) != "old" {
			t.Fatalf("another version in place: %q", b)
		}
	}
	sums = sumsOf(map[string][]byte{archive: []byte("another")})
	exe := filepath.Join(t.TempDir(), "iridium")
	os.WriteFile(exe, []byte("old"), 0o755)
	o := Options{URL: srv.URL, Out: io.Discard, Prog: Program{Name: "iridium --join", Self: "ir-app", Update: true}}
	if err := o.fetchSelf(context.Background(), exe, "v1.0.1"); err == nil || !strings.Contains(err.Error(), "SHA256SUMS") {
		t.Fatalf("a bad sum: %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatalf("a bad one in place: %q", b)
	}
}

// By the hello's answer an executor updates itself for a newer release alone, and only the
// program that is one (fetchSelf: TestUpdateArchive). What it fetches here is not there: nothing
// is put in place.
func TestUpdate(t *testing.T) {
	wasV := version.Version
	version.Version = "v1.0.0"
	defer func() { version.Version = wasV }()
	ex, err := executor.New(executor.Options{State: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, offered string
		program, take bool
	}{
		{"the same version", "v1.0.0", true, false},
		{"a build of no release", "1.0.1-dev.2", true, false},
		// Up only: an Iridium of an older release does not take this one back (2026-11-23).
		{"an older release", "v0.9.9", true, false},
		{"a newer one, to ir join", "v1.0.1", false, false},
		{"a newer one", "v1.0.1", true, true},
	} {
		synctest.Test(t, func(t *testing.T) {
			fetched := false
			none := roundTrip(func(r *http.Request) (*http.Response, error) {
				fetched = true
				return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Body: http.NoBody, Request: r}, nil
			})
			o := Options{URL: "http://iridium", Proxy: true, HTTP: &http.Client{Transport: none}, Out: io.Discard,
				Prog: Program{Name: "iridium --join", Self: "ir-app", Update: c.program}}
			o.newer(t.Context(), ex, wire.HelloReply{Version: c.offered}, func() { t.Errorf("%s: restarted", c.name) })
			synctest.Wait()
			if fetched != c.take {
				t.Errorf("%s: fetched %v", c.name, fetched)
			}
		})
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// With agents running between turns (kumo, 2026-12-03: Otae-1's stayed on v0.2.91 two weeks, its
// agents never all ended), it restarts once those left are idle as the Iridium says, and waits
// while one is in a turn.
func TestRestartWhenAgentsIdle(t *testing.T) {
	was := idleEvery
	idleEvery = 10 * time.Millisecond
	defer func() { idleEvery = was }()
	root := t.TempDir()
	hub := &remote.Hub{Dir: func(unit string) string { return filepath.Join(root, unit) }, Logf: t.Logf}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.Serve(w, r, "m1", "pc") }))
	defer srv.Close()
	ex, err := executor.New(executor.Options{URL: "ws" + strings.TrimPrefix(srv.URL, "http"), State: t.TempDir(), Shell: true, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = ex.Run(ctx); close(done) }()
	defer func() { cancel(); <-done; ex.Close() }()
	mc := hub.Machine("m1")
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, ok := mc.Hello(); ok {
			break
		}
		if time.Now().After(end) {
			t.Fatal("not connected")
		}
	}
	l := mc.Launcher()
	for _, u := range []string{"a", "b"} {
		dir := filepath.Join(root, u)
		if err := hold.Prepare(dir, hold.Spec{Argv: []string{"/bin/sh", "-c", "echo ready; cat > /dev/null"}, Env: os.Environ(), Cwd: root}); err != nil {
			t.Fatal(err)
		}
		if err := l.Start(ctx, platform.Unit{Name: u}); err != nil {
			t.Fatal(err)
		}
	}
	busy := func(n int) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ex.Busy() != n; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d busy, want %d", ex.Busy(), n)
			}
		}
	}
	busy(2) // started there, nothing said of them
	idle := l.(interface{ Idle(string, bool) }).Idle
	idle("a", true) // b is in a turn
	busy(1)
	o := Options{Out: io.Discard, Prog: Program{Name: "iridium", Self: "ir-app", Update: true},
		Ask: func(ctx context.Context, _ string) bool { <-ctx.Done(); return false }} // nobody answers
	// Each look at what is at work waits for the test: by the fourth (the first, the question's,
	// and two more), one of those that wait for the end has been acted on.
	looks, restarted := make(chan struct{}), make(chan struct{})
	look := func() int { looks <- struct{}{}; return ex.Busy() }
	go o.restartWhen(ctx, look, "v1.0.1", func() { close(restarted) })
	late := time.After(30 * time.Second)
	for range 4 {
		select {
		case <-looks:
		case <-restarted:
			t.Fatal("restarted while b was in a turn")
		case <-late:
			t.Fatal("not looked at again")
		}
	}
	idle("b", true) // its turn ended: both run, neither at work
	for {
		select {
		case <-looks:
		case <-restarted:
			return
		case <-late:
			t.Fatal("not restarted with its agents idle")
		}
	}
}
