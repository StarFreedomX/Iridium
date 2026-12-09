// Package place is how a place (a folder at this node, at a computer, at another Iridium) is
// written for a person and an agent (docs/node.md "名字"; kumo, 2026-12-09): "<ref>:<path>", ref
// "computer@node". The computer is looked up among that node's computers alone, none being that
// node's own host; the node among the nodes alone, none (no @) or this one's own name being this
// one. So "pc" is the computer pc here, "pc@otae" otae's, "@otae" otae's host, "@" (or "@<this
// one's name>") the host here. Input is split at its first colon; without a prefix it is the
// caller's own place, resolved by the server alone (placeRef). Output always has the prefix. The
// old "host:" and "<node>:" are no more (OldForm says what to write). Stored, a place stays "<app ID>:<path>" (the host's, its bare
// path): Key, FromKey. web/src/places.ts does the same, by the same table of cases
// (testdata/places.json).
package place

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// Here is how output prefixes this node's host when its name is not known: "@".
const Here = "@"

// HostNames are this node's reserved names: host, 主机, 本机, local (its storage ID, gate.HostID),
// and Iridium (what the page shows it as). No app takes one (gate.NormalizeName); as a place's
// prefix they are the old form of the host (OldForm).
var HostNames = []string{"host", "主机", "本机", "local", "Iridium"}

// Ref cuts a place's prefix into its computer and its node: at, it has an @.
func Ref(name string) (computer, node string, at bool) {
	computer, node, at = strings.Cut(strings.TrimSpace(name), "@")
	return strings.TrimSpace(computer), strings.TrimSpace(node), at
}

// At is the prefix of computer at node: "computer@node", "@node" its host; node "" here.
func At(computer, node string) string {
	if node == "" {
		if computer == "" {
			return Here
		}
		return computer
	}
	return computer + "@" + node
}

// ErrOldForm: a name written where a computer is names a node, or the host (the old "host:",
// "<node>:", before 2026-12-09).
var ErrOldForm = errors.New("names no computer")

// OldForm is the error for name, written where a computer is, that names node (a host's reserved
// name: this node): what to write instead.
func OldForm(name, node string) error {
	return fmt.Errorf("%q %w (a place is <computer>@<node>): write @%s for %s's host, <computer>@%s for a computer there", name, ErrOldForm, node, node, node)
}

// IsHost: name is one of this node's reserved names (ASCII in any case, spaces around ignored).
func IsHost(name string) bool {
	name = strings.TrimSpace(name)
	for _, h := range HostNames {
		if strings.EqualFold(name, h) {
			return true
		}
	}
	return false
}

// Split cuts s at its first colon into the app's name and the path there; ok false if s has no
// prefix: no colon, nothing before it, a single ASCII letter (a Windows drive: C:\x), or what
// only a path has before it (a slash, a backslash, a leading ~).
func Split(s string) (name, path string, ok bool) {
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return "", s, false
	}
	name = s[:i]
	if IsDrive(s) {
		return "", s, false
	}
	if strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, "~") {
		return "", s, false
	}
	return name, s[i+1:], true
}

// Place is a place resolved: App, its app's ID ("" the host); Path, as written there.
type Place struct {
	App  string `json:"app"`
	Path string `json:"path"`
}

// Format is p as output writes it, always prefixed: prefixOf's for its app ("" the host's;
// "pc", "pc@otae", "@otae", "@Kumo-2"), else its ID, the host's Here.
func Format(p Place, prefixOf func(id string) string) string {
	pre := ""
	if prefixOf != nil {
		pre = prefixOf(p.App)
	}
	switch {
	case pre != "":
	case p.App == "":
		pre = Here
	default:
		pre = p.App
	}
	return pre + ":" + p.Path
}

// Key is p as stored (a group's path, a layout's key, the folder its sessions are grouped by),
// cleaned: the host's its path alone, as this computer writes it; an app's "<app ID>:<path with
// />" (a drive's root C:/, \\server\share as //server/share). The one way a folder is keyed.
func Key(p Place) string {
	switch {
	case p.Path == "" && p.App == "":
		return ""
	case p.Path == "":
		return p.App + ":"
	case p.App == "":
		return filepath.Clean(p.Path)
	}
	return p.App + ":" + slashClean(p.Path)
}

// slashClean is path (another computer's) with / alone, cleaned as there: a drive's root and a
// share's // are kept.
func slashClean(s string) string {
	s = strings.ReplaceAll(s, `\`, "/")
	switch {
	case IsDrive(s):
		return s[:2] + path.Clean("/"+s[2:])
	case strings.HasPrefix(s, "//"):
		return "/" + path.Clean(s)
	}
	return path.Clean(s)
}

// FromKey is the place stored as k (Key's form). A Windows path here (C:/x, C:\x) is a path: a
// drive's letter is no app's ID.
func FromKey(k string) Place {
	if strings.HasPrefix(k, "/") || strings.HasPrefix(k, "~") || IsDrive(k) {
		return Place{Path: k}
	}
	if id, path, ok := strings.Cut(k, ":"); ok && id != "" {
		return Place{App: id, Path: path}
	}
	return Place{Path: k}
}

// IsDrive: s begins with a Windows drive: a single ASCII letter, a colon, then a slash, a
// backslash or nothing (C:\x, c:/x, C:); "m:C:/x" is a place at m.
func IsDrive(s string) bool {
	return len(s) >= 2 && s[1] == ':' && (s[0]|0x20 >= 'a' && s[0]|0x20 <= 'z') && (len(s) == 2 || s[2] == '/' || s[2] == '\\')
}
