package bash

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type grepper struct {
	*tool
	o             *opts
	res           []*regexp.Regexp
	keep          []int
	literal       []string // the patterns, when each is plain text: looked for before anything else
	invert, names bool
	before, after int
	most          int
	printed       bool // something of -A, -B: -- goes between it and the next
	found, failed bool
}

func grep(t *tool) int {
	if t.name != "grep" {
		t.args = append([]string{map[string]string{"egrep": "-E", "fgrep": "-F"}[t.name]}, t.args...)
	}
	t.args = count(t.args, "C", "ABCmef")
	o := t.opts("EFGPivnHhclLoqsrRwxaIUzA:B:C:m:e:f:d:D:bT", map[string]string{
		"include=": "+include", "exclude=": "+exclude", "exclude-dir=": "+exclude-dir", "color": "+color", "colour": "+color",
		"extended-regexp": "E", "fixed-strings": "F", "perl-regexp": "P", "basic-regexp": "G", "ignore-case": "i", "no-ignore-case": "+",
		"invert-match": "v", "line-number": "n", "with-filename": "H", "no-filename": "h", "count": "c", "files-with-matches": "l",
		"files-without-match": "L", "only-matching": "o", "quiet": "q", "silent": "q", "no-messages": "s", "recursive": "r",
		"dereference-recursive": "R", "word-regexp": "w", "line-regexp": "x", "text": "a", "after-context=": "A", "before-context=": "B",
		"context=": "C", "max-count=": "m", "regexp=": "e", "file=": "f", "line-buffered": "+", "null": "Z", "binary-files=": "+binary", "byte-offset": "b",
	})
	g := &grepper{tool: t, o: o, most: -1}
	k := basic
	var patterns []string
	given := false
	for _, x := range o.all {
		switch x.name {
		case "E":
			k = extended
		case "F":
			k = fixed
		case "P":
			k = perl
		case "G":
			k = basic
		case "A":
			g.after = t.num(x.val, "context length argument")
		case "B":
			g.before = t.num(x.val, "context length argument")
		case "C":
			g.before = t.num(x.val, "context length argument")
			g.after = g.before
		case "m":
			g.most = t.num(x.val, "max count")
		case "e":
			given = true
			patterns = append(patterns, strings.Split(x.val, "\n")...)
		case "f":
			given = true
			f, err := t.open(x.val)
			if err != nil {
				t.failed(x.val, err)
				return 2
			}
			for l := t.lines(f); ; {
				s, ok := l.next()
				if !ok {
					break
				}
				patterns = append(patterns, s)
			}
			f.Close()
		}
	}
	files := o.rest
	if !given {
		if len(files) == 0 {
			t.fail("no pattern given\nUsage: grep [OPTION]... PATTERNS [FILE]...")
			return 2
		}
		patterns, files = strings.Split(files[0], "\n"), files[1:]
	}
	flags := ""
	if o.has("i") {
		flags = "i"
	}
	plainText := !o.has("i") && !o.has("w") && !o.has("x")
	for _, p := range patterns {
		if k == fixed || regexp.QuoteMeta(p) == p {
			g.literal = append(g.literal, p)
		} else {
			plainText = false
		}
		re, keep, err := compile(p, k, flags)
		if err == nil && (o.has("w") || o.has("x")) {
			s := re.String()
			if o.has("x") {
				s = "^(?:" + s + ")$"
			} else {
				s = `(?:^|\b)(?:` + s + `)(?:\b|$)`
			}
			re, err = regexp.Compile(s)
			if err == nil {
				re.Longest()
			}
		}
		if err != nil {
			t.fail("%v", err)
			return 2
		}
		g.res, g.keep = append(g.res, re), append(g.keep, keep)
	}
	if !plainText {
		g.literal = nil
	}
	g.invert = o.has("v")
	deep := o.has("r") || o.has("R")
	g.names = (len(files) > 1 || deep) && !o.has("h") || o.has("H")
	if len(files) == 0 {
		if deep {
			files = []string{""}
		} else {
			files = []string{"-"}
		}
	}
	for _, p := range files {
		if p == "-" {
			g.file("-", "(standard input)", nil)
			continue
		}
		fi, err := os.Stat(t.path(cmpOr(p, ".")))
		switch {
		case err != nil:
			g.bad(p, err)
		case !fi.IsDir():
			if g.wanted(path.Base(slash(p))) {
				g.file(p, p, nil)
			}
		case deep:
			g.walk(p)
		default:
			t.fail("%s: Is a directory", p)
			g.failed = true
		}
		if g.found && o.has("q") {
			return 0
		}
	}
	switch {
	case g.failed && !(g.found && o.has("q")):
		return 2
	case g.found:
		return 0
	}
	return 1
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (g *grepper) bad(p string, err error) {
	g.failed = true
	if !g.o.has("s") {
		g.tool.failed(p, err)
	}
}

// wanted: --include and --exclude let a file by this name be read.
func (g *grepper) wanted(base string) bool {
	in, any := false, false
	for _, x := range g.o.all {
		switch x.name {
		case "+include":
			any = true
			in = in || globs(x.val, base)
		case "+exclude":
			if globs(x.val, base) {
				return false
			}
		}
	}
	return in || !any
}

func globs(pattern, name string) bool {
	ok, _ := path.Match(pattern, name)
	return ok
}

func (g *grepper) walk(root string) {
	base := g.path(cmpOr(root, "."))
	filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if g.done() {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(base, p)
		name := strings.TrimSuffix(root, "/") + "/" + filepath.ToSlash(rel)
		if root == "" {
			name = filepath.ToSlash(rel)
		}
		if err != nil {
			g.bad(name, err)
			return nil
		}
		if d.IsDir() {
			for _, x := range g.o.all {
				if rel != "." && x.name == "+exclude-dir" && globs(strings.TrimSuffix(x.val, "/"), d.Name()) {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if d.Type().IsRegular() && g.wanted(d.Name()) {
			g.file(p, name, d)
			if g.found && g.o.has("q") {
				return filepath.SkipAll
			}
		}
		return nil
	})
}

// match is where the first match in s is, from off; ok false: none.
func (g *grepper) match(s string, off int) (from, to int, ok bool) {
	if g.literal != nil && off == 0 {
		hit := false
		for _, l := range g.literal {
			if strings.Contains(s, l) {
				hit = true
				break
			}
		}
		if !hit {
			return 0, 0, false
		}
	}
	for i, re := range g.res {
		for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
			a, b := m[2*g.keep[i]], m[2*g.keep[i]+1]
			if a < off {
				continue
			}
			if !ok || a < from || a == from && b > to {
				from, to, ok = a, b, true
			}
			break
		}
	}
	return from, to, ok
}

func (g *grepper) hit(s string) bool {
	if g.literal != nil {
		for _, l := range g.literal {
			if strings.Contains(s, l) {
				return true
			}
		}
		return false
	}
	for _, re := range g.res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

func (g *grepper) file(p, name string, _ fs.DirEntry) {
	var r io.ReadCloser
	var err error
	if p == "-" {
		r = io.NopCloser(g.in)
	} else if r, err = os.Open(g.path(p)); err != nil {
		g.bad(name, err)
		return
	}
	defer r.Close()
	head := ""
	if g.names {
		head = name
	}
	put := func(sep string, n int, s string) {
		if g.names {
			g.out.WriteString(head)
			g.out.WriteString(sep)
		}
		if g.o.has("n") {
			g.out.WriteString(strconv.Itoa(n))
			g.out.WriteString(sep)
		}
		g.out.WriteString(s)
		g.out.WriteByte('\n')
	}
	quiet := g.o.has("q") || g.o.has("l") || g.o.has("L") || g.o.has("c")
	l := g.lines(r)
	var last []string // the lines before, for -B
	hits, left, lastPut := 0, 0, 0
	for n := 1; ; n++ {
		if g.most >= 0 && hits >= g.most && left == 0 {
			break
		}
		s, ok := l.next()
		if !ok {
			break
		}
		if g.done() {
			return
		}
		if l.binary && g.o.has("I") {
			break
		}
		hit := (g.most < 0 || hits < g.most) && g.hit(s) != g.invert
		if hit {
			hits++
			g.found = true
			if quiet {
				if !g.o.has("c") {
					break
				}
				continue
			}
			if l.binary && !g.o.has("a") {
				g.printf("Binary file %s matches\n", name)
				break
			}
			if g.before+g.after > 0 && g.printed && lastPut < n-len(last)-1 || g.printed && lastPut == 0 && g.before+g.after > 0 {
				g.out.WriteString("--\n")
			}
			for i, b := range last {
				put("-", n-len(last)+i, b)
			}
			last = last[:0]
			if g.o.has("o") {
				for off := 0; !g.invert; {
					a, b, ok := g.match(s, off)
					if !ok {
						break
					}
					if b > a {
						put(":", n, s[a:b])
					}
					off = max(b, a+1)
				}
			} else {
				put(":", n, s)
			}
			left, lastPut, g.printed = g.after, n, true
			continue
		}
		if left > 0 && !quiet {
			if !g.o.has("o") {
				put("-", n, s)
			}
			left--
			lastPut = n
			continue
		}
		if g.before > 0 {
			if last = append(last, s); len(last) > g.before {
				last = last[1:]
			}
		}
	}
	switch {
	case g.o.has("q"):
	case g.o.has("l"):
		if hits > 0 {
			g.out.WriteString(name + "\n")
		}
	case g.o.has("L"):
		if hits == 0 {
			g.out.WriteString(name + "\n")
		}
	case g.o.has("c"):
		if g.names {
			g.out.WriteString(head + ":")
		}
		g.out.WriteString(strconv.Itoa(hits) + "\n")
	}
}
