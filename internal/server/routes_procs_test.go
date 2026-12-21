package server

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
)

func TestProcsRoutesLifecycle(t *testing.T) {
	t.Parallel()
	l := start(t)

	// Initial list succeeds and returns empty procs slice.
	var snap api.ProcsSnapshot
	l.want(200, "socket", "GET", "/v1/internal/procs?history=1", nil, &snap)

	// Create a managed service that prints a line and stays alive until stdin closes.
	var created api.ManagedProc
	l.want(200, "socket", "POST", "/v1/internal/procs", api.ProcSpec{
		ID:      "svc-echo",
		Name:    "Echo Service",
		Argv:    []string{"/bin/sh", "-c", "echo proc-started; echo proc-err >&2; cat"},
		Cwd:     t.TempDir(),
		Restart: "no",
	}, &created)
	if created.ID != "svc-echo" || created.Kind != "service" || created.State != "running" {
		t.Fatalf("unexpected created proc: %+v", created)
	}
	t.Cleanup(func() {
		l.do("socket", "DELETE", "/v1/internal/procs/svc-echo", nil, nil)
	})

	// Wait for stdout/stderr logs to appear.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var logs api.ProcLogs
		l.want(200, "socket", "GET", "/v1/internal/procs/svc-echo/logs?tail=50", nil, &logs)
		if strings.Contains(logs.Out, "proc-started") && strings.Contains(logs.Err, "proc-err") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("logs did not contain expected output: %+v", logs)
		}
		time.Sleep(40 * time.Millisecond)
	}

	// Patch name and restart policy.
	newName := "Echo Renamed"
	pol := "on-failure"
	var patched api.ManagedProc
	l.want(200, "socket", "PATCH", "/v1/internal/procs/svc-echo", api.ProcPatch{
		Name:    &newName,
		Restart: &pol,
	}, &patched)
	if patched.Name != "Echo Renamed" || patched.Restart != "on-failure" {
		t.Fatalf("unexpected patched proc: %+v", patched)
	}

	// Stop, then start, then restart.
	var stopped api.ManagedProc
	l.want(200, "socket", "POST", "/v1/internal/procs/svc-echo/stop", nil, &stopped)
	if stopped.State != "stopped" {
		t.Fatalf("expected stopped, got %+v", stopped)
	}
	var started api.ManagedProc
	l.want(200, "socket", "POST", "/v1/internal/procs/svc-echo/start", nil, &started)
	if started.State != "running" || started.PID <= 0 {
		t.Fatalf("expected running with PID, got %+v", started)
	}

	// List includes the service.
	snap = api.ProcsSnapshot{}
	l.want(200, "socket", "GET", "/v1/internal/procs", nil, &snap)
	found := false
	for _, p := range snap.Procs {
		if p.ID == "svc-echo" && p.Name == "Echo Renamed" && p.State == "running" {
			found = true
		}
	}
	if !found {
		t.Fatalf("svc-echo not found in snapshot: %+v", snap.Procs)
	}

	// Clear-agents endpoint works even when zero agents are live.
	var cleared api.ClearAgentsReply
	l.want(200, "socket", "POST", "/v1/internal/procs/clear-agents", api.ClearAgentsRequest{}, &cleared)
	if !cleared.OK || cleared.Stopped != 0 {
		t.Fatalf("unexpected clear-agents reply: %+v", cleared)
	}

	// Delete removes service cleanly.
	var del map[string]bool
	l.want(200, "socket", "DELETE", "/v1/internal/procs/svc-echo", nil, &del)
	if !del["ok"] {
		t.Fatalf("expected ok on delete: %+v", del)
	}
	l.want(404, "socket", "GET", "/v1/internal/procs/svc-echo/logs", nil, nil)
	_ = os.Getpid()
}

func TestProcsDetectStdinAndLogStream(t *testing.T) {
	t.Parallel()
	l := start(t)

	// 1. Detect project manifests in a directory.
	projDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(projDir, "package.json"), []byte(`{"scripts":{"dev":"vite"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var det api.ProcDetectReply
	l.want(200, "socket", "POST", "/v1/internal/procs/detect", api.ProcDetectReq{Cwd: projDir}, &det)
	if len(det.Items) == 0 || det.Items[0].Port != 5173 {
		t.Fatalf("unexpected detect reply: %+v", det)
	}

	// 2. Start a console-mode service and verify stdin + SSE log stream.
	var created api.ManagedProc
	l.want(200, "socket", "POST", "/v1/internal/procs", api.ProcSpec{
		ID:      "svc-console",
		Name:    "Console Echo",
		Mode:    "console",
		Argv:    []string{"/bin/sh", "-c", "echo boot-ok; while IFS= read -r line; do echo \"got:$line\"; [ \"$line\" = \"stop\" ] && exit 0; done"},
		Cwd:     projDir,
		StopCmd: "stop",
		Restart: "no",
	}, &created)
	if created.Mode != "console" || created.State != "running" {
		t.Fatalf("unexpected console proc: %+v", created)
	}
	t.Cleanup(func() {
		l.do("socket", "DELETE", "/v1/internal/procs/svc-console", nil, nil)
	})

	// Open SSE stream on Unix socket and assert we see the echoed stdin line.
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://unix/v1/internal/procs/svc-console/logs/stream?tail=50", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := l.sock.Do(req)
	if err != nil {
		t.Fatalf("SSE request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("SSE status=%d", resp.StatusCode)
	}

	// Send a line to stdin and confirm SSE delivers it.
	var stdinRes map[string]bool
	l.want(200, "socket", "POST", "/v1/internal/procs/svc-console/stdin", api.ProcStdin{Text: "hello-sse"}, &stdinRes)
	if !stdinRes["ok"] {
		t.Fatalf("unexpected stdin reply: %+v", stdinRes)
	}

	sc := bufio.NewScanner(resp.Body)
	seen := false
	for sc.Scan() {
		if strings.Contains(sc.Text(), "got:hello-sse") {
			seen = true
			break
		}
	}
	if !seen {
		t.Fatalf("SSE log stream did not deliver got:hello-sse (err=%v)", sc.Err())
	}
	cancel()

	// Graceful stop via StopCmd.
	var stopped api.ManagedProc
	l.want(200, "socket", "POST", "/v1/internal/procs/svc-console/stop", nil, &stopped)
	if stopped.State != "stopped" {
		t.Fatalf("expected stopped, got %+v", stopped)
	}

	// 3. relayFacts.ProcRef enforces host bash permission: authorized host gets live ProcRef, guest gets false.
	owner := l.s.webWho(l.s.meID(), "owner")
	ref, ok := (relayFacts{l.s}).ProcRef("sess-1", "svc-console", &owner)
	if !ok || ref.ID != "svc-console" || ref.Mode != "console" || ref.StopCmd != "stop" {
		t.Fatalf("expected ProcRef for host owner, got ok=%v ref=%+v", ok, ref)
	}
	guest := gate.Identity{Self: l.s.self, Login: "guest-login"}
	if _, ok := (relayFacts{l.s}).ProcRef("sess-1", "svc-console", &guest); ok {
		t.Fatalf("expected ProcRef denied for unprivileged guest")
	}
}
