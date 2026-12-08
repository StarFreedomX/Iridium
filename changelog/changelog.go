// Package changelog is what each release changed, as people read it (docs/changelog.md): one
// file a version, <version>.md, with a "## zh" and a "## en" part, each a list of entries that
// begin with their kind. Built into the binary; the home page's 更新日志 reads it
// (GET /v1/internal/changelog). Its test holds the files to their form and, for a release, makes
// the version to be released have one.
package changelog

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/internal/api"
)

//go:embed *.md
var files embed.FS

// Kinds are the kinds of entry, in each language: the word an entry begins with.
var Kinds = []struct{ Kind, Zh, En string }{
	{"added", "新增", "Added"},
	{"changed", "改进", "Changed"},
	{"fixed", "修复", "Fixed"},
	{"removed", "移除", "Removed"},
}

// The most an entry's text is (after its kind), in characters; the most entries a version has.
const (
	MaxZh      = 30
	MaxEn      = 60
	MaxEntries = 8
)

// All is every version's changelog, the latest first.
func All() ([]api.Release, error) {
	ents, err := files.ReadDir(".")
	if err != nil {
		return nil, err
	}
	var out []api.Release
	for _, e := range ents {
		v, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok {
			continue
		}
		b, err := files.ReadFile(e.Name())
		if err != nil {
			return nil, err
		}
		r, err := Parse(v, string(b))
		if err != nil {
			return nil, fmt.Errorf("changelog/%s: %w", e.Name(), err)
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b api.Release) int { return Compare(b.Version, a.Version) })
	return out, nil
}

// Parse reads version's file, holding it to its form: both parts, at most MaxEntries entries,
// as many in each, the same kinds in the same order, a kind's entries together in Kinds' order
// (新增, 改进, 修复, 移除; kumo, 2026-12-08), each text short and with no full stop. Every
// fault is told at once (errors.Join, one a line), each line's by its number.
func Parse(version, text string) (api.Release, error) {
	r := api.Release{Version: version}
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if _, ok := numbers(version); !ok {
		bad("%q is no version (0.2.118)", version)
	}
	var part *[]api.Entry
	junk := &[]api.Entry{}
	seen := map[string]bool{}
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "## "):
			lang := strings.TrimSpace(line[3:])
			if lang != "zh" && lang != "en" || seen[lang] {
				bad("line %d: %q: a part is ## zh or ## en, once each", i+1, line)
				part = junk // its entries go unread, not each told
				continue
			}
			seen[lang] = true
			part = &r.Zh
			if lang == "en" {
				part = &r.En
			}
		case strings.HasPrefix(line, "- "):
			if part == nil {
				bad("line %d: an entry before ## zh or ## en", i+1)
				continue
			}
			e, err := entry(strings.TrimSpace(line[2:]), part == &r.En)
			if err != nil {
				bad("line %d: %w", i+1, err)
				continue
			}
			if n := len(*part); n > 0 && rank(e.Kind) < rank((*part)[n-1].Kind) {
				en := part == &r.En
				bad("line %d: %s after %s: each kind's entries together, in the order %s", i+1,
					word(e.Kind, en), word((*part)[n-1].Kind, en), order(en))
			}
			*part = append(*part, e)
		default:
			bad("line %d: %q: only ## zh, ## en and entries (- 新增 …); no comments", i+1, line)
		}
	}
	if len(errs) > 0 { // the counts below would be off by the lines not taken
		return r, errors.Join(errs...)
	}
	switch {
	case len(r.Zh) == 0 || len(r.En) == 0:
		bad("both ## zh and ## en, each with its entries (one at least)")
	case len(r.Zh) != len(r.En):
		bad("%d entries in zh, %d in en: one of each for each change", len(r.Zh), len(r.En))
	case len(r.Zh) > MaxEntries:
		bad("%d entries; at most %d", len(r.Zh), MaxEntries)
	}
	for i := range min(len(r.Zh), len(r.En)) {
		if r.Zh[i].Kind != r.En[i].Kind {
			bad("entry %d: %s in zh, %s in en: the same change in the same place", i+1, r.Zh[i].Kind, r.En[i].Kind)
		}
	}
	return r, errors.Join(errs...)
}

// rank is kind's place in Kinds.
func rank(kind string) int {
	return slices.IndexFunc(Kinds, func(k struct{ Kind, Zh, En string }) bool { return k.Kind == kind })
}

// word is kind's word, in en or zh.
func word(kind string, en bool) string {
	k := Kinds[rank(kind)]
	if en {
		return k.En
	}
	return k.Zh
}

// order is the kinds' words in their order: "新增, 改进, 修复, 移除".
func order(en bool) string {
	var w []string
	for _, k := range Kinds {
		w = append(w, word(k.Kind, en))
	}
	return strings.Join(w, ", ")
}

// entry is one line's entry (its "- " gone): its kind's word, a space, its text.
func entry(line string, en bool) (api.Entry, error) {
	word, text, _ := strings.Cut(line, " ")
	text = strings.TrimSpace(text)
	var kind string
	var words []string
	for _, k := range Kinds {
		w := k.Zh
		if en {
			w = k.En
		}
		words = append(words, w)
		if word == w {
			kind = k.Kind
		}
	}
	most := MaxZh
	if en {
		most = MaxEn
	}
	switch {
	case kind == "":
		return api.Entry{}, fmt.Errorf("%q begins with none of %s", line, strings.Join(words, " "))
	case text == "":
		return api.Entry{}, fmt.Errorf("%q says nothing after its kind", line)
	case utf8.RuneCountInString(text) > most:
		return api.Entry{}, fmt.Errorf("%q: %d characters after the kind; at most %d", text, utf8.RuneCountInString(text), most)
	case strings.HasSuffix(text, "。") || strings.HasSuffix(text, ".") || strings.HasSuffix(text, "．"):
		return api.Entry{}, fmt.Errorf("%q ends with a full stop", text)
	}
	return api.Entry{Kind: kind, Text: text}, nil
}

// numbers are version's three numbers (0.2.118, or v0.2.118).
func numbers(version string) ([3]int, bool) {
	var n [3]int
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 || strconv.Itoa(x) != p {
			return n, false
		}
		n[i] = x
	}
	return n, true
}

// Compare orders two versions by their numbers; one that is no version comes first.
func Compare(a, b string) int {
	x, _ := numbers(a)
	y, _ := numbers(b)
	for i := range x {
		if c := cmp.Compare(x[i], y[i]); c != 0 {
			return c
		}
	}
	return 0
}

// Next is the version after v: its last number one more (v0.2.117 → 0.2.118).
func Next(v string) string {
	n, _ := numbers(v)
	return fmt.Sprintf("%d.%d.%d", n[0], n[1], n[2]+1)
}

// Upcoming is the version a release from HEAD is (scripts/changelog.sh, the release test): the
// tag at HEAD if it has one (a release tagged, or a failed one's tag moved here); else the newest
// of have (the files' versions) past the newest tag, as when a minor version is next (0.3.0); else
// that tag's Next. atHead and tags are git's (git tag --points-at HEAD, git tag): every tag, not
// only those under HEAD, since a patch may be released from another branch (v0.2.119 from main
// while integrate went on). "" when there is no tag.
func Upcoming(atHead, tags, have []string) string {
	for _, t := range atHead {
		if _, ok := numbers(t); ok {
			return strings.TrimPrefix(t, "v")
		}
	}
	last := Previous(tags, "")
	if last == "" {
		return ""
	}
	var newest string
	for _, v := range have {
		if Compare(v, last) > 0 && (newest == "" || Compare(v, newest) > 0) {
			newest = v
		}
	}
	if newest != "" {
		return newest
	}
	return Next(last)
}

// Previous is the newest of tags (v0.2.118) before version, "" for none; with version "", the
// newest of all. Tags that are no version (v0.3.0-rc.1) are passed over.
func Previous(tags []string, version string) string {
	var prev string
	for _, t := range tags {
		if _, ok := numbers(t); !ok || version != "" && Compare(t, version) >= 0 {
			continue
		}
		if prev == "" || Compare(t, prev) > 0 {
			prev = t
		}
	}
	return prev
}

// Valid says whether v is a version (0.2.118 or v0.2.118).
func Valid(v string) bool {
	_, ok := numbers(v)
	return ok
}
