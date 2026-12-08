// Package place is how a place (a folder at this node or at an app's computer) is written for a
// person and an agent: "<name>:<path>" (docs/node.md "名字"), this node "host:<path>" (or 主机:,
// 本机:, local:, its reserved names, IsHost). Input is split at its first colon and the prefix looked
// up by name by the Ir the call reaches; without one it is the caller's own place. Output always
// has the prefix. Stored, a place stays "<app ID>:<path>"
// (the host's, its bare path): Key, FromKey. web/src/places.ts does the same, by the same table of
// cases (testdata/places.json).
package place

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// Host is how output names this node.
const Host = "host"

// HostNames are this node's reserved names, any of which input may use: host, 主机, 本机, and
// local (its storage ID, gate.HostID), and Iridium (what the page shows it as). No app takes one
// (gate.NormalizeName). The one list of them: gate.IsHostRef, the terminals, the folders and the
// page (web/src/places.ts) all ask IsHost.
var HostNames = []string{"host", "主机", "本机", "local", "Iridium"}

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

// ErrNoApp: the prefix names no app.
var ErrNoApp = errors.New("no such app")

// Parse resolves s: its prefix by lookup (an app's name to its ID; ok false if none), the host by
// its reserved names; without a prefix, self (the caller's own computer: "" the host).
func Parse(s, self string, lookup func(name string) (id string, ok bool)) (Place, error) {
	name, path, ok := Split(s)
	switch {
	case !ok:
		return Place{App: self, Path: s}, nil
	case IsHost(name):
		return Place{Path: path}, nil
	}
	if lookup != nil {
		if id, ok := lookup(name); ok {
			return Place{App: id, Path: path}, nil
		}
	}
	return Place{}, fmt.Errorf("%w: %s", ErrNoApp, name)
}

// Format is p as output writes it, always prefixed: its app's name by nameOf (its ID if none), or
// Host.
func Format(p Place, nameOf func(id string) string) string {
	if p.App == "" {
		return Host + ":" + p.Path
	}
	name := ""
	if nameOf != nil {
		name = nameOf(p.App)
	}
	if name == "" {
		name = p.App
	}
	return name + ":" + p.Path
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
