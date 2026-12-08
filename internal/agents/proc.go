package agents

import (
	"path"
	"regexp"
	"strings"
)

// Proc is how discovery knows a process of an agent on this computer, and the sessions it runs
// (internal/discover).
type Proc struct {
	// Programs are the names its process goes by: its program's, the first word of its title (pi
	// sets "pi", Claude's background hosts "claude bg-…"), a script's under node, bun or deno.
	Programs []string
	// ExeIn is a part of its program's path that is its alone ("/claude/versions/"); "" none.
	ExeIn string
	// Open is the session a file it has open is of, by the file's path below where it keeps its
	// sessions ("/" between its parts); "" if none. nil: what it has open says nothing.
	Open func(rel string) string
	// Flags name its session on its command line ("--resume id" or "--resume=id"), when what it
	// has open does not.
	Flags []string
	// After: its session is the word after this one ("codex resume <id>"), when nothing above says.
	After string
	// Newest: when nothing above says, its session is its folder's newest, written since it
	// started (pi opens its file only to write a line).
	Newest bool
}

var uuid = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

// codexOpen: Codex's rollout-<time>-<thread>.jsonl, in its dated folders.
func codexOpen(rel string) string {
	if base := path.Base(rel); strings.HasPrefix(base, "rollout-") {
		return uuid.FindString(base)
	}
	return ""
}

// dshOpen: dsh's <project>/<id>/<transcript>.
func dshOpen(rel string) string {
	if parts := strings.Split(rel, "/"); len(parts) == 3 {
		return parts[1]
	}
	return ""
}

// piOpen: pi's <folder>/<time>_<id>.jsonl.
func piOpen(rel string) string {
	if !strings.HasSuffix(rel, ".jsonl") {
		return ""
	}
	_, id, _ := strings.Cut(strings.TrimSuffix(path.Base(rel), ".jsonl"), "_")
	return id
}

// agyOpen: agy's conversation store <id>.db, one per conversation (`agy acp` may serve several).
func agyOpen(rel string) string {
	if strings.HasSuffix(rel, ".db") && !strings.Contains(rel, "/") {
		return strings.TrimSuffix(rel, ".db")
	}
	return ""
}

// Program is the agent a process runs, by the names it goes by (Proc.Programs, in names' order)
// or its program's path (exe); "" if none.
func Program(names []string, exe string) Info {
	for _, n := range names {
		for _, i := range all {
			for _, p := range i.Proc.Programs {
				if n == p {
					return i
				}
			}
		}
	}
	for _, i := range all {
		if i.Proc.ExeIn != "" && strings.Contains(exe, i.Proc.ExeIn) {
			return i
		}
	}
	return Info{}
}
