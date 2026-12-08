// Command tool is scripts/changelog.sh: the releasing agent's help with changelog/<version>.md
// (docs/changelog.md). Run from the repository's root.
//
//	draft [version]   what to write for the release: its version, the rules, a template and the
//	                  commits since the release before (the file itself is not written)
//	check [version]   every file held to its form (changelog.Parse, as the tests do), and the
//	                  release's file there; exit 1 with each fault told
//
// The version is the one a release from HEAD is (changelog.Upcoming: HEAD's tag, else the next
// patch), unless given, or IRIDIUM_RELEASE names one.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/changelog"
	"github.com/kumoSleeping/iridium/internal/api"
)

const dir = "changelog"

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 || os.Args[1] != "draft" && os.Args[1] != "check" {
		fmt.Fprintln(os.Stderr, "usage: scripts/changelog.sh draft|check [version]")
		os.Exit(2)
	}
	version := ""
	if len(os.Args) == 3 {
		version = os.Args[2]
	} else if v := os.Getenv("IRIDIUM_RELEASE"); v != "" && v != "next" {
		version = v
	}
	if version != "" && !changelog.Valid(version) {
		fail("%q is no version (0.2.119)", version)
	}
	version = strings.TrimPrefix(version, "v")
	have := versions()
	// Every tag, not only those under HEAD: a patch may be released from another branch.
	tags := git("tag", "--list", "v*")
	if version == "" {
		version = changelog.Upcoming(git("tag", "--points-at", "HEAD", "v*"), tags, have)
		if version == "" {
			fail("no tag v*: name the version (scripts/changelog.sh %s 0.1.0)", os.Args[1])
		}
	}
	prev := changelog.Previous(tags, version)
	if os.Args[1] == "draft" {
		draft(version, prev, have)
		return
	}
	if !check(version, prev, have) {
		os.Exit(1)
	}
}

// draft prints what the agent needs to write version's file.
func draft(version, prev string, have []string) {
	file := filepath.Join(dir, version+".md")
	since := "the start"
	var commits []string
	if prev != "" {
		since = prev
		commits = git("log", "--no-merges", "--reverse", "--format=%h %s", prev+"..HEAD")
	}
	fmt.Printf("Release %s: write %s (after %s, %d commits).\n\n", version, file, since, len(commits))
	if slices.Contains(have, version) {
		fmt.Printf("%s is there already: edit it (a failed release moved to a later commit keeps its version and its file).\n\n", file)
	}
	fmt.Printf(`What a user of %s sees changed, not one entry a commit; changes that cancel out
within the release are not told. The form (docs/changelog.md; the tests refuse anything else):
- only the lines "## zh", "## en" and entries "- <kind> <text>", no comments or other lines
- kinds: 新增 改进 修复 移除 in zh, Added Changed Fixed Removed in en
- text after the kind: zh at most %d characters, en at most %d, no full stop
- the same count in both parts, the same change (and kind) in the same place; 1 to %d entries
- each kind's entries together, in the order 新增 改进 修复 移除 (Added Changed Fixed Removed)
- written register as the UI (AGENTS.md, UI copy): a feature or a state, short, never chatty
- only internal changes: one entry, "- 改进 内部修复与维护" / "- Changed Internal fixes and upkeep"
Then: scripts/changelog.sh check

## zh

- 新增 …

## en

- Added …

`, strings.TrimPrefix(since, "v"), changelog.MaxZh, changelog.MaxEn, changelog.MaxEntries)
	if len(commits) == 0 {
		return
	}
	fmt.Printf("Commits since %s, oldest first (git log %s..HEAD for their bodies):\n", prev, prev)
	for _, c := range commits {
		if utf8.RuneCountInString(c) > 200 {
			c = string([]rune(c)[:200]) + "…"
		}
		fmt.Println("  " + c)
	}
}

// check holds every file to its form and the release to having one; false when anything fails.
func check(version, prev string, have []string) bool {
	ok := true
	var release *api.Release
	for _, v := range have {
		file := filepath.Join(dir, v+".md")
		b, err := os.ReadFile(file)
		if err != nil {
			fail("%v", err)
		}
		r, err := changelog.Parse(v, string(b))
		if err != nil {
			ok = false
			fmt.Printf("%s:\n", file)
			for _, line := range strings.Split(err.Error(), "\n") {
				fmt.Printf("  %s\n", line)
			}
			continue
		}
		if v == version {
			release = &r
		}
	}
	file := filepath.Join(dir, version+".md")
	switch {
	case !slices.Contains(have, version):
		ok = false
		after := ""
		if prev != "" {
			after = " after " + prev
		}
		fmt.Printf("no %s for the release%s: scripts/changelog.sh draft, write it, check again\n", file, after)
	case release != nil:
		fmt.Printf("%s: %d entries, in form\n", file, len(release.Zh))
		for i, e := range release.Zh {
			fmt.Printf("  %s %s | %s\n", kindWord(e.Kind), e.Text, release.En[i].Text)
		}
	}
	if !ok {
		fmt.Println("changelog: not ready (the form: docs/changelog.md, or scripts/changelog.sh draft)")
	}
	return ok
}

// kindWord is kind's word in zh (新增).
func kindWord(kind string) string {
	for _, k := range changelog.Kinds {
		if k.Kind == kind {
			return k.Zh
		}
	}
	return kind
}

// versions are the files' versions (changelog/*.md).
func versions() []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		fail("%v (run from the repository's root: scripts/changelog.sh)", err)
	}
	var out []string
	for _, e := range ents {
		if v, ok := strings.CutSuffix(e.Name(), ".md"); ok {
			out = append(out, v)
		}
	}
	return out
}

func git(args ...string) []string {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		fail("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == '\n' })
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "changelog: "+format+"\n", a...)
	os.Exit(1)
}
