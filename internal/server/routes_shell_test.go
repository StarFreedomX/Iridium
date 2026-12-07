package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// The old way to a command line at a computer (POST /v1/internal/computers/{id}/shell, run to its
// end outside a terminal) is gone (kumo, 2026-12-07): 410 gone, pointing at ir sh; its alias
// machines/{id}/… is not there at all.
func TestMachineShellGone(t *testing.T) {
	t.Parallel()
	l := start(t)
	for _, as := range []string{"socket", "agent-in:s1"} {
		var raw string
		if code := l.do(as, "POST", "/v1/internal/computers/host/shell", api.ShellRun{Line: "id"}, &raw); code != http.StatusGone || !strings.Contains(raw, `"gone"`) || !strings.Contains(raw, "use ir sh") {
			t.Fatalf("as %s: %d %s", as, code, raw)
		}
	}
	if code := l.do("socket", "POST", "/v1/internal/machines/host/shell", api.ShellRun{Line: "id"}, nil); code != http.StatusNotFound {
		t.Fatalf("the machines/ alias: %d", code)
	}
}
