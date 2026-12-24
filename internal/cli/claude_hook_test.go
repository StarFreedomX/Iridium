package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func TestClaudeHook(t *testing.T) {
	t.Parallel()
	virt := "/@ir/host@Kumo-2/home/iridium/a.go"
	shadow := "/tmp/ir-shadow/" + passthrough.Hash([]byte("s1")) + "/" + passthrough.Hash([]byte(virt)) + virt

	var gotReqs []passthrough.Request
	fake := func(req passthrough.Request) (passthrough.Result, error) {
		gotReqs = append(gotReqs, req)
		return passthrough.Result{Shadow: shadow}, nil
	}

	// 1. PreToolUse Read rewrites file_path to shadow without setting permissionDecision.
	var out, errBuf bytes.Buffer
	code := runClaudeHook(strings.NewReader(`{"tool_name":"Read","tool_input":{"file_path":"`+virt+`","limit":50}}`), &out, &errBuf, fake, nil)
	if code != 0 {
		t.Fatalf("pre read exit %d stderr=%s", code, errBuf.String())
	}
	var resp struct {
		HookSpecificOutput struct {
			HookEventName      string         `json:"hookEventName"`
			PermissionDecision string         `json:"permissionDecision"`
			UpdatedInput       map[string]any `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal pre read: %v (%s)", err, out.String())
	}
	if resp.HookSpecificOutput.UpdatedInput["file_path"] != shadow || resp.HookSpecificOutput.PermissionDecision != "" {
		t.Fatalf("unexpected pre read output: %+v", resp)
	}
	if len(gotReqs) != 1 || gotReqs[0].Op != "prepare" || gotReqs[0].Mode != "read" || gotReqs[0].Path != virt {
		t.Fatalf("unexpected reqs: %+v", gotReqs)
	}

	// 2. A Write there is refused, naming ir's tools, and prepares nothing.
	out.Reset()
	runClaudeHook(strings.NewReader(`{"tool_name":"Write","tool_input":{"file_path":"`+virt+`","content":"x"}}`), &out, &errBuf, fake, nil)
	if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), "mcp__ir__write") || len(gotReqs) != 1 {
		t.Fatalf("write: out=%s reqs=%+v", out.String(), gotReqs)
	}

	// 3. Local paths pass through with zero _file calls.
	before := len(gotReqs)
	out.Reset()
	runClaudeHook(strings.NewReader(`{"tool_name":"Read","tool_input":{"file_path":"/etc/hosts"}}`), &out, &errBuf, fake, nil)
	if out.Len() != 0 || len(gotReqs) != before {
		t.Fatalf("local path should pass through: out=%q reqs=%d", out.String(), len(gotReqs)-before)
	}

	// 4. PreToolUse conflict/error returns permissionDecision=deny.
	out.Reset()
	runClaudeHook(strings.NewReader(`{"tool_name":"Read","tool_input":{"file_path":"`+virt+`"}}`), &out, &errBuf, func(passthrough.Request) (passthrough.Result, error) {
		return passthrough.Result{}, passthrough.ErrChanged
	}, nil)
	if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), passthrough.ErrChanged.Error()) {
		t.Fatalf("expected deny on conflict: %s", out.String())
	}

	// 5. Grep/Glob with /@ir/... denied.
	for _, payload := range []string{
		`{"tool_name":"Grep","tool_input":{"pattern":"foo","path":"` + virt + `"}}`,
		`{"tool_name":"Glob","tool_input":{"pattern":"*.go","path":"` + virt + `"}}`,
	} {
		out.Reset()
		runClaudeHook(strings.NewReader(payload), &out, &errBuf, fake, nil)
		if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), passthrough.Unsupported) {
			t.Fatalf("expected deny for %s, got %s", payload, out.String())
		}
	}
}

// A build or a test here is told where its channel's folder is, by what the daemon says; the rest
// asks nothing.
func TestClaudeHookBuilds(t *testing.T) {
	t.Parallel()
	asked := 0
	hook := func(command string) string {
		in, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]string{"command": command}})
		var out, errs bytes.Buffer
		if code := runClaudeHook(bytes.NewReader(in), &out, &errs, nil, func() string { asked++; return "over there" }); code != 0 || errs.Len() != 0 {
			t.Fatalf("%q: exit %d, %s", command, code, errs.String())
		}
		return out.String()
	}
	if out := hook("cd /tmp/x && go test ./..."); out != `{"hookSpecificOutput":{"additionalContext":"over there","hookEventName":"PreToolUse"}}`+"\n" {
		t.Fatalf("a test: %s", out)
	}
	if out := hook("git status"); out != "" || asked != 1 {
		t.Fatalf("no build: %q, asked %d times", out, asked)
	}
	for command, want := range map[string]bool{
		"go build ./...": true,
		"cd a && GOMAXPROCS=4 nice -n 10 go test ./x 2>&1 | tail": true,
		"(time go vet ./...) 2>&1":                                true,
		"for i in 1 2; do timeout 60 go test ./f; done":           true,
		"cat > a.go <<'E'\npackage a\nE\ngo test ./a":             true,
		"cd web; npm run check":                                   true,
		"nice ~/.local/bin/go test ./x | tail":                    true,
		"./gradlew":                                               true,
		"ir sh host@x <<'E'\ngo test ./...\nE":                    false,
		"ssh mac 'cd p && go test ./...'":                         false,
		`echo "x; go test ./..."`:                                 false,
		"go doc testing":                                          false,
		"grep -rn make internal":                                  false,
		"ls node_modules/vitest":                                  false,
	} {
		if got := builds(command); got != want {
			t.Errorf("builds(%q) = %v", command, got)
		}
	}
}
