// Package place is how a place (a folder at a computer of a node: its host, or a computer joined
// to it) is written for a person and an agent (docs/node.md "名字"; kumo, 2026-12-09, #4457):
// "<computer>@<node>:<path>", always whole. The computer is looked up among that node's computers
// alone, "host" being that node's host; the node among the nodes alone, this one by its own name.
// So "host@Kumo-2:/a" is Kumo-2's host, "Otae-1@Kumo-2:/a" a computer joined to Kumo-2,
// "host@otae:~/x" otae's host. Input is split at its first colon; the server resolves it
// (placeRef). Stored, a place is "<app ID>:<path>" (the host's, its bare path): Key, FromKey.
// web/src/places.ts writes it the same, by the same table of cases (testdata/places.json).
package place

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// Host is how the place's computer part names its node's host.
const Host = "host"

// HostNames are reserved names: host, 主机, 本机, local (the host's storage ID, gate.HostID), and
// Iridium (what the page shows the host as). No app may take one (gate.NormalizeName).
var HostNames = []string{"host", "主机", "本机", "local", "Iridium"}

// Ref cuts a place's prefix into its computer and its node: at, it has an @.
func Ref(name string) (computer, node string, at bool) {
	computer, node, at = strings.Cut(strings.TrimSpace(name), "@")
	return strings.TrimSpace(computer), strings.TrimSpace(node), at
}

// At is the prefix of computer at node: "<computer>@<node>", its host ("") "host@<node>".
func At(computer, node string) string {
	if computer == "" {
		computer = Host
	}
	return computer + "@" + node
}

// ErrForm: what is written where a place is is not one whole (<computer>@<node>:<path>).
var ErrForm = errors.New("a place is written <computer>@<node>:<path>")

// Whole is the error for what, written where a place is, not whole: what to write (want, a
// place's prefix as it would be whole: "pc@Kumo-2", "host@otae").
func Whole(what, want string) error {
	return fmt.Errorf("%w: %q, as %s:<path>", ErrForm, what, want)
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

// Format is p as output writes it: prefixOf's whole prefix for its app ("" the host's:
// "host@Kumo-2"; "pc@Kumo-2", "host@otae"), else its ID.
func Format(p Place, prefixOf func(id string) string) string {
	pre := ""
	if prefixOf != nil {
		pre = prefixOf(p.App)
	}
	if pre == "" {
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
