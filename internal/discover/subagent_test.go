package discover

import (
	"os"
	"path/filepath"
	"testing"
)

// A subagent its parent starts while Iridium watches is listed at once, though Claude makes
// <id>/subagents/ in one go, and goes in its parent's workspace wherever it works.
func TestSubagentWatchedIntoItsParentsWorkspace(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if err := r.x.Start(); err != nil {
		t.Fatal(err)
	}
	defer r.x.Close()
	wait := r.wait
	ws, err := r.x.CreateWorkspace("/w/c", "")
	if err != nil {
		t.Fatal(err)
	}
	r.grow(idC)
	wait("C in its workspace", func() bool { a, _ := r.assignment(idC); return a.Workspace == ws.ID })

	sub := filepath.Join(r.home, ".claude", "projects", "-w-c", idC, "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"parentUuid":null,"isSidechain":true,"type":"user","message":{"role":"user","content":"count the files"},"cwd":"/elsewhere","sessionId":"` + idC + `","agentId":"a1"}` + "\n"
	// Claude's meta beside it: the call that started it, for the page to put it under that step.
	if err := os.WriteFile(filepath.Join(sub, "agent-a1.meta.json"), []byte(`{"description":"count the files","toolUseId":"toolu_1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "agent-a1.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	wait("the subagent listed", func() bool {
		s := r.sessions()["agent-a1"]
		return s.Subagent && s.Parent == idC && s.Title == "count the files" && s.Call == "toolu_1"
	})
	wait("it in C's workspace", func() bool { a, _ := r.assignment("agent-a1"); return a.Workspace == ws.ID })
}
