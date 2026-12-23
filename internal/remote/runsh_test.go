package remote_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/bash"
	"github.com/kumoSleeping/iridium/internal/cmdline"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

// TestMain: this test's program is `iridium bash`, for the executor of TestRunSh.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "bash" {
		os.Exit(bash.Main(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// sh at a Windows computer (played on another system): from the hub through the executor to the
// program's own bash and back.
func TestRunSh(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	hub := &remote.Hub{Dir: func(unit string) string { return filepath.Join(root, unit) }, Logf: t.Logf}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.Serve(w, r, "m1", "pc") }))
	defer srv.Close()
	ex, err := executor.New(executor.Options{
		URL: "ws" + strings.TrimPrefix(srv.URL, "http"), Token: "tok", State: t.TempDir(), Shell: true, OS: "windows", Logf: t.Logf,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); _ = ex.Run(ctx) }()
	defer func() { cancel(); <-done; ex.Close() }()
	mc := hub.Machine("m1")
	if hi, ok := mc.Await(ctx, 10*time.Second); !ok || !mc.Has(wire.CapRunSh) {
		t.Fatalf("no executor, or one with no sh: %+v", hi)
	}
	run := func(line string) (out, errs string, code int) {
		t.Helper()
		r, err := mc.Run(ctx, cmdline.Sh, line, home, nil)
		if err != nil {
			t.Fatal(err)
		}
		for {
			ev, err := r.Next(ctx)
			if err != nil {
				t.Fatalf("%.60s: %v", line, err)
			}
			if ev.Err {
				errs += ev.Data
			} else {
				out += ev.Data
			}
			if ev.Exit != nil {
				if ev.Exit.Code == nil {
					return out, errs, -1
				}
				return out, errs, *ev.Exit.Code
			}
		}
	}
	for _, c := range []struct {
		line, out, errs string
		code            int
	}{
		{"echo out; echo '错 \"x\" $y' >&2; exit 7", "out\n", "错 \"x\" $y\n", 7},
		{"cat > a.txt <<'EOF'\n一 'two' \"3\" %PATH% `x` \\\nEOF\ncat a.txt | wc -l; cat a.txt", "1\n一 'two' \"3\" %PATH% `x` \\\n", "", 0},
		{"cat <<'EOF' | wc -c\n" + strings.Repeat("0123456789abcde\n", 20000) + "EOF", "320000\n", "", 0},
	} {
		if out, errs, code := run(c.line); out != c.out || errs != c.errs || code != c.code {
			t.Errorf("$ %.80s\n%q %q %d", c.line, out, errs, code)
		}
	}
	// Stopped, it ends, and at once.
	r, err := mc.Run(ctx, cmdline.Sh, "echo on; sleep 30", home, nil)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Now()
	for {
		ev, err := r.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(ev.Data, "on") {
			_ = r.Stop(ctx)
		}
		if ev.Exit != nil {
			break
		}
	}
	if took := time.Since(from); took > 10*time.Second {
		t.Errorf("stopping took %v", took)
	}
}
