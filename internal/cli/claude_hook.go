package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func init() {
	localTools["_claude-hook"] = func([]string) int {
		return runClaudeHook(os.Stdin, os.Stdout, os.Stderr, fileCommand)
	}
}

const claudeWrite = "Use ir's edit or write tool (mcp__ir__edit, mcp__ir__write) to change a /@ir/ file."

// runClaudeHook is Claude's PreToolUse hook.
func runClaudeHook(stdin io.Reader, stdout, stderr io.Writer, call func(passthrough.Request) (passthrough.Result, error)) int {
	raw, err := io.ReadAll(io.LimitReader(stdin, 8<<20))
	if err != nil {
		fmt.Fprintf(stderr, "ir _claude-hook: read stdin: %v\n", err)
		return exitError
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return exitDone
	}
	var in struct {
		ToolName  string         `json:"tool_name"`
		ToolInput map[string]any `json:"tool_input"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		fmt.Fprintf(stderr, "ir _claude-hook: parse stdin: %v\n", err)
		return exitError
	}
	switch in.ToolName {
	case "Read":
		p, _ := in.ToolInput["file_path"].(string)
		if !passthrough.IsVirtual(p) {
			break
		}
		res, err := call(passthrough.Request{Op: "prepare", Mode: "read", Path: p})
		if err != nil {
			writeClaudePreDeny(stdout, err.Error())
			break
		}
		in.ToolInput["file_path"] = res.Shadow
		writeJSONNoEscape(stdout, map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName": "PreToolUse",
				"updatedInput":  in.ToolInput,
			},
		})
	case "Write":
		if p, _ := in.ToolInput["file_path"].(string); passthrough.IsVirtual(p) {
			writeClaudePreDeny(stdout, claudeWrite)
		}
	case "Grep", "Glob":
		if p, _ := in.ToolInput["path"].(string); passthrough.IsVirtual(p) {
			writeClaudePreDeny(stdout, passthrough.Unsupported)
		}
	}
	return exitDone
}

func writeJSONNoEscape(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeClaudePreDeny(w io.Writer, reason string) {
	writeJSONNoEscape(w, map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":            "PreToolUse",
			"permissionDecision":       "deny",
			"permissionDecisionReason": reason,
		},
	})
}
