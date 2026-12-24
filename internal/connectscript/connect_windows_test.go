package connectscript_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/bash"
	"github.com/kumoSleeping/iridium/internal/cmdline"
	"github.com/kumoSleeping/iridium/internal/connectscript"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

// TestMain: this test's program, under the name connect.ps1 gives it, is the bash it takes.
func TestMain(m *testing.M) {
	if strings.EqualFold(filepath.Base(os.Args[0]), "ir-bash.exe") {
		os.Exit(bash.Main(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// connect.ps1 as a person runs it (in the foreground, its files in a folder of the test's): it
// takes its bash, pairs, connects, and runs lines by sh, ps and cmd. Where there is no bash to
// take it connects all the same, without sh.
func TestPowerShellLive(t *testing.T) {
	t.Run("bash", func(t *testing.T) { connectPS(t, true) })
	t.Run("no bash", func(t *testing.T) { connectPS(t, false) })
}

func connectPS(t *testing.T, has bool) {
	dir := t.TempDir()
	hub := &remote.Hub{Logf: t.Logf}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/internal/exec" && r.Header.Get("Authorization") == "Bearer test-tok":
			hub.Serve(w, r, "comp1", "MyBox")
		case r.URL.Path == "/v1/internal/pair":
			_ = json.NewEncoder(w).Encode(map[string]string{"request": "r1"})
		case r.URL.Path == "/v1/internal/pair/r1":
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "allowed", "token": "test-tok"})
		case r.URL.Path == "/connect.ps1":
			connectscript.Serve(w, r, srv.URL)
		case has && r.URL.Path == "/install/iridium-bash-windows-"+runtime.GOARCH+".exe.gz":
			self, err := os.Open(os.Args[0])
			if err != nil {
				t.Error(err)
				return
			}
			defer self.Close()
			gz := gzip.NewWriter(w)
			_, _ = io.Copy(gz, self)
			_ = gz.Close()
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	raw, err := connectscript.Render("connect.ps1", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	// It ends the `iridium computer` of the computer it is run at: not this one's.
	script := strings.Replace(string(raw), "\nStop-LegacyIr\n", "\n", 1)
	if script == string(raw) {
		t.Fatal("connect.ps1 no longer calls Stop-LegacyIr by itself on a line")
	}
	file := filepath.Join(dir, "connect.ps1")
	if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", file, srv.URL, "code", "--no-service", "--name", "MyBox")
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+dir)
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			_ = exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
			_ = cmd.Wait()
		}
	}
	defer stop()

	mc := hub.Machine("comp1")
	hi, ok := mc.Await(ctx, 45*time.Second)
	if !ok {
		stop()
		t.Fatalf("connect.ps1 did not connect: %s", said.String())
	}
	if got := slices.Contains(hi.Caps, wire.CapRunSh); got != has {
		stop()
		t.Fatalf("run.sh said: %v: %s", got, said.String())
	}
	run := func(with, line string) (out string, code int, took time.Duration) {
		t.Helper()
		from := time.Now()
		r, err := mc.Run(ctx, with, line, dir, nil)
		if err != nil {
			t.Fatalf("%s %.60q: %v", with, line, err)
		}
		for {
			ev, err := r.Next(ctx)
			if err != nil {
				t.Fatalf("%s %.60q: %v", with, line, err)
			}
			if out += ev.Data; ev.Exit != nil {
				if ev.Exit.Code != nil {
					code = *ev.Exit.Code
				}
				return out + ev.Exit.Error, code, time.Since(from)
			}
		}
	}
	if out, code, _ := run(cmdline.PS, "'中文 ' + (1+1); exit 3"); strings.TrimSpace(out) != "中文 2" || code != 3 {
		t.Errorf("ps: %q %d", out, code)
	}
	if out, code, _ := run(cmdline.Cmd, "echo hi"); strings.TrimSpace(out) != "hi" || code != 0 {
		t.Errorf("cmd: %q %d", out, code)
	}
	if !has {
		stop()
		if !strings.Contains(said.String(), "ir sh is not available here") {
			t.Errorf("nothing said of no bash: %s", said.String())
		}
		return
	}
	for _, c := range []struct {
		line, out string
		code      int
	}{
		{"echo \"$PWD\" | grep -c :; echo '错 \"x\" %PATH% $y' | sed 's/x/z/'; exit 7", "1\n错 \"z\" %PATH% $y\n", 7},
		{"cat <<'EOF' | wc -c\n" + strings.Repeat("0123456789abcde\n", 20000) + "EOF", "320000\n", 0},
		{"for f in *.ps1; do echo $f; done", "connect.ps1\n", 0},
	} {
		if out, code, _ := run(cmdline.Sh, c.line); out != c.out || code != c.code {
			t.Errorf("sh %.80q: %q %d", c.line, out, code)
		}
	}
	// A program left in the background, holding the output, does not hold the line.
	if out, _, took := run(cmdline.Sh, "ping -n 30 127.0.0.1 & echo $! > pid; echo on"); !strings.Contains(out, "on\n") || took > 15*time.Second {
		t.Errorf("a program in the background: %q after %v", out, took)
	}
	if out, code, _ := run(cmdline.Sh, "kill $(cat pid) && echo ended"); out != "ended\n" || code != 0 {
		t.Errorf("the background one was not there to end: %q %d", out, code)
	}
	// Stopped, it ends, with what it runs.
	r, err := mc.Run(ctx, cmdline.Sh, "echo on; ping -n 30 127.0.0.1 >/dev/null", dir, nil)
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
	if took := time.Since(from); took > 15*time.Second {
		t.Errorf("stopping took %v", took)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "iridium-connect", "ir-bash*"))
	if len(left) != 1 {
		t.Errorf("files of the bash: %q", left)
	}
}
