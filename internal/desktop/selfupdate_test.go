package desktop

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/update"
)

// The app's own update: a newer release on GitHub downloaded ahead, shown as ready, put in place
// and the app started again only once asked; one on disk already only restarts.
func TestSelfUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake binary is a shell script")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "iridium")
	os.WriteFile(exe, []byte("old"), 0o755)
	bin := []byte("#!/bin/sh\necho iridium v1.3.0\n")
	var tgz bytes.Buffer
	zw := gzip.NewWriter(&tgz)
	tw := tar.NewWriter(zw)
	tw.WriteHeader(&tar.Header{Name: "iridium", Mode: 0o755, Size: int64(len(bin)), Typeflag: tar.TypeReg})
	tw.Write(bin)
	tw.Close()
	zw.Close()
	archive := tgz.Bytes()
	sum := sha256.Sum256(archive)
	name := "iridium-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	var srv *httptest.Server
	latest := func() string {
		return fmt.Sprintf(`{"tag_name":"v1.3.0","assets":[{"name":"%s","browser_download_url":"%s/dl/%s","size":%d,"digest":"sha256:%s"}]}`,
			name, srv.URL, name, len(archive), hex.EncodeToString(sum[:]))
	}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases":
			fmt.Fprint(w, "["+latest()+"]")
		case "/repos/o/r/releases/latest":
			fmt.Fprint(w, latest())
		case "/dl/" + name:
			w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	var changed, relaunched atomic.Int32
	s := newSelfUpdate(update.Options{Source: "github:o/r", GitHubAPI: srv.URL, Current: "v1.2.0", Exe: exe},
		true, func() { changed.Add(1) }, func() { relaunched.Add(1) }, t.Logf)
	s.onDisk = func() string { return "" }
	if v := s.view(); v.Phase != "" {
		t.Fatalf("before a check: %+v", v)
	}
	s.check(true)
	wait(t, func() bool { return s.view().Phase == "ready" })
	if v := s.view(); v.Version != "v1.3.0" || changed.Load() == 0 {
		t.Fatalf("ready: %+v, told %d", v, changed.Load())
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" || relaunched.Load() != 0 {
		t.Fatal("put in place, or restarted, before it was asked")
	}
	m := s.view().fields(map[string]any{})
	if m["update"] != "v1.3.0" || m["updatePct"] != nil {
		t.Fatalf("fields %v", m)
	}
	// Opened again soon: not looked for again.
	before := s.checked
	s.check(false)
	if !s.checked.Equal(before) {
		t.Error("looked again at once")
	}
	s.restart()
	wait(t, func() bool { return relaunched.Load() == 1 })
	if b, _ := os.ReadFile(exe); !bytes.Equal(b, bin) {
		t.Fatalf("not replaced: %q", b)
	}

	// Another put a newer binary on disk: shown ready, a restart only restarts where it is the latest.
	onDisk := func(v, api string) *selfUpdate {
		os.WriteFile(exe, []byte("disk"), 0o755)
		relaunched.Store(0)
		d := newSelfUpdate(update.Options{Source: "github:o/r", GitHubAPI: api, Current: "v1.1.0", Exe: exe},
			true, nil, func() { relaunched.Add(1) }, t.Logf)
		d.onDisk = func() string { return v }
		d.check(false)
		if got := d.view(); got.Phase != "ready" || got.Version != v {
			t.Fatalf("on disk: %+v", got)
		}
		d.restart()
		wait(t, func() bool { return relaunched.Load() == 1 })
		return d
	}
	onDisk("v1.3.0", srv.URL)
	if b, _ := os.ReadFile(exe); string(b) != "disk" {
		t.Fatalf("the latest on disk replaced: %q", b)
	}
	// One published since it was put there goes in first: one restart, not two.
	onDisk("v1.2.0", srv.URL)
	if b, _ := os.ReadFile(exe); !bytes.Equal(b, bin) {
		t.Fatalf("restarted on the older one on disk: %q", b)
	}
	// GitHub not reached: the one on disk.
	onDisk("v1.2.0", srv.URL+"/down")
	if b, _ := os.ReadFile(exe); string(b) != "disk" {
		t.Fatalf("offline: %q", b)
	}

	// A build from source: nothing looked for.
	n := newSelfUpdate(update.Options{}, false, nil, nil, t.Logf)
	n.onDisk = func() string { return "" }
	n.check(true)
	if v := n.view(); v.Phase != "" {
		t.Fatalf("dev: %+v", v)
	}
}

// A manual check can still show progress during a download. If the channel changes,
// check it once more without ever offering the discarded beta for restart.
func TestSelfUpdateSwitchDuringDownload(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake binary is a shell script")
	}
	const bin = "#!/bin/sh\necho iridium b.abcdef1\n"
	var beta atomic.Bool
	beta.Store(true)
	var checks atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bin" {
			close(started)
			select {
			case <-release:
			case <-time.After(10 * time.Second):
				t.Error("manual check blocked on the download")
			}
			fmt.Fprint(w, bin)
			return
		}
		checks.Add(1)
		fmt.Fprintf(w, `{"version":"b.abcdef1","url":"http://%s/bin","sha256":"%x"}`, r.Host, sha256.Sum256([]byte(bin)))
	}))
	defer srv.Close()
	var s *selfUpdate
	s = newSelfUpdate(update.Options{Source: srv.URL, Current: "v1.2.0", Exe: filepath.Join(t.TempDir(), "iridium"), Beta: beta.Load},
		true, func() {
			if v := s.view(); v.Phase == "ready" {
				t.Errorf("offered beta after switching it off: %+v", v)
			}
		}, nil, t.Logf)
	s.onDisk = func() string { return "" }
	done := make(chan struct{})
	go func() { s.check(true); close(done) }()
	select {
	case <-started:
	case <-done:
		t.Fatal("beta download never started")
	}
	s.check(true)
	beta.Store(false)
	s.check(true)
	if v := s.view(); v.Phase != "downloading" {
		t.Errorf("progress during manual check: %+v", v)
	}
	close(release)
	<-done
	if v := s.view(); v.Phase != "" || checks.Load() < 2 {
		t.Fatalf("expected a recheck and no update, got %d checks and %+v", checks.Load(), v)
	}
}

// noUpdate is the update of an app that is none's concern here. Its binary on disk is this test's
// own, which asked its version runs every test here again: not asked.
func noUpdate(t *testing.T) *selfUpdate {
	s := newSelfUpdate(update.Options{}, false, func() {}, func() {}, t.Logf)
	s.onDisk = func() string { return "" }
	return s
}

func wait(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}

// Its restart pressed and the update not to be had (otae-c #1113: pressed, nothing seen happen):
// failed, and why, shown; not restarted.
func TestSelfUpdateRestartFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	t.Cleanup(srv.Close)
	exe := filepath.Join(t.TempDir(), "iridium")
	os.WriteFile(exe, []byte("old"), 0o755)
	var relaunched atomic.Int32
	s := newSelfUpdate(update.Options{Source: "github:o/r", GitHubAPI: srv.URL, Current: "v1.2.0", Exe: exe},
		true, nil, func() { relaunched.Add(1) }, t.Logf)
	s.onDisk = func() string { return "" }
	s.restart()
	wait(t, func() bool { return s.view().Phase == "failed" })
	if m := s.view().fields(map[string]any{}); m["updateError"] == "" || m["updating"] != nil || relaunched.Load() != 0 {
		t.Fatalf("failed: %v, restarted %d", m, relaunched.Load())
	}
}

// A server back up may have started again on a new release: looked for then, at most once in
// updateBack; else each updateEvery.
func TestCheckAfter(t *testing.T) {
	looks := 0
	s := &selfUpdate{onDisk: func() string { looks++; return "" }}
	s.checked = time.Now().Round(0).Add(-updateBack + time.Minute)
	s.serverBack()
	if looks != 0 {
		t.Fatal("looked again within updateBack")
	}
	s.checked = s.checked.Add(-time.Minute)
	s.checkAfter(updateEvery)
	if looks != 0 {
		t.Fatal("looked before updateEvery")
	}
	s.serverBack()
	if looks != 1 {
		t.Fatalf("a server back: looked %d times", looks)
	}
}

// Where the person installs it (a phone's), a newer release is only looked for, and pressed put
// before them; the app is not started again.
func TestSelfUpdateOpened(t *testing.T) {
	version := atomic.Value{}
	version.Store("v1.3.0")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := fmt.Sprintf(`{"tag_name":"%s","assets":[]}`, version.Load())
		switch r.URL.Path {
		case "/repos/o/r/releases":
			fmt.Fprint(w, "["+rel+"]")
		case "/repos/o/r/releases/latest":
			fmt.Fprint(w, rel)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s := newSelfUpdate(update.Options{Source: "github:o/r", GitHubAPI: srv.URL, Current: "v1.2.0"},
		true, nil, func() { t.Error("started again") }, t.Logf)
	s.onDisk = func() string { return "" }
	opened := make(chan string, 1)
	s.open = func(v string) error { opened <- v; return nil }
	s.restart() // nothing found yet: nothing opened
	s.check(true)
	if v := s.view(); v.Phase != "ready" || v.Version != "v1.3.0" {
		t.Fatalf("found: %+v", v)
	}
	s.restart()
	if v := <-opened; v != "v1.3.0" || apkURL(v) != "https://github.com/kumoSleeping/Iridium/releases/download/v1.3.0/iridium-app-android-arm64.apk" {
		t.Fatalf("opened %s: %s", v, apkURL(v))
	}
	version.Store("v1.2.0")
	s.check(true)
	if v := s.view(); v.Phase != "" {
		t.Fatalf("none newer: %+v", v)
	}
}
