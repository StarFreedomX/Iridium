// Package version is the binary's version, set at build time:
//
//	go build -ldflags "-X github.com/kumoSleeping/iridium/internal/version.Version=1.2.3" ./cmd/iridium
package version

import "strings"

// Version is "dev" for a build that did not set it.
var Version = "dev"

// Release reports whether this is a tagged release (v1.2.3, as release.yml stamps it), not a build
// from source ("dev", or scripts/version.sh's v1.2.4-dev.3+g1db5968).
func Release() bool { return IsRelease(Version) }

// IsRelease reports whether v is a bare v1.2.3: no pre-release, no build.
func IsRelease(v string) bool {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return false
		}
	}
	return true
}

// Tagged reports whether this binary is a published one: a release or a beta (IsTagged).
func Tagged() bool { return IsTagged(Version) }

// IsTagged reports whether v is a version release.yml publishes: a release (v1.2.3) or a beta.
func IsTagged(v string) bool { return IsRelease(v) || IsBeta(v) }

// IsBeta reports whether v is a beta: built from main on each push and published as a GitHub
// prerelease, the next patch and the commit, v0.2.123-beta+g1a2b3c4 (kumo, 2026-12-09).
func IsBeta(v string) bool {
	core, rest, ok := strings.Cut(v, "-beta+g")
	return ok && IsRelease(core) && len(rest) >= 7 && len(rest) <= 40 && strings.Trim(rest, "0123456789abcdef") == ""
}

// Commit is the commit in v's build metadata (v0.2.123-beta+g1a2b3c4, v0.2.123-dev.3+g1a2b3c4.dirty:
// 1a2b3c4), "" for none.
func Commit(v string) string {
	_, meta, ok := strings.Cut(v, "+")
	if !ok {
		return ""
	}
	for _, f := range strings.Split(meta, ".") {
		if h, ok := strings.CutPrefix(f, "g"); ok && len(h) >= 7 && strings.Trim(h, "0123456789abcdef") == "" {
			return h
		}
	}
	return ""
}

// SameCommit says whether two commits (short or not) are the same: one begins the other.
func SameCommit(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// Short is v as people read it: no build metadata (+g1a2b3c.dirty) and no count of commits past
// the tag (kumo, 2026-11-22: no rubbish after the number). v0.2.48-dev.43+gd7491c4.dirty is
// v0.2.48-dev; v0.2.48 is itself.
func Short(v string) string {
	v, _, _ = strings.Cut(v, "+")
	if base, pre, ok := strings.Cut(v, "-"); ok {
		pre, _, _ = strings.Cut(pre, ".")
		return base + "-" + pre
	}
	return v
}
