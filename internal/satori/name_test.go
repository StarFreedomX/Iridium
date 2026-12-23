package satori

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A model that is its harness's own maker's goes by its name alone, by whatever provider it comes;
// any other keeps the harness before it (kumo, 2026-12-03; #194).
func TestSessionName(t *testing.T) {
	for _, c := range []struct {
		agent                      api.Agent
		model, name, effort, wants string
	}{
		{api.AgentDsh, "deepseek-official/deepseek-flash", "DeepSeek-V4.1-Flash", "high", "DeepSeek-V4.1-Flash High"},
		{api.AgentDsh, "mistral/deepseek-v4-1-flash-1017", "DeepSeek V4.1 Flash", "", "DeepSeek V4.1 Flash"},
		{api.AgentDsh, "deepseek-flash", "", "", "deepseek-flash"},
		{api.AgentDsh, "local/qwen-3", "Qwen 3", "", "DeepSeek Harness Qwen 3"},
		{api.AgentDsh, "", "", "", "DeepSeek Harness"},
		{api.AgentClaude, "claude-opus-5-5", "Opus 5.5", "high", "Opus 5.5 High"},
		{api.AgentClaude, "deepseek-flash", "", "", "Claude deepseek-flash"},
		{api.AgentCodex, "gpt-5.5-codex", "", "", "Codex gpt-5.5-codex"},
		{api.AgentPi, "opencode-go/deepseek-flash", "", "", "pi opencode-go/deepseek-flash"},
		{api.AgentAgy, "gemini-3", "Gemini 3", "", "Gemini 3"},
	} {
		st := api.SessionState{Session: api.Session{Agent: c.agent}, Model: c.model, Effort: c.effort}
		if c.name != "" {
			st.Models = []api.Model{{Value: c.model, Name: c.name}}
		}
		if got := SessionName(st); got != c.wants {
			t.Errorf("%s on %q: %q, want %q", c.agent, c.model, got, c.wants)
		}
	}
}
