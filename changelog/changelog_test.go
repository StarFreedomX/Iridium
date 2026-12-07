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
// GITHUB_REF_TYPE=tag) that tag's; under scripts/preflight.sh (IRIDIUM_RELEASE=next) Upcoming's
// (the tag at HEAD's, or with none there one after the latest tag); IRIDIUM_RELEASE=<version> that
// one. Day to day (none of these) only the form is held to.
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
	if want == "next" {
		git := func(args ...string) []string {
			out, err := exec.Command("git", args...).Output()
			if err != nil {
				t.Fatalf("git %s: %v", strings.Join(args, " "), err)
			}
			return strings.Fields(string(out))
		}
		want = Upcoming(git("tag", "--points-at", "HEAD", "v*"), git("tag", "--merged", "HEAD", "v*"), have)
		if want == "" {
			t.Skip("no tag v* under HEAD")
		}
	}
	want = strings.TrimPrefix(want, "v")
	if !slices.Contains(have, want) {
		t.Fatalf("no changelog/%s.md for the release: scripts/changelog.sh draft, then check (docs/changelog.md)", want)
	}
}

// Every fault at once, each by its line.
func TestFaults(t *testing.T) {
	_, err := Parse("0.2.119", "## zh\n- 新增 一。\n- 增 二\n# note\n## en\n- Added One\n- Added Two\n")
	if err == nil {
		t.Fatal("taken")
	}
	for _, want := range []string{"line 2:", "line 3:", "line 4:"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q not told: %v", want, err)
		}
	}
	_, err = Parse("0.2.119", "## zh\n- 新增 一\n- 修复 二\n## en\n- Changed One\n- Removed Two\n")
	if err == nil || !strings.Contains(err.Error(), "entry 1:") || !strings.Contains(err.Error(), "entry 2:") {
		t.Errorf("both kinds' faults: %v", err)
	}
}

// A kind's entries together, 新增 改进 修复 移除 in turn (kumo, 2026-12-08).
func TestKindOrder(t *testing.T) {
	ok := "## zh\n- 新增 一\n- 新增 二\n- 修复 三\n- 移除 四\n## en\n- Added One\n- Added Two\n- Fixed Three\n- Removed Four\n"
	if _, err := Parse("0.2.119", ok); err != nil {
		t.Fatal(err)
	}
	_, err := Parse("0.2.119", "## zh\n- 新增 一\n- 修复 二\n- 改进 三\n## en\n- Added One\n- Fixed Two\n- Changed Three\n")
	if err == nil {
		t.Fatal("改进 after 修复: taken")
	}
	for _, want := range []string{"line 4: 改进 after 修复", "line 8: Changed after Fixed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q not told: %v", want, err)
		}
	}
	if _, err := Parse("0.2.119", "## zh\n- 新增 一\n- 修复 二\n- 新增 三\n## en\n- Added One\n- Fixed Two\n- Added Three\n"); err == nil {
		t.Error("新增 apart: taken")
	}
}

// Which version a release from HEAD is, and the one before.
func TestUpcoming(t *testing.T) {
	merged := []string{"v0.2.9", "v0.2.117", "v0.2.118", "v0.3.0-rc.1"}
	for _, c := range []struct {
		atHead, have []string
		want         string
	}{
		{nil, []string{"0.2.118"}, "0.2.119"},                     // the next patch
		{nil, []string{"0.2.118", "0.2.119"}, "0.2.119"},          // its file written
		{nil, []string{"0.2.118", "0.3.0"}, "0.3.0"},              // a minor version, by hand
		{[]string{"v0.2.118"}, []string{"0.2.118"}, "0.2.118"},    // tagged: a failed release's tag moved here
		{[]string{"v0.3.0-rc.1"}, []string{"0.2.118"}, "0.2.119"}, // a tag that is no version
	} {
		if got := Upcoming(c.atHead, merged, c.have); got != c.want {
			t.Errorf("%v %v: %s, want %s", c.atHead, c.have, got, c.want)
		}
	}
	if got := Upcoming(nil, nil, []string{"0.2.118"}); got != "" {
		t.Errorf("no tags: %s", got)
	}
	if got := Previous(merged, "0.2.118"); got != "v0.2.117" {
		t.Errorf("before 0.2.118: %s", got)
	}
	if got := Previous(merged, "0.2.119"); got != "v0.2.118" {
		t.Errorf("before 0.2.119: %s", got)
	}
}
