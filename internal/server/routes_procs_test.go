package server

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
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
