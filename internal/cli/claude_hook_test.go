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
	code := runClaudeHook(strings.NewReader(`{"tool_name":"Read","tool_input":{"file_path":"`+virt+`","limit":50}}`), &out, &errBuf, fake)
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
	runClaudeHook(strings.NewReader(`{"tool_name":"Write","tool_input":{"file_path":"`+virt+`","content":"x"}}`), &out, &errBuf, fake)
	if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), "mcp__ir__write") || len(gotReqs) != 1 {
		t.Fatalf("write: out=%s reqs=%+v", out.String(), gotReqs)
	}

	// 3. Local paths pass through with zero _file calls.
	before := len(gotReqs)
	out.Reset()
	runClaudeHook(strings.NewReader(`{"tool_name":"Read","tool_input":{"file_path":"/etc/hosts"}}`), &out, &errBuf, fake)
	if out.Len() != 0 || len(gotReqs) != before {
		t.Fatalf("local path should pass through: out=%q reqs=%d", out.String(), len(gotReqs)-before)
	}

	// 4. PreToolUse conflict/error returns permissionDecision=deny.
	out.Reset()
	runClaudeHook(strings.NewReader(`{"tool_name":"Read","tool_input":{"file_path":"`+virt+`"}}`), &out, &errBuf, func(passthrough.Request) (passthrough.Result, error) {
		return passthrough.Result{}, passthrough.ErrChanged
	})
	if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), passthrough.ErrChanged.Error()) {
		t.Fatalf("expected deny on conflict: %s", out.String())
	}

	// 5. Grep/Glob/Bash with /@ir/... denied; git commit / ir api prose allowed.
	for _, payload := range []string{
		`{"tool_name":"Grep","tool_input":{"pattern":"foo","path":"` + virt + `"}}`,
		`{"tool_name":"Glob","tool_input":{"pattern":"*.go","path":"` + virt + `"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"cat ` + virt + `"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"rg foo \"` + virt + `\""}}`,
	} {
		out.Reset()
		runClaudeHook(strings.NewReader(payload), &out, &errBuf, fake)
		if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), passthrough.Unsupported) {
			t.Fatalf("expected deny for %s, got %s", payload, out.String())
		}
	}
	for _, cmd := range []string{
		`git commit -m "support /@ir/<place> passthrough"`,
		`ir api message.create channel_id=c1 content="see ` + virt + `"`,
		`echo "docs say /@ir/... only"`,
	} {
		if BashUsesVirtualPath(cmd) {
			t.Fatalf("false positive for Bash command: %s", cmd)
		}
	}
}
