package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func init() {
	localTools["_claude-hook"] = func([]string) int {
		return runClaudeHook(os.Stdin, os.Stdout, os.Stderr, fileCommand, ranAway)
	}
}

const claudeWrite = "Use ir's edit or write tool (mcp__ir__edit, mcp__ir__write) to change a /@ir/ file."

// ranAway is what the agent is told of a build or a test of its own run on its own computer
// (api.RanAway). An Iridium that does not know the route, or does not answer: nothing.
func ranAway() string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out api.RanAway
	_ = newToolEnv(ctx).do(http.MethodPost, "/v1/internal/self/ran-away", nil, &out)
	return out.Line
}

// runClaudeHook is Claude's PreToolUse hook. away says what a build or a test is told (ranAway).
func runClaudeHook(stdin io.Reader, stdout, stderr io.Writer, call func(passthrough.Request) (passthrough.Result, error), away func() string) int {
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
	case "Bash":
		if command, _ := in.ToolInput["command"].(string); builds(command) {
			// Claude has it with the command's result.
			if line := away(); line != "" {
				writeJSONNoEscape(stdout, map[string]any{
					"hookSpecificOutput": map[string]any{"hookEventName": "PreToolUse", "additionalContext": line},
				})
			}
		}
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
