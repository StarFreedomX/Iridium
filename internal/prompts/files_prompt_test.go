package prompts_test

import (
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/prompts"
)

func TestPromptsRenderFilesRule(t *testing.T) {
	agyIR := prompts.Must("ir", assemble.Self{Agent: "agy"})
	if !strings.Contains(agyIR, "brain/scratch") || !strings.Contains(agyIR, "never inside backticks") {
		t.Fatalf("agy ir prompt missing file embed guardrails: %s", agyIR)
	}
	claudeIR := prompts.Must("ir", assemble.Self{Agent: "claude"})
	if strings.Contains(claudeIR, "brain/scratch") || !strings.Contains(claudeIR, "~/.gemini") {
		t.Fatalf("claude ir prompt unexpected: %s", claudeIR)
	}
	upd := prompts.Must("update", map[string]any{"IR": true, "Agent": "agy", "Reason": "compacted"})
	if !strings.Contains(upd, "brain/scratch") || !strings.Contains(upd, "no backticks") {
		t.Fatalf("update prompt missing Files rule: %s", upd)
	}
	failed := assemble.EmbedFailed([]string{"/tmp/x.html (file not found)"})
	if !strings.Contains(failed, "/tmp/x.html (file not found)") {
		t.Fatalf("EmbedFailed unexpected: %s", failed)
	}
}
