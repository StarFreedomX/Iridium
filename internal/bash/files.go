package bash

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func modeOf(fi fs.FileInfo) string {
	m := fi.Mode()
	b := []byte("-rwxrwxrwx")
	switch {
	case m&fs.ModeSymlink != 0:
		b[0] = 'l'
	case m.IsDir():
		b[0] = 'd'
	case m&fs.ModeNamedPipe != 0:
		b[0] = 'p'
	case m&fs.ModeSocket != 0:
		b[0] = 's'
	case m&fs.ModeCharDevice != 0:
		b[0] = 'c'
	}
	for i := 0; i < 9; i++ {
		if m.Perm()&(1<<(8-i)) == 0 {
			b[i+1] = '-'
		}
	}
	return string(b)
}

func sizes(n int64) string {
	if n < 1024 {
		return strconv.FormatInt(n, 10)
	}
	f, u := float64(n), -1
	for f >= 1024 && u < 5 {
		f, u = f/1024, u+1
	}
	up := func(x float64) float64 {
		if r := float64(int64(x)); r != x {
			return r + 1
		}
		return x
	}
	if f < 9.95 {
		return fmt.Sprintf("%.1f%c", up(f*10)/10, "KMGTPE"[u])
	}
	return fmt.Sprintf("%.0f%c", up(f), "KMGTPE"[u])
}

type entry struct {
	name string
	fi   fs.FileInfo
	at   string
}

func ls(t *tool) int {
	o := t.opts("laAdtrSR1hFpingoGLHTXfcuskqQbBNUv", map[string]string{"all": "a", "almost-all": "A", "directory": "d", "human-readable": "h", "recursive": "R", "reverse": "r",
		"color": "+", "color=": "+", "time-style=": "+time", "full-time": "+full", "group-directories-first": "+dirs", "sort=": "+sort", "classify": "F", "inode": "i", "no-group": "G", "format=": "+format", "size": "s"})
	long := o.has("l") || o.has("n") || o.has("g") || o.has("o") || o.has("+full") || o.val["+format"] == "long"
	by := map[string]string{"time": "t", "size": "S", "extension": "X", "none": "U", "version": "v"}[o.val["+sort"]]
	order := func(es []entry) {
		slices.SortStableFunc(es, func(a, b entry) int {
			c := 0
			switch {
			case o.has("t") || by == "t":
				c = b.fi.ModTime().Compare(a.fi.ModTime())
			case o.has("S") || by == "S":
				c = cmp.Compare(b.fi.Size(), a.fi.Size())
			case o.has("X") || by == "X":
				c = strings.Compare(path.Ext(a.name), path.Ext(b.name))
			case o.has("v") || by == "v":
				c = versions(a.name, b.name)
			}
			if c = cmp.Or(c, strings.Compare(a.name, b.name)); o.has("r") {
				c = -c
			}
			if o.has("+dirs") && a.fi.IsDir() != b.fi.IsDir() {
				return 1 - 2*b2i(a.fi.IsDir())
			}
			return c
		})
	}
	when := func(m time.Time) string {
		m = m.Local()
		switch s := o.val["+time"]; {
		case strings.HasPrefix(s, "+"):
			return strftime(m, s[1:])
		case s == "full-iso" || o.has("+full"):
			return m.Format("2006-01-02 15:04:05.000000000 -0700")
		case s == "long-iso":
			return m.Format("2006-01-02 15:04")
		case s == "iso":
			return m.Format("01-02 15:04")
		}
		if d := time.Since(m); d < 183*24*time.Hour && d > -time.Hour {
			return m.Format("Jan _2 15:04")
		}
		return m.Format("Jan _2  2006")
	}
	show := func(es []entry) {
		type row struct{ mode, links, size, when, name string }
		rows, wide, wideLinks := []row{}, 1, 1
		for _, e := range es {
			name := e.name
			if o.has("F") || o.has("p") {
				switch {
				case e.fi.IsDir():
					name += "/"
				case o.has("F") && e.fi.Mode()&fs.ModeSymlink != 0 && !long:
					name += "@"
				case o.has("F") && e.fi.Mode()&0o111 != 0 && e.fi.Mode().IsRegular():
					name += "*"
				}
			}
			if !long {
				if o.has("s") {
					name = strconv.FormatInt((e.fi.Size()+1023)/1024, 10) + " " + name
				}
				t.out.WriteString(name + "\n")
				continue
			}
			if e.fi.Mode()&fs.ModeSymlink != 0 {
				if to, err := os.Readlink(e.at); err == nil {
					name += " -> " + slash(to)
				}
			}
			r := row{modeOf(e.fi), strconv.Itoa(links(e.fi)), strconv.FormatInt(e.fi.Size(), 10), when(e.fi.ModTime()), name}
			if o.has("h") {
				r.size = sizes(e.fi.Size())
			}
			rows, wide, wideLinks = append(rows, r), max(wide, len(r.size)), max(wideLinks, len(r.links))
		}
		for _, r := range rows {
			// Who owns a file is not told: Windows answers it slowly and as no Unix would.
			own := "- - "
			if o.has("g") || o.has("o") || o.has("G") {
				own = "- "
			}
			t.printf("%s %*s %s%*s %s %s\n", r.mode, wideLinks, r.links, own, wide, r.size, r.when, r.name)
		}
	}
	code := 0
	stat := func(p string) (fs.FileInfo, error) {
		if o.has("L") || !long && !o.has("d") && !o.has("F") {
			if fi, err := os.Stat(p); err == nil {
				return fi, nil
			}
		}
		return os.Lstat(p)
	}
	names := o.rest
	if len(names) == 0 {
		names = []string{"."}
	}
	var plain, dirs []entry
	for _, p := range names {
		at := t.path(p)
		fi, err := stat(at)
		if err != nil {
			t.out.Flush()
			t.fail("cannot access '%s': %v", p, cause(err))
			code = 2
			continue
		}
		if fi.IsDir() && !o.has("d") {
			dirs = append(dirs, entry{p, fi, at})
		} else {
			plain = append(plain, entry{p, fi, at})
		}
	}
	order(plain)
	order(dirs)
	show(plain)
	headed := len(names) > 1 || o.has("R")
	first := len(plain) == 0
	var dir func(d entry)
	dir = func(d entry) {
		if t.done() {
			return
		}
		if !first {
			t.out.WriteString("\n")
		}
		first = false
		if headed {
			t.out.WriteString(d.name + ":\n")
		}
		ents, err := os.ReadDir(d.at)
		if err != nil {
			t.fail("cannot open directory '%s': %v", d.name, cause(err))
			code = 2
			return
		}
		var es []entry
		if o.has("a") {
			for _, n := range []string{".", ".."} {
				if fi, err := os.Stat(filepath.Join(d.at, n)); err == nil {
					es = append(es, entry{n, fi, filepath.Join(d.at, n)})
				}
			}
		}
		var total int64
		for _, e := range ents {
			at := filepath.Join(d.at, e.Name())
			if !o.has("a") && !o.has("A") && (strings.HasPrefix(e.Name(), ".") || hidden(at, e.Name())) {
				continue
			}
			fi, err := stat(at)
			if err != nil {
				continue
			}
			total += (fi.Size() + 4095) / 4096 * 4
			es = append(es, entry{e.Name(), fi, at})
		}
		order(es)
		if long {
			t.printf("total %d\n", total)
		}
		show(es)
		if o.has("R") {
			for _, e := range es {
				if e.fi.IsDir() && e.name != "." && e.name != ".." {
					dir(entry{strings.TrimSuffix(d.name, "/") + "/" + e.name, e.fi, e.at})
				}
			}
		}
	}
	for _, d := range dirs {
		dir(d)
	}
	return code
}

// --- find

type found struct {
	path, rel string // as shown; below where it began
	at        string
	d         fs.DirEntry
	depth     int
	fi        fs.FileInfo
}

func (f *found) info() fs.FileInfo {
	if f.fi == nil {
		f.fi, _ = os.Lstat(f.at)
	}
	return f.fi
}

type finder struct {
	*tool
	args     []string
	i        int
	min, max int
	acts     bool
	prune    bool
	stop     bool
	batch    []*batch
	now      time.Time
	code     int
	depth    bool
}

type batch struct{ args, files []string }

type test func(f *found) bool

func find(t *tool) int {
	f := &finder{tool: t, max: 1 << 30, now: time.Now()}
	var roots []string
	i := 0
	for ; i < len(t.args); i++ {
		if a := t.args[i]; a == "-L" || a == "-H" || a == "-P" {
			continue
		} else if strings.HasPrefix(a, "-") || a == "(" || a == "!" {
			break
		} else {
			roots = append(roots, a)
		}
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}
	f.args = t.args[i:]
	keep := f.or()
	if f.i < len(f.args) {
		t.quit(1, "paths must precede expression: `%s'", f.args[f.i])
	}
	print := func(x *found) { t.out.WriteString(x.path + "\n") }
	for _, r := range roots {
		at := t.path(r)
		fi, err := os.Lstat(at)
		if err != nil {
			t.fail("'%s': %v", r, cause(err))
			f.code = 1
			continue
		}
		var visit func(x *found)
		visit = func(x *found) {
			if f.stop || t.done() {
				return
			}
			see := func() {
				if x.depth < f.min {
					return
				}
				if f.prune = false; keep(x) && !f.acts {
					print(x)
				}
			}
			if !f.depth {
				see()
			}
			if !f.prune && x.depth < f.max && x.d.IsDir() && !f.stop {
				ents, err := os.ReadDir(x.at)
				if err != nil {
					t.fail("'%s': %v", x.path, cause(err))
					f.code = 1
				}
				for _, e := range ents {
					rel := e.Name()
					if x.rel != "" {
						rel = x.rel + "/" + rel
					}
					visit(&found{path: strings.TrimSuffix(x.path, "/") + "/" + e.Name(), rel: rel, at: filepath.Join(x.at, e.Name()), d: e, depth: x.depth + 1})
				}
			}
			if f.depth {
				see()
			}
			f.prune = false
		}
		visit(&found{path: r, at: at, d: fs.FileInfoToDirEntry(fi), fi: fi})
	}
	for _, b := range f.batch {
		if len(b.files) > 0 {
			f.runBatch(b)
		}
	}
	return f.code
}

func (f *finder) runBatch(b *batch) {
	args := []string{}
	for _, a := range b.args {
		if a == "{}" {
			args = append(args, b.files...)
		} else {
			args = append(args, a)
		}
	}
	b.files = nil
	if f.run(args, nil, nil) != 0 {
		f.code = 1
	}
}

func (f *finder) peek() string {
	if f.i < len(f.args) {
		return f.args[f.i]
	}
	return ""
}

func (f *finder) or() test {
	a := f.and()
	for f.peek() == "-o" || f.peek() == "-or" {
		f.i++
		l, r := a, f.and()
		a = func(x *found) bool { return l(x) || r(x) }
	}
	return a
}

func (f *finder) and() test {
	all := []test{}
	for f.i < len(f.args) {
		switch p := f.peek(); p {
		case "-o", "-or", ")":
			f.i = f.i + 0
			goto done
		case "-a", "-and":
			f.i++
		default:
			all = append(all, f.one())
		}
	}
done:
	return func(x *found) bool {
		for _, t := range all {
			if !t(x) {
				return false
			}
		}
		return true
	}
}

func (f *finder) word(name string) string {
	if f.i >= len(f.args) {
		f.quit(1, "missing argument to `%s'", name)
	}
	f.i++
	return f.args[f.i-1]
}

// than is a number with + (more) or - (less) before it.
func (f *finder) than(s string) func(n float64) bool {
	sign := byte(0)
	if s != "" && (s[0] == '+' || s[0] == '-') {
		sign, s = s[0], s[1:]
	}
	want, err := strconv.ParseFloat(s, 64)
	if err != nil {
		f.quit(1, "invalid number: %s", s)
	}
	return func(n float64) bool {
		switch sign {
		case '+':
			return n > want
		case '-':
			return n < want
		}
		return n == want
	}
}

func wild(pattern string, fold bool) func(string) bool {
	// find's * takes / too, and [ ] are as the shell's: a regexp says both.
	var b strings.Builder
	b.WriteString("(?s")
	if fold {
		b.WriteByte('i')
	}
	b.WriteString(")^")
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '[':
			if e := classEnd(pattern, i); pattern[e-1] == ']' && e-i > 2 {
				b.WriteString(class(strings.Replace(pattern[i:e], "[!", "[^", 1)))
				i = e - 1
				continue
			}
			b.WriteString(`\[`)
		case '\\':
			if i+1 < len(pattern) {
				i++
				b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
			}
		default:
			b.WriteString(quoteByte(c))
		}
	}
	re, err := regexp.Compile(b.String() + "$")
	if err != nil {
		return func(s string) bool { return s == pattern }
	}
	return re.MatchString
}

func quoteByte(c byte) string {
	if c < 0x80 {
		return regexp.QuoteMeta(string(rune(c)))
	}
	return string([]byte{c})
}

func (f *finder) one() test {
	name := f.word("")
	age := func(unit time.Duration) test {
		ok := f.than(f.word(name))
		return func(x *found) bool {
			fi := x.info()
			return fi != nil && ok(float64(int64(f.now.Sub(fi.ModTime())/unit)))
		}
	}
	yes := func(*found) bool { return true }
	switch name {
	case "(":
		t := f.or()
		if f.word(name) != ")" {
			f.quit(1, "expected `)'")
		}
		return t
	case "!", "-not":
		t := f.one()
		return func(x *found) bool { return !t(x) }
	case "-name", "-iname":
		m := wild(f.word(name), name == "-iname" || onWindows)
		return func(x *found) bool { return m(path.Base(x.path)) }
	case "-path", "-ipath", "-wholename":
		m := wild(slash(f.word(name)), name == "-ipath" || onWindows)
		return func(x *found) bool { return m(x.path) }
	case "-regex", "-iregex":
		flags := ""
		if name == "-iregex" {
			flags = "i"
		}
		re, _, err := compile(f.word(name), basic, flags)
		if err != nil {
			f.quit(1, "%v", err)
		}
		return func(x *found) bool {
			m := re.FindStringIndex(x.path)
			return m != nil && m[0] == 0 && m[1] == len(x.path)
		}
	case "-regextype":
		f.word(name)
		return yes
	case "-type", "-xtype":
		kinds := f.word(name)
		return func(x *found) bool {
			for _, k := range strings.Split(kinds, ",") {
				switch m := x.d.Type(); k {
				case "f":
					if m.IsRegular() {
						return true
					}
				case "d":
					if m.IsDir() {
						return true
					}
				case "l":
					if m&fs.ModeSymlink != 0 {
						return true
					}
				}
			}
			return false
		}
	case "-maxdepth":
		f.max = f.num(f.word(name), "number")
		return yes
	case "-mindepth":
		f.min = f.num(f.word(name), "number")
		return yes
	case "-mtime", "-ctime", "-atime":
		return age(24 * time.Hour)
	case "-mmin", "-cmin", "-amin":
		ok := f.than(f.word(name))
		return func(x *found) bool { return x.info() != nil && ok(f.now.Sub(x.info().ModTime()).Minutes()) }
	case "-size":
		w := f.word(name)
		unit := int64(512)
		if i := strings.IndexByte("bcwkMG", w[len(w)-1]); i >= 0 {
			unit = []int64{512, 1, 2, 1 << 10, 1 << 20, 1 << 30}[i]
			w = w[:len(w)-1]
		}
		ok := f.than(w)
		return func(x *found) bool { return x.info() != nil && ok(float64((x.info().Size()+unit-1)/unit)) }
	case "-empty":
		return func(x *found) bool {
			if x.d.IsDir() {
				es, err := os.ReadDir(x.at)
				return err == nil && len(es) == 0
			}
			return x.info() != nil && x.info().Mode().IsRegular() && x.info().Size() == 0
		}
	case "-newer":
		p := f.word(name)
		fi, err := os.Stat(f.path(p))
		if err != nil {
			f.quit(1, "'%s': %v", p, cause(err))
		}
		return func(x *found) bool { return x.info() != nil && x.info().ModTime().After(fi.ModTime()) }
	case "-newermt":
		s := f.word(name)
		at, err := parseDate(s, f.now)
		if err != nil {
			f.quit(1, "I cannot figure out how to interpret '%s' as a date or time", s)
		}
		return func(x *found) bool { return x.info() != nil && x.info().ModTime().After(at) }
	case "-true", "-follow", "-xdev", "-mount", "-noleaf", "-ignore_readdir_race", "-warn", "-nowarn":
		return yes
	case "-false":
		return func(*found) bool { return false }
	case "-perm", "-user", "-group":
		f.word(name)
		f.quit(1, "%s is not supported here", name)
	case "-executable", "-readable", "-writable":
		return func(x *found) bool { return x.info() != nil && (name != "-executable" || x.info().Mode()&0o111 != 0) }
	case "-depth":
		f.depth = true
		return yes
	case "-prune":
		return func(*found) bool { f.prune = true; return true }
	case "-quit":
		f.acts = true
		return func(*found) bool { f.stop = true; return true }
	case "-print":
		f.acts = true
		return func(x *found) bool { f.out.WriteString(x.path + "\n"); return true }
	case "-print0":
		f.acts = true
		return func(x *found) bool { f.out.WriteString(x.path + "\x00"); return true }
	case "-ls":
		f.acts = true
		return func(x *found) bool {
			if fi := x.info(); fi != nil {
				f.printf("%s %10d %s %s\n", modeOf(fi), fi.Size(), fi.ModTime().Format("Jan _2 15:04"), x.path)
			}
			return true
		}
	case "-printf":
		f.acts = true
		format := f.word(name)
		return func(x *found) bool { f.format(x, format); return true }
	case "-delete":
		f.acts, f.depth = true, true
		return func(x *found) bool {
			if x.depth == 0 && x.path == "." {
				return true
			}
			if err := os.Remove(x.at); err != nil {
				f.fail("cannot delete '%s': %v", x.path, cause(err))
				f.code = 1
				return false
			}
			return true
		}
	case "-exec", "-execdir", "-ok":
		f.acts = true
		var args []string
		for {
			w := f.word(name)
			if w == ";" {
				break
			}
			if w == "+" && len(args) > 0 && args[len(args)-1] == "{}" {
				b := &batch{args: args}
				f.batch = append(f.batch, b)
				return func(x *found) bool {
					if b.files = append(b.files, x.path); len(b.files) >= 200 {
						f.runBatch(b)
					}
					return true
				}
			}
			args = append(args, w)
		}
		if len(args) == 0 {
			f.quit(1, "missing argument to `-exec'")
		}
		return func(x *found) bool {
			out := make([]string, len(args))
			for i, a := range args {
				out[i] = strings.ReplaceAll(a, "{}", x.path)
			}
			return f.run(out, nil, nil) == 0
		}
	}
	f.quit(1, "unknown predicate `%s'", name)
	return nil
}

func (f *finder) format(x *found, s string) {
	fi := x.info()
	if fi == nil {
		return
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				f.out.WriteByte('\n')
			case 't':
				f.out.WriteByte('\t')
			case '0':
				f.out.WriteByte(0)
			default:
				f.out.WriteByte(s[i])
			}
			continue
		}
		if s[i] != '%' || i+1 >= len(s) {
			f.out.WriteByte(s[i])
			continue
		}
		i++
		j := i
		for j < len(s) && strings.IndexByte("-0123456789.", s[j]) >= 0 {
			j++
		}
		pad := s[i:j]
		if i = j; i >= len(s) {
			break
		}
		put := func(v string) { f.printf("%"+pad+"s", v) }
		switch s[i] {
		case 'p':
			put(x.path)
		case 'f':
			put(path.Base(x.path))
		case 'P':
			put(x.rel)
		case 'h':
			put(path.Dir(x.path))
		case 's':
			put(strconv.FormatInt(fi.Size(), 10))
		case 'k':
			put(strconv.FormatInt((fi.Size()+1023)/1024, 10))
		case 'd':
			put(strconv.Itoa(x.depth))
		case 'm':
			put(strconv.FormatInt(int64(fi.Mode().Perm()), 8))
		case 'M':
			put(modeOf(fi))
		case 'y':
			put(strings.Replace(modeOf(fi)[:1], "-", "f", 1))
		case 'l':
			to, _ := os.Readlink(x.at)
			put(slash(to))
		case 't', 'c', 'a':
			put(fi.ModTime().Format("Mon Jan _2 15:04:05.000000000 2006"))
		case 'T', 'C', 'A':
			if i++; i < len(s) {
				put(findTime(fi.ModTime(), s[i]))
			}
		case '%':
			f.out.WriteByte('%')
		default:
			f.quit(1, "-printf: %%%c is not supported here", s[i])
		}
	}
}

func findTime(m time.Time, c byte) string {
	switch c {
	case '@':
		return fmt.Sprintf("%d.%09d0", m.Unix(), m.Nanosecond())
	case '+':
		return m.Format("2006-01-02+15:04:05.0000000000")
	case 'T':
		return m.Format("15:04:05.0000000000")
	case 'S':
		return m.Format("05.0000000000")
	}
	return strftime(m, "%"+string(rune(c)))
}

// --- what changes files

func mkdir(t *tool) int {
	o := t.opts("pvm:", map[string]string{"parents": "p", "mode=": "m", "verbose": "v"})
	code := 0
	for _, p := range o.rest {
		var err error
		if o.has("p") {
			err = os.MkdirAll(t.path(p), 0o777)
		} else {
			err = os.Mkdir(t.path(p), 0o777)
		}
		if err != nil {
			t.fail("cannot create directory '%s': %v", p, cause(err))
			code = 1
		} else if o.has("v") {
			t.printf("mkdir: created directory '%s'\n", p)
		}
	}
	return code
}

func rmdir(t *tool) int {
	code := 0
	for _, p := range t.opts("pv", map[string]string{"ignore-fail-on-non-empty": "+"}).rest {
		if es, err := os.ReadDir(t.path(p)); err != nil || len(es) > 0 {
			if err == nil {
				err = errors.New("Directory not empty")
			}
			t.fail("failed to remove '%s': %v", p, cause(err))
			code = 1
		} else if err := os.Remove(t.path(p)); err != nil {
			t.fail("failed to remove '%s': %v", p, cause(err))
			code = 1
		}
	}
	return code
}

func rm(t *tool) int {
	o := t.opts("rRfvdiI", map[string]string{"recursive": "r", "force": "f", "verbose": "v", "dir": "d", "no-preserve-root": "+", "preserve-root": "+", "one-file-system": "+"})
	if len(o.rest) == 0 && !o.has("f") {
		t.quit(1, "missing operand")
	}
	code := 0
	deep := o.has("r") || o.has("R")
	for _, p := range o.rest {
		at := filepath.Clean(t.path(p))
		base := path.Base(slash(p))
		if base == "." || base == ".." || filepath.Dir(at) == at {
			t.fail("refusing to remove '%s'", p)
			code = 1
			continue
		}
		fi, err := os.Lstat(at)
		if err == nil && fi.IsDir() && !deep && !o.has("d") {
			err = errors.New("Is a directory")
		} else if err == nil {
			if fi.IsDir() && deep {
				err = removeAll(at)
			} else {
				err = remove(at)
			}
		} else if o.has("f") && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.fail("cannot remove '%s': %v", p, cause(err))
			code = 1
		} else if o.has("v") {
			t.printf("removed '%s'\n", p)
		}
	}
	return code
}

// remove removes a file, one marked read-only too, as rm -f does where the folder is one's own.
func remove(p string) error {
	err := os.Remove(p)
	if err != nil && errors.Is(err, fs.ErrPermission) && os.Chmod(p, 0o666) == nil {
		err = os.Remove(p)
	}
	return err
}

func removeAll(p string) error {
	err := os.RemoveAll(p)
	if err != nil && errors.Is(err, fs.ErrPermission) {
		filepath.WalkDir(p, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				os.Chmod(p, 0o666) // git's objects are read-only
			}
			return nil
		})
		err = os.RemoveAll(p)
	}
	return err
}

func copyFile(from, to string, keep bool) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	if was, err := os.Stat(to); err == nil && os.SameFile(fi, was) {
		return errors.New("are the same file")
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil && keep {
		err = os.Chtimes(to, fi.ModTime(), fi.ModTime())
	}
	return err
}

func (t *tool) copyTree(from, to string, keep bool) error {
	fi, err := os.Lstat(from)
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		to2, err := os.Readlink(from)
		if err != nil {
			return err
		}
		os.Remove(to)
		return os.Symlink(to2, to)
	case !fi.IsDir():
		return copyFile(from, to, keep)
	}
	if rel, err := filepath.Rel(from, to); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
		return errors.New("cannot copy a directory into itself")
	}
	if err := os.MkdirAll(to, 0o777); err != nil {
		return err
	}
	es, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, e := range es {
		if t.done() {
			return t.ctx.Err()
		}
		if err := t.copyTree(filepath.Join(from, e.Name()), filepath.Join(to, e.Name()), keep); err != nil {
			return err
		}
	}
	if keep {
		return os.Chtimes(to, fi.ModTime(), fi.ModTime())
	}
	return nil
}

// moves is cp, mv and ln: each source, and where it goes.
func (t *tool) moves(o *opts, fn func(from, to, said string) error) int {
	args := o.rest
	dir, into := "", false
	if d, ok := o.val["t"]; ok {
		dir, into = d, true
	} else {
		if len(args) < 2 {
			t.quit(1, "missing file operand")
		}
		dir, args = args[len(args)-1], args[:len(args)-1]
		fi, err := os.Stat(t.path(dir))
		into = err == nil && fi.IsDir() && !o.has("T")
		if len(args) > 1 && !into || !into && strings.HasSuffix(dir, "/") && err != nil && t.name != "cp" {
			t.quit(1, "target '%s' is not a directory", dir)
		}
	}
	code := 0
	for _, p := range args {
		to := t.path(dir)
		said := dir
		if into {
			base := filepath.Base(t.path(p))
			to = filepath.Join(to, base)
			said = strings.TrimSuffix(dir, "/") + "/" + base
		}
		if o.has("n") {
			if _, err := os.Lstat(to); err == nil {
				continue
			}
		}
		if err := fn(p, to, said); err != nil {
			code = 1
		}
	}
	return code
}

func cp(t *tool) int {
	o := t.opts("rRafpvnTt:udLPHil", map[string]string{"recursive": "r", "archive": "a", "force": "f", "preserve": "p", "preserve=": "p", "verbose": "v", "no-clobber": "n", "target-directory=": "t", "no-target-directory": "T", "update": "u", "parents": "+parents", "reflink=": "+", "reflink": "+"})
	keep := o.has("a") || o.has("p")
	return t.moves(o, func(from, to, said string) error {
		at := t.path(from)
		fi, err := os.Stat(at)
		if o.has("a") || o.has("d") || o.has("P") {
			fi, err = os.Lstat(at)
		}
		if err != nil {
			t.fail("cannot stat '%s': %v", from, cause(err))
			return err
		}
		if fi.IsDir() && !(o.has("r") || o.has("R") || o.has("a")) {
			t.fail("-r not specified; omitting directory '%s'", from)
			return errors.New("directory")
		}
		if was, err := os.Stat(to); o.has("u") && err == nil && !was.ModTime().Before(fi.ModTime()) {
			return nil
		}
		if fi.IsDir() || fi.Mode()&fs.ModeSymlink != 0 {
			err = t.copyTree(at, to, keep)
		} else {
			err = copyFile(at, to, keep)
		}
		if err != nil {
			t.fail("cannot copy '%s' to '%s': %v", from, said, cause(err))
		} else if o.has("v") {
			t.printf("'%s' -> '%s'\n", from, said)
		}
		return err
	})
}

func mv(t *tool) int {
	o := t.opts("fnvTt:ui", map[string]string{"force": "f", "no-clobber": "n", "verbose": "v", "target-directory=": "t", "no-target-directory": "T"})
	return t.moves(o, func(from, to, said string) error {
		at := t.path(from)
		_, err := os.Lstat(at)
		if err != nil {
			t.fail("cannot stat '%s': %v", from, cause(err))
			return err
		}
		if err = os.Rename(at, to); err != nil && filepath.VolumeName(at) != filepath.VolumeName(to) || err != nil && isCrossDevice(err) {
			if err = t.copyTree(at, to, true); err == nil {
				err = removeAll(at)
			}
		}
		if err != nil {
			t.fail("cannot move '%s' to '%s': %v", from, said, cause(err))
		} else if o.has("v") {
			t.printf("renamed '%s' -> '%s'\n", from, said)
		}
		return err
	})
}

func ln(t *tool) int {
	o := t.opts("sfnvrTt:", map[string]string{"symbolic": "s", "force": "f", "no-dereference": "n", "relative": "r"})
	if len(o.rest) == 1 {
		o.rest = append(o.rest, ".")
	}
	return t.moves(&opts{val: map[string]string{}, rest: o.rest}, func(from, to, said string) error {
		if o.has("f") {
			os.Remove(to)
		}
		var err error
		if o.has("s") {
			err = os.Symlink(native(from), to)
		} else {
			err = os.Link(t.path(from), to)
		}
		if err != nil {
			t.fail("failed to create link '%s': %v", said, cause(err))
		}
		return err
	})
}

func touch(t *tool) int {
	o := t.opts("acmd:t:r:", map[string]string{"date=": "d", "reference=": "r", "no-create": "c"})
	at := time.Now()
	if o.has("d") {
		var err error
		if at, err = parseDate(o.val["d"], at); err != nil {
			t.quit(1, "invalid date format '%s'", o.val["d"])
		}
	}
	if o.has("r") {
		fi, err := os.Stat(t.path(o.val["r"]))
		if err != nil {
			t.quit(1, "failed to get attributes of '%s': %v", o.val["r"], cause(err))
		}
		at = fi.ModTime()
	}
	code := 0
	for _, p := range o.rest {
		if _, err := os.Stat(t.path(p)); err != nil {
			if o.has("c") {
				continue
			}
			f, err := os.OpenFile(t.path(p), os.O_CREATE|os.O_WRONLY, 0o666)
			if err != nil {
				t.fail("cannot touch '%s': %v", p, cause(err))
				code = 1
				continue
			}
			f.Close()
		}
		if err := os.Chtimes(t.path(p), at, at); err != nil {
			t.fail("setting times of '%s': %v", p, cause(err))
			code = 1
		}
	}
	return code
}

// chmod: Windows keeps of a file's rights only whether it may be written to.
func chmod(t *tool) int {
	if !onWindows {
		t.args = slices.DeleteFunc(t.args, func(a string) bool { return a == "-R" })
	}
	var rest []string
	for _, a := range t.args {
		if a != "-R" && a != "-f" && a != "-v" {
			rest = append(rest, a)
		}
	}
	if len(rest) < 2 {
		t.quit(1, "missing operand")
	}
	code := 0
	for _, p := range rest[1:] {
		fi, err := os.Stat(t.path(p))
		if err != nil {
			t.fail("cannot access '%s': %v", p, cause(err))
			code = 1
			continue
		}
		mode := fi.Mode().Perm()
		if n, err := strconv.ParseUint(rest[0], 8, 32); err == nil {
			mode = fs.FileMode(n)
		} else {
			for _, part := range strings.Split(rest[0], ",") {
				i := strings.IndexAny(part, "+-=")
				if i < 0 {
					t.quit(1, "invalid mode: '%s'", rest[0])
				}
				var who, what fs.FileMode
				for c, m := range map[string]fs.FileMode{"u": 0o700, "g": 0o070, "o": 0o007} {
					if i == 0 || strings.Contains(part[:i], c) || strings.Contains(part[:i], "a") {
						who |= m
					}
				}
				for c, m := range map[string]fs.FileMode{"r": 0o444, "w": 0o222, "x": 0o111} {
					if strings.Contains(part[i+1:], c) {
						what |= m
					}
				}
				switch part[i] {
				case '+':
					mode |= who & what
				case '-':
					mode &^= who & what
				default:
					mode = mode&^who | who&what
				}
			}
		}
		if err := os.Chmod(t.path(p), mode); err != nil {
			t.fail("changing permissions of '%s': %v", p, cause(err))
			code = 1
		}
	}
	return code
}

func mktemp(t *tool) int {
	o := t.opts("dqtup:", map[string]string{"directory": "d", "tmpdir=": "p", "tmpdir": "p", "suffix=": "+suffix"})
	dir, name := os.TempDir(), "tmp.*"
	if o.val["p"] != "" {
		dir = t.path(o.val["p"])
	}
	if len(o.rest) > 0 {
		p := o.rest[0]
		i := strings.LastIndex(p, "XXX")
		if i < 0 {
			t.quit(1, "too few X's in template '%s'", p)
		}
		start := strings.LastIndexFunc(p[:i], func(r rune) bool { return r != 'X' }) + 1
		p = p[:start] + "*" + p[i+3:]
		if name = path.Base(slash(p)); !o.has("p") && !o.has("t") {
			dir = filepath.Dir(t.path(p))
		}
	}
	name += o.val["+suffix"]
	var at string
	var err error
	if o.has("d") {
		at, err = os.MkdirTemp(dir, name)
	} else {
		var f *os.File
		if f, err = os.CreateTemp(dir, name); err == nil {
			at = f.Name()
			f.Close()
		}
	}
	if err != nil {
		t.quit(1, "failed to create: %v", cause(err))
	}
	t.out.WriteString(slash(at) + "\n")
	return 0
}

func basename(t *tool) int {
	o := t.opts("as:z", map[string]string{"multiple": "a", "suffix=": "s"})
	names, suffix := o.rest, o.val["s"]
	if len(names) == 0 {
		t.quit(1, "missing operand")
	}
	if len(names) == 2 && !o.has("a") && !o.has("s") {
		names, suffix = names[:1], names[1]
	}
	for _, n := range names {
		b := path.Base(slash(n))
		if b != suffix {
			b = strings.TrimSuffix(b, suffix)
		}
		t.out.WriteString(b + "\n")
	}
	return 0
}

func dirname(t *tool) int {
	for _, n := range t.opts("z", nil).rest {
		t.out.WriteString(path.Dir(strings.TrimRight(slash(n), "/")) + "\n")
	}
	return 0
}

// realpath is readlink -f too.
func realpath(t *tool) int {
	o := t.opts("femnqsz", map[string]string{"canonicalize": "f", "relative-to=": "+to", "no-symlinks": "s"})
	code := 0
	for _, p := range o.rest {
		at := t.path(p)
		if t.name == "readlink" && !o.has("f") && !o.has("e") && !o.has("m") {
			to, err := os.Readlink(at)
			if err != nil {
				code = 1
				continue
			}
			t.out.WriteString(slash(to) + "\n")
			continue
		}
		if r, err := filepath.EvalSymlinks(at); err == nil && !o.has("s") {
			at = r
		} else if _, err2 := os.Stat(filepath.Dir(at)); err != nil && (err2 != nil || o.has("e")) && !o.has("m") {
			t.failed(p, err)
			code = 1
			continue
		}
		if to := o.val["+to"]; to != "" {
			from := t.path(to)
			if r, err := filepath.EvalSymlinks(from); err == nil && !o.has("s") {
				from = r
			}
			if r, err := filepath.Rel(from, at); err == nil {
				at = r
			}
		}
		t.out.WriteString(slash(filepath.Clean(at)) + "\n")
	}
	return code
}

func du(t *tool) int {
	o := t.opts("shkmacxbd:B:L", map[string]string{"summarize": "s", "human-readable": "h", "max-depth=": "d", "all": "a", "total": "c", "bytes": "b", "apparent-size": "+", "exclude=": "+exclude"})
	most := 1 << 30
	if o.has("d") {
		most = t.num(o.val["d"], "maximum depth")
	}
	if o.has("s") {
		most = 0
	}
	show := func(n int64, p string) {
		switch {
		case o.has("h"):
			t.printf("%s\t%s\n", sizes(n), p)
		case o.has("b"):
			t.printf("%d\t%s\n", n, p)
		case o.has("m"):
			t.printf("%d\t%s\n", (n+1<<20-1)>>20, p)
		default:
			t.printf("%d\t%s\n", (n+1023)/1024, p)
		}
	}
	code := 0
	var walk func(p, at string, fi fs.FileInfo, depth int) int64
	walk = func(p, at string, fi fs.FileInfo, depth int) int64 {
		if t.done() {
			return 0
		}
		n := fi.Size()
		if !o.has("b") {
			n = (n + 4095) / 4096 * 4096
		}
		if fi.IsDir() {
			if !o.has("b") {
				n = 4096
			}
			es, err := os.ReadDir(at)
			if err != nil {
				t.fail("cannot read directory '%s': %v", p, cause(err))
				code = 1
			}
			for _, e := range es {
				if x := o.val["+exclude"]; x != "" && globs(x, e.Name()) {
					continue
				}
				if fi, err := e.Info(); err == nil {
					n += walk(strings.TrimSuffix(p, "/")+"/"+e.Name(), filepath.Join(at, e.Name()), fi, depth+1)
				}
			}
		}
		if depth <= most && (fi.IsDir() || o.has("a") || depth == 0) {
			show(n, p)
		}
		return n
	}
	files := o.rest
	if len(files) == 0 {
		files = []string{"."}
	}
	var total int64
	for _, p := range files {
		fi, err := os.Lstat(t.path(p))
		if err != nil {
			t.fail("cannot access '%s': %v", p, cause(err))
			code = 1
			continue
		}
		total += walk(p, t.path(p), fi, 0)
	}
	if o.has("c") {
		show(total, "total")
	}
	return code
}

func stat(t *tool) int {
	o := t.opts("c:Lft", map[string]string{"format=": "c", "printf=": "+printf", "dereference": "L"})
	code := 0
	for _, p := range o.rest {
		at := t.path(p)
		fi, err := os.Lstat(at)
		if o.has("L") {
			fi, err = os.Stat(at)
		}
		if err != nil {
			t.fail("cannot statx '%s': %v", p, cause(err))
			code = 1
			continue
		}
		f, end := o.val["c"], "\n"
		if o.has("+printf") {
			f, end = unescape(o.val["+printf"]), ""
		} else if !o.has("c") {
			f = "  File: %n\n  Size: %s\t\t%F\nAccess: (%a/%A)\nModify: %y"
		}
		kind := "regular file"
		switch {
		case fi.IsDir():
			kind = "directory"
		case fi.Mode()&fs.ModeSymlink != 0:
			kind = "symbolic link"
		case fi.Size() == 0:
			kind = "regular empty file"
		}
		full := func(m time.Time) string { return m.Format("2006-01-02 15:04:05.000000000 -0700") }
		for i := 0; i < len(f); i++ {
			if f[i] != '%' || i+1 >= len(f) {
				t.out.WriteByte(f[i])
				continue
			}
			i++
			switch f[i] {
			case 'n':
				t.out.WriteString(p)
			case 'N':
				t.printf("'%s'", p)
			case 's':
				t.printf("%d", fi.Size())
			case 'b':
				t.printf("%d", (fi.Size()+4095)/4096*8)
			case 'B':
				t.out.WriteString("512")
			case 'F':
				t.out.WriteString(kind)
			case 'a':
				t.printf("%o", fi.Mode().Perm())
			case 'A':
				t.out.WriteString(modeOf(fi))
			case 'h':
				t.printf("%d", links(fi))
			case 'U', 'G', 'u', 'g':
				t.out.WriteByte('-')
			case 'y', 'x', 'z', 'w':
				t.out.WriteString(full(fi.ModTime()))
			case 'Y', 'X', 'Z', 'W':
				t.printf("%d", fi.ModTime().Unix())
			case '%':
				t.out.WriteByte('%')
			default:
				t.quit(1, "%%%c is not supported here", f[i])
			}
		}
		t.out.WriteString(end)
	}
	return code
}

func diff(t *tool) int {
	o := t.opts("uqrNbwBiEZU:c", map[string]string{"unified": "u", "unified=": "U", "brief": "q", "recursive": "r", "new-file": "N", "ignore-all-space": "w", "ignore-space-change": "b", "strip-trailing-cr": "+", "color": "+", "color=": "+", "exclude=": "+exclude"})
	if len(o.rest) != 2 {
		t.quit(2, "two files are needed")
	}
	ctx := 3
	if o.has("U") {
		ctx = t.num(o.val["U"], "context length")
	}
	unified := o.has("u") || o.has("U")
	code := 0
	read := func(p string) ([]string, bool, error) {
		f, err := t.open(p)
		if err != nil {
			if o.has("N") && errors.Is(err, fs.ErrNotExist) {
				return nil, false, nil
			}
			return nil, false, err
		}
		defer f.Close()
		b, err := io.ReadAll(f)
		s, _ := decode(b)
		if s == "" {
			return nil, false, err
		}
		ls := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
		if ls[len(ls)-1] == "" {
			ls = ls[:len(ls)-1]
		} else {
			ls[len(ls)-1] += "\n\\ No newline at end of file"
		}
		return ls, strings.IndexByte(s, 0) >= 0, err
	}
	squash := func(ls []string) []string {
		out := make([]string, len(ls))
		for i, s := range ls {
			if o.has("w") {
				s = strings.Join(strings.Fields(s), "")
			} else if o.has("b") {
				s = strings.TrimRight(strings.Join(strings.Fields(" "+s), " "), " ")
			}
			if o.has("i") {
				s = strings.ToLower(s)
			}
			out[i] = s
		}
		return out
	}
	var pair func(a, b, head string)
	pair = func(a, b, head string) {
		fa, ea := os.Stat(t.path(a))
		fb, eb := os.Stat(t.path(b))
		if ea == nil && eb == nil && fa.IsDir() && fb.IsDir() {
			names := map[string]int{}
			for i, d := range []string{a, b} {
				es, _ := os.ReadDir(t.path(d))
				for _, e := range es {
					if x := o.val["+exclude"]; x == "" || !globs(x, e.Name()) {
						names[e.Name()] |= 1 << i
					}
				}
			}
			keys := make([]string, 0, len(names))
			for n := range names {
				keys = append(keys, n)
			}
			slices.Sort(keys)
			for _, n := range keys {
				pa, pb := strings.TrimSuffix(a, "/")+"/"+n, strings.TrimSuffix(b, "/")+"/"+n
				switch {
				case names[n] != 3 && !o.has("N"):
					t.printf("Only in %s: %s\n", []string{"", a, b}[names[n]], n)
					code = max(code, 1)
				default:
					sub, _ := os.Stat(t.path(pa))
					if sub != nil && sub.IsDir() && !o.has("r") {
						t.printf("Common subdirectories: %s and %s\n", pa, pb)
						continue
					}
					pair(pa, pb, fmt.Sprintf("diff %s%s %s\n", strings.Join(append(flagsOf(t.args), ""), " "), pa, pb))
				}
			}
			return
		}
		x, bx, err := read(a)
		if err == nil {
			var y []string
			var by bool
			if y, by, err = read(b); err == nil {
				if slices.Equal(squash(x), squash(y)) {
					return
				}
				code = max(code, 1)
				if o.has("q") || bx || by {
					kind := "Files"
					if bx || by {
						kind = "Binary files"
					}
					t.printf("%s %s and %s differ\n", kind, a, b)
					return
				}
				t.out.WriteString(head)
				t.writeDiff(a, b, x, y, squash, unified, ctx)
				return
			}
			a = b
		}
		t.failed(a, err)
		code = 2
	}
	pair(o.rest[0], o.rest[1], "")
	return code
}

func flagsOf(args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") && a != "-" {
			out = append(out, a)
		}
	}
	return out
}

func (t *tool) writeDiff(a, b string, x, y []string, squash func([]string) []string, unified bool, ctx int) {
	ds := diffs(squash(x), squash(y))
	// The lines as they were, not squashed; and each one's place in both.
	type line struct {
		op   byte
		i, j int
	}
	ls := make([]line, len(ds))
	i, j := 0, 0
	for n, d := range ds {
		ls[n] = line{d[0], i, j}
		if d[0] != '+' {
			i++
		}
		if d[0] != '-' {
			j++
		}
	}
	text := func(l line) string {
		if l.op == '+' {
			return y[l.j]
		}
		return x[l.i]
	}
	if unified {
		stamp := func(p string) string {
			if fi, err := os.Stat(t.path(p)); err == nil {
				return p + "\t" + fi.ModTime().Format("2006-01-02 15:04:05.000000000 -0700")
			}
			return p
		}
		t.printf("--- %s\n+++ %s\n", stamp(a), stamp(b))
	} else {
		ctx = 0
	}
	for n := 0; n < len(ls); {
		if ls[n].op == ' ' {
			n++
			continue
		}
		from, to := max(0, n-ctx), n
		for m := n; m < len(ls) && m <= to+2*ctx+1; m++ {
			if ls[m].op != ' ' {
				to = m
			}
		}
		end := min(len(ls), to+ctx+1)
		na, nb := 0, 0
		for _, l := range ls[from:end] {
			na += b2i(l.op != '+')
			nb += b2i(l.op != '-')
		}
		ia, ib := ls[from].i+1, ls[from].j+1
		if unified {
			at := func(i, n int) string {
				switch n {
				case 0:
					return fmt.Sprintf("%d,0", i-1)
				case 1:
					return strconv.Itoa(i)
				}
				return fmt.Sprintf("%d,%d", i, n)
			}
			t.printf("@@ -%s +%s @@\n", at(ia, na), at(ib, nb))
			for _, l := range ls[from:end] {
				t.out.WriteString(string(l.op) + text(l) + "\n")
			}
		} else {
			at := func(i, n int) string {
				if n == 0 {
					return strconv.Itoa(i - 1)
				}
				if n == 1 {
					return strconv.Itoa(i)
				}
				return fmt.Sprintf("%d,%d", i, i+n-1)
			}
			op := "c"
			if na == 0 {
				op = "a"
			} else if nb == 0 {
				op = "d"
			}
			t.printf("%s%s%s\n", at(ia, na), op, at(ib, nb))
			for _, l := range ls[from:end] {
				if l.op == '-' {
					t.out.WriteString("< " + text(l) + "\n")
				}
			}
			if op == "c" {
				t.out.WriteString("---\n")
			}
			for _, l := range ls[from:end] {
				if l.op == '+' {
					t.out.WriteString("> " + text(l) + "\n")
				}
			}
		}
		n = end
	}
}

func cmpFiles(t *tool) int {
	o := t.opts("s", map[string]string{"silent": "s", "quiet": "s"})
	if len(o.rest) != 2 {
		t.quit(2, "two files are needed")
	}
	var b [2][]byte
	for i, p := range o.rest {
		f, err := t.open(p)
		if err != nil {
			t.failed(p, err)
			return 2
		}
		b[i], _ = io.ReadAll(f)
		f.Close()
	}
	line := 1
	for i := range min(len(b[0]), len(b[1])) {
		if b[0][i] != b[1][i] {
			if !o.has("s") {
				t.printf("%s %s differ: byte %d, line %d\n", o.rest[0], o.rest[1], i+1, line)
			}
			return 1
		}
		line += b2i(b[0][i] == '\n')
	}
	if len(b[0]) != len(b[1]) {
		if !o.has("s") {
			t.fail("EOF on %s", o.rest[b2i(len(b[1]) < len(b[0]))])
		}
		return 1
	}
	return 0
}
