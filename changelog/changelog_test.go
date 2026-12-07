package changelog

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// Every file is in its form (Parse), and its name a version.
func TestFiles(t *testing.T) {
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("no changelog")
	}
}

// What Parse holds a file to.
func TestForm(t *testing.T) {
	good := "## zh\n\n- 新增 一样东西\n- 修复 一处错\n\n## en\n\n- Added A thing\n- Fixed A bug\n"
	r, err := Parse("0.2.118", good)
	if err != nil || len(r.Zh) != 2 || r.En[1].Kind != "fixed" {
		t.Fatalf("%+v %v", r, err)
	}
	if r.Zh[0].Kind != "added" || r.Zh[0].Text != "一样东西" || r.En[1].Text != "A bug" {
		t.Fatalf("%+v", r)
	}
	bad := map[string]string{
		"no en":            "## zh\n- 新增 一样东西\n",
		"no kind":          "## zh\n- 一样东西\n## en\n- Added A thing\n",
		"full stop":        "## zh\n- 新增 一样东西。\n## en\n- Added A thing\n",
		"full stop en":     "## zh\n- 新增 一样东西\n## en\n- Added A thing.\n",
		"long zh":          "## zh\n- 新增 " + strings.Repeat("字", MaxZh+1) + "\n## en\n- Added A thing\n",
		"long en":          "## zh\n- 新增 一样东西\n## en\n- Added " + strings.Repeat("a", MaxEn+1) + "\n",
		"counts differ":    "## zh\n- 新增 一\n- 新增 二\n## en\n- Added One\n",
		"kinds differ":     "## zh\n- 新增 一\n## en\n- Fixed One\n",
		"too many":         "## zh\n" + strings.Repeat("- 新增 一\n", MaxEntries+1) + "## en\n" + strings.Repeat("- Added One\n", MaxEntries+1),
		"other line":       "## zh\n- 新增 一\nmore\n## en\n- Added One\n",
		"part twice":       "## zh\n- 新增 一\n## zh\n- 新增 一\n## en\n- Added One\n",
		"english kind, zh": "## zh\n- Added 一\n## en\n- Added One\n",
	}
	for why, text := range bad {
		if _, err := Parse("0.2.118", text); err == nil {
			t.Errorf("%s: taken", why)
		}
	}
	if _, err := Parse("next", good); err == nil {
		t.Error("a name that is no version: taken")
	}
}

// The version to be released has its changelog (kumo, 2026-12-07): in release.yml (a tag pushed,
// GITHUB_REF_TYPE=tag) that tag's; under scripts/preflight.sh (IRIDIUM_RELEASE=next) the tag at
// HEAD's, or with none there one after the latest tag; IRIDIUM_RELEASE=<version> that one. Day to
// day (none of these) only the form is held to.
func TestReleaseHasOne(t *testing.T) {
	want := os.Getenv("IRIDIUM_RELEASE")
	if want == "" && os.Getenv("GITHUB_REF_TYPE") == "tag" {
		want = os.Getenv("GITHUB_REF_NAME")
	}
	if want == "" {
		t.Skip("not a release")
	}
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	for _, r := range all {
		have = append(have, r.Version)
	}
	if want != "next" {
		if !slices.Contains(have, strings.TrimPrefix(want, "v")) {
			t.Fatalf("no changelog/%s.md for the release (docs/changelog.md)", strings.TrimPrefix(want, "v"))
		}
		return
	}
	git := func(args ...string) string {
		out, err := exec.Command("git", args...).Output()
		if err != nil {
			t.Fatalf("git %s: %v", strings.Join(args, " "), err)
		}
		return strings.TrimSpace(string(out))
	}
	for _, tag := range strings.Fields(git("tag", "--points-at", "HEAD", "v*")) {
		if !slices.Contains(have, strings.TrimPrefix(tag, "v")) {
			t.Fatalf("HEAD is %s: no changelog/%s.md (docs/changelog.md)", tag, strings.TrimPrefix(tag, "v"))
		}
		return
	}
	last := git("describe", "--tags", "--abbrev=0", "--match", "v*")
	if Compare(have[0], last) <= 0 {
		t.Fatalf("the latest changelog is %s, the latest release %s: write changelog/%s.md for the next (docs/changelog.md)", have[0], last, Next(last))
	}
}
