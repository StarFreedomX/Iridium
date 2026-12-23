package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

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
	case "Bash":
		if cmd, _ := in.ToolInput["command"].(string); BashUsesVirtualPath(cmd) {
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

// BashUsesVirtualPath reports whether a shell command passes a valid /@ir/<place>/<path> virtual
// path as an argument or redirection to a non-ir command, without flagging prose or ir CLI calls.
func BashUsesVirtualPath(cmd string) bool {
	if !strings.Contains(cmd, passthrough.Prefix) {
		return false
	}
	for _, seg := range splitShellSegments(cmd) {
		words := splitShellWords(seg)
		if len(words) == 0 {
			continue
		}
		i := 0
		for i < len(words) && isEnvAssign(words[i]) {
			if _, val, ok := strings.Cut(words[i], "="); ok && isVirtualToken(val) {
				return true
			}
			i++
		}
		if i >= len(words) {
			continue
		}
		prog := strings.TrimSuffix(strings.ToLower(filepath.Base(words[i])), ".exe")
		if prog == "ir" || prog == "iridium" {
			continue
		}
		for _, w := range words[i:] {
			if isVirtualToken(w) {
				return true
			}
			if _, rhs, ok := strings.Cut(w, "="); ok && isVirtualToken(rhs) {
				return true
			}
			trimmed := strings.TrimLeft(w, "<>")
			if trimmed != w && isVirtualToken(trimmed) {
				return true
			}
		}
	}
	return false
}

func isVirtualToken(tok string) bool {
	if !passthrough.IsVirtual(tok) {
		return false
	}
	_, err := passthrough.Place(tok)
	return err == nil
}

func isEnvAssign(w string) bool {
	k, _, ok := strings.Cut(w, "=")
	if !ok || k == "" {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || (i > 0 && c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func splitShellSegments(s string) []string {
	var segs []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' && i+1 < len(s) {
				cur.WriteByte(c)
				i++
				cur.WriteByte(s[i])
				continue
			}
			if c == quote {
				quote = 0
			}
			cur.WriteByte(c)
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == '\\' && i+1 < len(s) {
			cur.WriteByte(c)
			i++
			cur.WriteByte(s[i])
			continue
		}
		if c == ';' || c == '|' || c == '&' || c == '\n' {
			segs = append(segs, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		segs = append(segs, cur.String())
	}
	return segs
}

func splitShellWords(s string) []string {
	var words []string
	var cur strings.Builder
	var quote byte
	inWord := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				continue
			}
			if c == quote {
				quote = 0
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			inWord = true
		case '\\':
			if i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				inWord = true
			}
		case ' ', '\t', '\r':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}
