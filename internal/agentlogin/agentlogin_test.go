package agentlogin

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

func write(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	// Written a moment later than before: a stamp that moves with each write.
	later := time.Now().Add(time.Duration(len(b)) * time.Millisecond)
	_ = os.Chtimes(path, later, later)
}

func idToken(plan, user string) string {
	claims, _ := json.Marshal(map[string]any{"https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": plan, "chatgpt_user_id": user}})
	return "h." + base64.RawURLEncoding.EncodeToString(claims) + ".s"
}

// A token written anew is the same login; another account, another plan, an API key put in, its
// settings changed are not. What a mark says is none of what was read.
func TestMarkFollowsTheLoginNotItsTokens(t *testing.T) {
	home := t.TempDir()
	m := NewMarker([]byte("key"), Where{Home: home})
	codex := filepath.Join(home, ".codex", "auth.json")
	auth := func(access, plan, account, key string) map[string]any {
		return map[string]any{"auth_mode": "chatgpt", "OPENAI_API_KEY": key, "tokens": map[string]any{
			"access_token": access, "refresh_token": "r-" + access, "account_id": account, "id_token": idToken(plan, "user-"+account)}}
	}
	write(t, codex, auth("a1", "free", "acct-1", ""))
	free := m.Mark(api.AgentCodex)

	write(t, codex, auth("a2-refreshed", "free", "acct-1", ""))
	if got := m.Mark(api.AgentCodex); got != free {
		t.Error("a token written anew changed the mark")
	}
	write(t, codex, auth("a3", "plus", "acct-1", ""))
	plus := m.Mark(api.AgentCodex)
	if plus == free {
		t.Error("the plan changed, the mark did not")
	}
	write(t, codex, auth("a4", "plus", "acct-2", ""))
	if m.Mark(api.AgentCodex) == plus {
		t.Error("another account, the same mark")
	}
	write(t, codex, auth("a4", "plus", "acct-2", "sk-secret-key"))
	keyed := m.Mark(api.AgentCodex)
	if strings.Contains(keyed, "sk-secret") || strings.Contains(keyed, "acct") {
		t.Errorf("the mark says what was read: %s", keyed)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(`model_provider = "x"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if m.Mark(api.AgentCodex) == keyed {
		t.Error("its settings changed, the mark did not")
	}

	// Claude: the account in .claude.json, written all the time with other things.
	state := filepath.Join(home, ".claude.json")
	claude := func(account, plan string, startups int) map[string]any {
		return map[string]any{"numStartups": startups, "oauthAccount": map[string]any{"accountUuid": account, "organizationUuid": "org", "planDisplayName": plan}}
	}
	write(t, state, claude("u1", "Pro", 1))
	pro := m.Mark(api.AgentClaude)
	write(t, state, claude("u1", "Pro", 2))
	if m.Mark(api.AgentClaude) != pro {
		t.Error("Claude's state written with the account the same changed the mark")
	}
	write(t, state, claude("u2", "Max", 3))
	if m.Mark(api.AgentClaude) == pro {
		t.Error("Claude logged in to another account, the same mark")
	}

	// Claude's settings.json: written at each /model, effort, theme; its endpoint, key helper,
	// login method are another login.
	settings := filepath.Join(home, ".claude", "settings.json")
	write(t, settings, map[string]any{"model": "opus", "env": map[string]any{"ANTHROPIC_BASE_URL": "https://a", "DISABLE_TELEMETRY": "1"}})
	pro = m.Mark(api.AgentClaude)
	write(t, settings, map[string]any{"model": "haiku", "effortLevel": "high", "theme": "dark", "env": map[string]any{"ANTHROPIC_BASE_URL": "https://a", "DISABLE_TELEMETRY": "0"}})
	if m.Mark(api.AgentClaude) != pro {
		t.Error("a model, an effort, a theme picked in Claude changed the mark")
	}
	for _, s := range []map[string]any{
		{"model": "haiku", "env": map[string]any{"ANTHROPIC_BASE_URL": "https://b"}},
		{"model": "haiku", "env": map[string]any{"ANTHROPIC_BASE_URL": "https://b", "ANTHROPIC_AUTH_TOKEN": "k"}},
		{"model": "haiku", "env": map[string]any{"ANTHROPIC_BASE_URL": "https://b", "ANTHROPIC_AUTH_TOKEN": "k"}, "apiKeyHelper": "get-key"},
		{"model": "haiku", "env": map[string]any{"ANTHROPIC_BASE_URL": "https://b", "ANTHROPIC_AUTH_TOKEN": "k"}, "apiKeyHelper": "get-key", "forceLoginMethod": "console"},
	} {
		write(t, settings, s)
		if got := m.Mark(api.AgentClaude); got == pro {
			t.Errorf("Claude's settings pointed elsewhere (%v), the same mark", s)
		} else {
			pro = got
		}
	}

	// agy: its token written every hour or so.
	token := filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token")
	write(t, token, map[string]any{"auth_method": "oauth", "id_token_email": "a@x", "token": "t1"})
	agy := m.Mark(api.AgentAgy)
	write(t, token, map[string]any{"auth_method": "oauth", "id_token_email": "a@x", "token": "t2-refreshed"})
	if m.Mark(api.AgentAgy) != agy {
		t.Error("agy's token written anew changed the mark")
	}
	write(t, token, map[string]any{"auth_method": "oauth", "id_token_email": "b@x", "token": "t3"})
	if m.Mark(api.AgentAgy) == agy {
		t.Error("agy logged in as another, the same mark")
	}

	// pi: its auth.json written anew at each OAuth refresh (pi's AuthStorage.modify), its
	// settings.json at each model picked; neither is another login.
	piAuth := filepath.Join(home, ".pi", "agent", "auth.json")
	oauth := func(access string, expires int, account string) map[string]any {
		return map[string]any{"type": "oauth", "access": access, "refresh": "r-" + access, "expires": expires, "accountId": account}
	}
	write(t, piAuth, map[string]any{"openai-codex": oauth("p1", 1, "acct-1")})
	pi := m.Mark(api.AgentPi)
	write(t, piAuth, map[string]any{"openai-codex": oauth("p2-refreshed", 2, "acct-1")})
	if m.Mark(api.AgentPi) != pi {
		t.Error("pi's token written anew changed the mark")
	}
	write(t, filepath.Join(home, ".pi", "agent", "settings.json"), map[string]any{"defaultModel": "x", "defaultThinkingLevel": "low"})
	if m.Mark(api.AgentPi) != pi {
		t.Error("a model picked in pi changed the mark")
	}
	write(t, piAuth, map[string]any{"openai-codex": oauth("p3", 3, "acct-2")})
	if m.Mark(api.AgentPi) == pi {
		t.Error("pi logged in to another account, the same mark")
	}
	pi = m.Mark(api.AgentPi)
	write(t, piAuth, map[string]any{"openai-codex": oauth("p3", 3, "acct-2"), "deepseek": map[string]any{"type": "api_key", "key": "sk-x"}})
	if m.Mark(api.AgentPi) == pi {
		t.Error("an API key put in pi, the same mark")
	}
	pi = m.Mark(api.AgentPi)
	write(t, filepath.Join(home, ".pi", "agent", "models.json"), map[string]any{"providers": 1})
	if m.Mark(api.AgentPi) == pi {
		t.Error("pi's models.json written, the same mark")
	}

	// dsh: by when its files were written.
	dsh := m.Mark(api.AgentDsh)
	write(t, filepath.Join(home, ".dsh", "profiles", "work.yml"), map[string]any{"model": "x"})
	if m.Mark(api.AgentDsh) == dsh {
		t.Error("a dsh profile added, the same mark")
	}

	// Another Iridium's key, another mark: one cannot be matched against a guess elsewhere.
	if NewMarker([]byte("other"), Where{Home: home}).Mark(api.AgentAgy) == m.Mark(api.AgentAgy) {
		t.Error("the mark is not keyed")
	}
}

// An account mark is the account's alone: its other settings changed, the same; another login,
// another; no account file, or a kind whose account is not read, none.
func TestAccountIsTheLoginAlone(t *testing.T) {
	home := t.TempDir()
	m := NewMarker([]byte("key"), Where{Home: home})
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if got := m.Account(api.AgentAgy); got != "" {
		t.Errorf("no login file: %q", got)
	}
	write(t, filepath.Join(dir, "antigravity-oauth-token"), map[string]any{"id_token_email": "a@example.com", "token": map[string]any{"access_token": "t1"}})
	a := m.Account(api.AgentAgy)
	mark := m.Mark(api.AgentAgy)
	if a == "" || a == mark {
		t.Fatalf("account %q, mark %q", a, mark)
	}
	write(t, filepath.Join(dir, "settings.json"), map[string]any{"model": "other"})
	if m.Account(api.AgentAgy) != a || m.Mark(api.AgentAgy) == mark {
		t.Error("settings changed: the account mark moved, or the login mark did not")
	}
	write(t, filepath.Join(dir, "antigravity-oauth-token"), map[string]any{"id_token_email": "b@example.com", "token": map[string]any{"access_token": "t2"}})
	if m.Account(api.AgentAgy) == a {
		t.Error("another login, the same account mark")
	}
	if strings.Contains(m.Account(api.AgentAgy), "example") {
		t.Error("the mark says what was read")
	}
	if got := m.Account(api.AgentDsh); got != "" {
		t.Errorf("dsh: %q", got)
	}
}
