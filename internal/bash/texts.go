package bash

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func cat(t *tool) int {
	o := t.opts("nbAvetTEsu", map[string]string{"number": "n", "show-all": "A", "number-nonblank": "b", "squeeze-blank": "s", "show-ends": "E", "show-tabs": "T"})
	marks := len(o.all) > 0 && !(len(o.all) == 1 && o.has("u"))
	n, blank := 0, false
	return t.each(o.rest, func(_ string, r io.Reader) {
		if !marks {
			// To a file, the bytes; to a reader, text (UTF-16 is known by its mark).
			b := bufio.NewReaderSize(r, 64<<10)
			if head, _ := b.Peek(2); !isFile(t.hc.Stdout) && len(head) == 2 && (head[0] == 0xFF && head[1] == 0xFE || head[0] == 0xFE && head[1] == 0xFF) {
				all, _ := io.ReadAll(b)
				s, _ := decode(all)
				t.out.WriteString(s)
				return
			}
			for {
				if b.Buffered() == 0 {
					t.out.Flush()
				}
				if _, err := b.Peek(1); err != nil {
					return
				}
				p, _ := b.Peek(b.Buffered())
				t.out.Write(p)
				b.Discard(len(p))
			}
		}
		for l := t.lines(r); ; {
			s, ok := l.next()
			if !ok {
				return
			}
			if o.has("s") && s == "" && blank {
				continue
			}
			blank = s == ""
			end := l.eol
			if o.has("A") || o.has("v") || o.has("e") || o.has("t") {
				var b strings.Builder
				for i := 0; i < len(s); i++ {
					switch c := s[i]; {
					case c == '\t':
						b.WriteByte(c)
					case c < 32:
						b.WriteString("^" + string(rune(c+64)))
					case c == 127:
						b.WriteString("^?")
					case c >= 128+32:
						b.WriteString("M-" + string(rune(c-128)))
					case c >= 128:
						b.WriteString("M-^" + string(rune(c-128+64)))
					default:
						b.WriteByte(c)
					}
				}
				s = b.String()
				if end == "\r\n" {
					s, end = s+"^M", "\n"
				}
			}
			if o.has("A") || o.has("T") || o.has("t") {
				s = strings.ReplaceAll(s, "\t", "^I")
			}
			if (o.has("A") || o.has("E") || o.has("e")) && end != "" {
				s += "$"
			}
			if o.has("n") && !o.has("b") || o.has("b") && !blank {
				n++
				s = fmt.Sprintf("%6d\t%s", n, s)
			}
			t.out.WriteString(s + end)
		}
	})
}

// some is head and tail: -n and -c, and the names of several files.
func some(t *tool, few func(r io.Reader, n int64, sign byte, bytes bool)) int {
	t.args = count(t.args, "n", "ncs")
	o := t.opts("n:c:qvfFs:", map[string]string{"lines=": "n", "bytes=": "c", "quiet": "q", "silent": "q", "verbose": "v", "follow": "f"})
	v, bytes := "10", false
	for _, x := range o.all {
		if x.name == "n" || x.name == "c" {
			v, bytes = x.val, x.name == "c"
		}
	}
	sign := byte(0)
	if v != "" && (v[0] == '-' || v[0] == '+') {
		sign, v = v[0], v[1:]
	}
	n, ok := size(v)
	if !ok {
		t.quit(1, "invalid number of lines: '%s'", v)
	}
	first := true
	return t.each(o.rest, func(name string, r io.Reader) {
		if (len(o.rest) > 1 || o.has("v")) && !o.has("q") {
			if !first {
				t.out.WriteString("\n")
			}
			t.printf("==> %s <==\n", strings.Replace(name, "-", "standard input", b2i(name == "-")))
		}
		first = false
		few(r, n, sign, bytes)
	})
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func head(t *tool) int {
	return some(t, func(r io.Reader, n int64, sign byte, bytes bool) {
		if bytes {
			if sign == '-' {
				b, _ := io.ReadAll(r)
				t.out.Write(b[:max(0, int64(len(b))-n)])
				return
			}
			io.CopyN(t.out, r, n)
			return
		}
		var held []string // the last n, with sign -: written only once more come
		for l := t.lines(r); sign == '-' || n > 0; {
			s, ok := l.next()
			if !ok {
				return
			}
			if s += l.eol; sign != '-' {
				t.out.WriteString(s)
				n--
				continue
			}
			if held = append(held, s); int64(len(held)) > n {
				t.out.WriteString(held[0])
				held = held[1:]
			}
		}
	})
}

func tail(t *tool) int {
	return some(t, func(r io.Reader, n int64, sign byte, bytes bool) {
		if bytes {
			b, _ := io.ReadAll(r)
			if sign == '+' {
				t.out.Write(b[min(int64(len(b)), max(0, n-1)):])
				return
			}
			t.out.Write(b[max(0, int64(len(b))-n):])
			return
		}
		var last []string
		l := t.lines(r)
		for i := int64(1); ; i++ {
			s, ok := l.next()
			if !ok {
				break
			}
			switch {
			case sign == '+':
				if i >= n {
					t.out.WriteString(s + l.eol)
				}
			case n > 0:
				if last = append(last, s+l.eol); int64(len(last)) > n {
					last = last[1:]
				}
			}
		}
		for _, s := range last {
			t.out.WriteString(s)
		}
	})
}

// span is one of cut's a-b, from 1; to 0 is the end.
type span struct{ from, to int }

func spans(t *tool, s string) []span {
	var out []span
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		a, b, ranged := strings.Cut(f, "-")
		x := span{1, 0}
		if a != "" {
			x.from = t.num(a, "range")
		}
		if b != "" {
			x.to = t.num(b, "range")
		} else if !ranged {
			x.to = x.from
		}
		if x.from < 1 || a == "" && b == "" {
			t.quit(1, "invalid range: %s", f)
		}
		out = append(out, x)
	}
	return out
}

func in(sp []span, i int) bool {
	for _, s := range sp {
		if i >= s.from && (s.to == 0 || i <= s.to) {
			return true
		}
	}
	return false
}

func cut(t *tool) int {
	o := t.opts("c:b:d:f:sn", map[string]string{"characters=": "c", "bytes=": "b", "delimiter=": "d", "fields=": "f", "only-delimited": "s", "complement": "+not", "output-delimiter=": "+out"})
	list, fields := o.val["c"]+o.val["b"], o.has("f")
	if fields {
		list = o.val["f"]
	}
	if list == "" {
		t.quit(1, "you must specify a list of bytes, characters, or fields")
	}
	sp, not := spans(t, list), o.has("+not")
	d := "\t"
	if o.has("d") {
		d = o.val["d"]
	}
	od := d
	if o.has("+out") {
		od = o.val["+out"]
	}
	return t.each(o.rest, func(_ string, r io.Reader) {
		for l := t.lines(r); ; {
			s, ok := l.next()
			if !ok {
				return
			}
			if !fields {
				i := 0
				for _, c := range s {
					if i++; in(sp, i) != not {
						t.out.WriteRune(c)
					}
				}
				t.out.WriteByte('\n')
				continue
			}
			fs := strings.Split(s, d)
			if len(fs) == 1 {
				if !o.has("s") {
					t.out.WriteString(s + "\n")
				}
				continue
			}
			n := 0
			for i, f := range fs {
				if in(sp, i+1) != not {
					if n++; n > 1 {
						t.out.WriteString(od)
					}
					t.out.WriteString(f)
				}
			}
			t.out.WriteByte('\n')
		}
	})
}

func (t *tool) all(files []string) (ls []string, code int) {
	code = t.each(files, func(_ string, r io.Reader) {
		for l := t.lines(r); ; {
			s, ok := l.next()
			if !ok {
				return
			}
			ls = append(ls, s)
		}
	})
	return ls, code
}

// key is one of sort's -k: a field and a letter in it, from and to.
type key struct {
	f1, c1, f2, c2 int
	flags          string
}

func parseKey(t *tool, s string) key {
	k := key{f1: 1}
	part := func(s string) (f, c int) {
		i := strings.IndexFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
		if i >= 0 {
			k.flags += s[i:]
			s = s[:i]
		}
		a, b, _ := strings.Cut(s, ".")
		f = t.num(a, "field number")
		if b != "" {
			c = t.num(b, "character offset")
		}
		return f, c
	}
	a, b, two := strings.Cut(s, ",")
	k.f1, k.c1 = part(a)
	if two {
		k.f2, k.c2 = part(b)
	}
	return k
}

func (k key) of(s, sep string) string {
	at := func(n int) (from, to int) { // field n, from 1, blanks before it with it
		if sep != "" {
			p := 0
			for ; n > 1; n-- {
				i := strings.Index(s[p:], sep)
				if i < 0 {
					return len(s), len(s)
				}
				p += i + len(sep)
			}
			if i := strings.Index(s[p:], sep); i >= 0 {
				return p, p + i
			}
			return p, len(s)
		}
		p := 0
		for {
			from = p
			for p < len(s) && (s[p] == ' ' || s[p] == '\t') {
				p++
			}
			for p < len(s) && s[p] != ' ' && s[p] != '\t' {
				p++
			}
			if n--; n == 0 || p >= len(s) {
				if n > 0 {
					return len(s), len(s)
				}
				return from, p
			}
		}
	}
	from, _ := at(k.f1)
	if strings.Contains(k.flags, "b") {
		for from < len(s) && (s[from] == ' ' || s[from] == '\t') {
			from++
		}
	}
	if k.c1 > 0 {
		from = min(len(s), from+k.c1-1)
	}
	to := len(s)
	if k.f2 > 0 {
		a, b := at(k.f2)
		if to = b; k.c2 > 0 {
			to = min(len(s), a+k.c2)
		}
	}
	return s[from:max(from, to)]
}

// number is the number s begins with, 0 if with none.
func number(s string) float64 { n, _ := leading(s); return n }

func leading(s string) (n float64, rest string) {
	s = strings.TrimLeft(s, " \t")
	i, dot := 0, false
	for ; i < len(s); i++ {
		if s[i] == '.' && !dot {
			dot = true
		} else if !(s[i] >= '0' && s[i] <= '9' || i == 0 && s[i] == '-') {
			break
		}
	}
	n, _ = strconv.ParseFloat(strings.TrimSuffix(s[:i], "."), 64)
	return n, s[i:]
}

// human is a size as du -h writes it (2M).
func human(s string) float64 {
	n, rest := leading(s)
	if rest == "" {
		return n
	}
	if i := strings.IndexByte("KMGTPE", strings.Replace(rest[:1], "k", "K", 1)[0]); i >= 0 {
		n *= math.Pow(1024, float64(i+1))
	}
	return n
}

// versions compares as sort -V: runs of digits by their number.
func versions(a, b string) int {
	digits := func(s string) int {
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return i
	}
	for a != "" && b != "" {
		if x, y := digits(a), digits(b); x > 0 && y > 0 {
			p, q := strings.TrimLeft(a[:x], "0"), strings.TrimLeft(b[:y], "0")
			if c := cmp.Or(cmp.Compare(len(p), len(q)), strings.Compare(p, q)); c != 0 {
				return c
			}
			a, b = a[x:], b[y:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func compare(a, b, flags string) int {
	c := 0
	switch {
	case strings.Contains(flags, "n") || strings.Contains(flags, "g"):
		c = cmp.Compare(number(a), number(b))
	case strings.Contains(flags, "h"):
		c = cmp.Compare(human(a), human(b))
	case strings.Contains(flags, "V"):
		c = versions(a, b)
	case strings.Contains(flags, "f"):
		c = strings.Compare(strings.ToUpper(a), strings.ToUpper(b))
	default:
		c = strings.Compare(a, b)
	}
	if strings.Contains(flags, "r") {
		c = -c
	}
	return c
}

func sorted(t *tool) int {
	o := t.opts("nrubfghVsdiMCcmk:t:o:S:T:z", map[string]string{"numeric-sort": "n", "reverse": "r", "unique": "u", "key=": "k", "field-separator=": "t", "human-numeric-sort": "h", "version-sort": "V", "ignore-case": "f", "stable": "s", "output=": "o", "general-numeric-sort": "g", "parallel=": "+"})
	flags := ""
	for _, f := range "nrgfhVb" {
		if o.has(string(f)) {
			flags += string(f)
		}
	}
	var keys []key
	for _, x := range o.all {
		if x.name == "k" {
			k := parseKey(t, x.val)
			if k.flags == "" {
				k.flags = flags
			}
			keys = append(keys, k)
		}
	}
	sep := o.val["t"]
	if sep == `\t` {
		sep = "\t"
	}
	ls, code := t.all(o.rest)
	by := func(a, b string) int {
		if keys == nil {
			if strings.Contains(flags, "b") {
				a, b = strings.TrimLeft(a, " \t"), strings.TrimLeft(b, " \t")
			}
			return compare(a, b, flags)
		}
		for _, k := range keys {
			if c := compare(k.of(a, sep), k.of(b, sep), k.flags); c != 0 {
				return c
			}
		}
		return 0
	}
	if o.has("c") || o.has("C") {
		if !slices.IsSortedFunc(ls, by) {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(ls, func(a, b string) int {
		c := by(a, b)
		if c == 0 && !o.has("s") && !o.has("u") {
			if c = strings.Compare(a, b); o.has("r") {
				c = -c
			}
		}
		return c
	})
	if o.has("u") {
		ls = slices.CompactFunc(ls, func(a, b string) bool { return by(a, b) == 0 })
	}
	if p := o.val["o"]; p != "" {
		if err := os.WriteFile(t.path(p), []byte(strings.Join(append(ls, ""), "\n")), 0o666); err != nil {
			t.failed(p, err)
			return 2
		}
		return code
	}
	for _, s := range ls {
		t.out.WriteString(s + "\n")
	}
	return 2 * code
}

func uniq(t *tool) int {
	o := t.opts("cdDuif:s:w:", map[string]string{"count": "c", "repeated": "d", "unique": "u", "ignore-case": "i", "skip-fields=": "f", "skip-chars=": "s"})
	last, n, any := "", 0, false
	key := func(s string) string {
		for i := t.num(cmpOr(o.val["f"], "0"), "number"); i > 0; i-- {
			s = strings.TrimLeft(s, " \t")
			if j := strings.IndexAny(s, " \t"); j >= 0 {
				s = s[j:]
			} else {
				s = ""
			}
		}
		s = s[min(len(s), t.num(cmpOr(o.val["s"], "0"), "number")):]
		if o.has("i") {
			s = strings.ToLower(s)
		}
		return s
	}
	put := func() {
		if !any || o.has("d") && n < 2 || o.has("u") && n > 1 {
			return
		}
		if o.has("c") {
			t.printf("%7d ", n)
		}
		t.out.WriteString(last + "\n")
	}
	return t.each(o.rest[:min(1, len(o.rest))], func(_ string, r io.Reader) {
		for l := t.lines(r); ; {
			s, ok := l.next()
			if !ok {
				break
			}
			if any && key(s) == key(last) {
				n++
				continue
			}
			put()
			last, n, any = s, 1, true
		}
		put()
	})
}

func wc(t *tool) int {
	o := t.opts("lwcmL", map[string]string{"lines": "l", "words": "w", "bytes": "c", "chars": "m", "max-line-length": "L"})
	want := []string{}
	for _, f := range []string{"l", "w", "m", "c", "L"} {
		if o.has(f) || len(o.all) == 0 && strings.Contains("lwc", f) {
			want = append(want, f)
		}
	}
	type row struct {
		n    map[string]int
		name string
	}
	var rows []row
	total := map[string]int{}
	code := t.each(o.rest, func(name string, r io.Reader) {
		n := map[string]int{}
		br, word, width := bufio.NewReaderSize(r, 64<<10), false, 0
		for {
			c, size, err := br.ReadRune()
			if err != nil {
				break
			}
			n["c"] += size
			n["m"]++
			switch c {
			case '\n':
				n["l"]++
				n["L"], width = max(n["L"], width), 0
				word = false
				continue
			case ' ', '\t', '\r', '\v', '\f':
				word = false
			default:
				if !word {
					n["w"]++
				}
				word = true
			}
			width++
		}
		n["L"] = max(n["L"], width)
		for k, v := range n {
			total[k] += v
		}
		rows = append(rows, row{n, name})
	})
	if len(o.rest) > 1 {
		rows = append(rows, row{total, "total"})
	}
	width := 1
	if len(rows) > 1 || len(want) > 1 {
		width = max(1, len(strconv.Itoa(max(total["c"], total["l"]))))
		if len(o.rest) == 0 {
			width = 7
		}
	}
	for _, r := range rows {
		for i, w := range want {
			if i > 0 {
				t.out.WriteByte(' ')
			}
			t.printf("%*d", width, r.n[w])
		}
		if len(o.rest) > 0 {
			t.out.WriteString(" " + r.name)
		}
		t.out.WriteByte('\n')
	}
	return code
}

// letters is tr's set: ranges, [:classes:], \n and the like.
func letters(t *tool, s string) []rune {
	var out []rune
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		if c == '[' && i+1 < len(r) && r[i+1] == ':' {
			if name, _, ok := strings.Cut(string(r[i+2:]), ":]"); ok {
				for x := rune(0); x < 256; x++ {
					if classed(name, x) {
						out = append(out, x)
					}
				}
				i += utf8.RuneCountInString(name) + 3
				continue
			}
		}
		if c == '\\' && i+1 < len(r) {
			i++
			switch c = r[i]; c {
			case 'n':
				c = '\n'
			case 't':
				c = '\t'
			case 'r':
				c = '\r'
			case '0', '1', '2', '3', '4', '5', '6', '7':
				j := i
				for c = 0; j < len(r) && j < i+3 && r[j] >= '0' && r[j] <= '7'; j++ {
					c = c*8 + r[j] - '0'
				}
				i = j - 1
			}
		}
		if i+2 < len(r) && r[i+1] == '-' {
			if r[i+2] < c {
				t.quit(1, "range-endpoints of '%c-%c' are in reverse collating sequence order", c, r[i+2])
			}
			for ; c <= r[i+2]; c++ {
				out = append(out, c)
			}
			i += 2
			continue
		}
		out = append(out, c)
	}
	return out
}

func classed(name string, x rune) bool {
	up, low, dig := x >= 'A' && x <= 'Z', x >= 'a' && x <= 'z', x >= '0' && x <= '9'
	switch name {
	case "alnum":
		return up || low || dig
	case "alpha":
		return up || low
	case "digit":
		return dig
	case "upper":
		return up
	case "lower":
		return low
	case "space":
		return x == ' ' || x >= 9 && x <= 13
	case "blank":
		return x == ' ' || x == '\t'
	case "cntrl":
		return x < 32 || x == 127
	case "print":
		return x >= 32 && x < 127
	case "graph":
		return x > 32 && x < 127
	case "punct":
		return x > 32 && x < 127 && !up && !low && !dig
	case "xdigit":
		return dig || x|0x20 >= 'a' && x|0x20 <= 'f' && (up || low)
	}
	return false
}

func tr(t *tool) int {
	o := t.opts("cCdst", map[string]string{"complement": "c", "delete": "d", "squeeze-repeats": "s", "truncate-set1": "t"})
	if len(o.rest) == 0 {
		t.quit(1, "missing operand")
	}
	set := letters(t, o.rest[0])
	var to []rune
	if len(o.rest) > 1 {
		to = letters(t, o.rest[1])
	}
	from := map[rune]int{}
	for i, c := range set {
		from[c] = i
	}
	not := o.has("c") || o.has("C")
	squeeze := map[rune]bool{}
	last := to
	if last == nil || o.has("d") && len(o.rest) == 1 {
		last = set
	}
	for _, c := range last {
		squeeze[c] = true
	}
	prev := rune(-1)
	r := bufio.NewReaderSize(t.in, 64<<10)
	for {
		if r.Buffered() == 0 {
			t.out.Flush()
		}
		c, size, err := r.ReadRune()
		if err != nil {
			return 0
		}
		raw := c == utf8.RuneError && size == 1
		i, hit := from[c]
		if hit = hit != not; hit {
			if o.has("d") {
				continue
			}
			if len(to) > 0 {
				if not {
					i = len(to) - 1
				}
				c, raw = to[min(i, len(to)-1)], false
			}
		}
		if o.has("s") && c == prev && (squeeze[c] != (not && to == nil)) {
			continue
		}
		if prev = c; raw {
			r.UnreadRune()
			b, _ := r.ReadByte()
			t.out.WriteByte(b)
			continue
		}
		t.out.WriteRune(c)
	}
}

func tac(t *tool) int {
	o := t.opts("", nil)
	return t.each(o.rest, func(_ string, r io.Reader) {
		var ls []string
		for l := t.lines(r); ; {
			s, ok := l.next()
			if !ok {
				break
			}
			ls = append(ls, s)
		}
		for i := len(ls) - 1; i >= 0; i-- {
			t.out.WriteString(ls[i] + "\n")
		}
	})
}

func rev(t *tool) int {
	ls, code := t.all(t.opts("", nil).rest)
	for _, s := range ls {
		r := []rune(s)
		slices.Reverse(r)
		t.out.WriteString(string(r) + "\n")
	}
	return code
}

func nl(t *tool) int {
	o := t.opts("b:w:s:v:n:", map[string]string{"body-numbering=": "b", "number-width=": "w", "number-separator=": "s", "starting-line-number=": "v"})
	n, width, sep := t.num(cmpOr(o.val["v"], "1"), "line number"), t.num(cmpOr(o.val["w"], "6"), "width"), "\t"
	if o.has("s") {
		sep = o.val["s"]
	}
	ls, code := t.all(o.rest)
	for _, s := range ls {
		if s == "" && o.val["b"] != "a" {
			t.printf("%*s\n", width+len(sep), "")
			continue
		}
		t.printf("%*d%s%s\n", width, n, sep, s)
		n++
	}
	return code
}

func paste(t *tool) int {
	o := t.opts("sd:", map[string]string{"serial": "s", "delimiters=": "d"})
	ds := []string{"\t"}
	if o.has("d") {
		ds = nil
		for _, r := range unescape(o.val["d"]) {
			ds = append(ds, string(r))
		}
		if ds == nil {
			ds = []string{""}
		}
	}
	files := o.rest
	if len(files) == 0 {
		files = []string{"-"}
	}
	if o.has("s") {
		code := 0
		for _, p := range files {
			ls, c := t.all([]string{p})
			code |= c
			for i, s := range ls {
				if i > 0 {
					t.out.WriteString(ds[(i-1)%len(ds)])
				}
				t.out.WriteString(s)
			}
			t.out.WriteString("\n")
		}
		return code
	}
	var ls []*lines
	stdin := t.lines(t.in)
	for _, p := range files {
		if p == "-" {
			ls = append(ls, stdin)
			continue
		}
		f, err := t.open(p)
		if err != nil {
			t.failed(p, err)
			return 1
		}
		defer f.Close()
		ls = append(ls, t.lines(f))
	}
	for {
		row, any := make([]string, len(ls)), false
		for i, l := range ls {
			s, ok := l.next()
			row[i], any = s, any || ok
		}
		if !any {
			return 0
		}
		for i, s := range row {
			if i > 0 {
				t.out.WriteString(ds[(i-1)%len(ds)])
			}
			t.out.WriteString(s)
		}
		t.out.WriteString("\n")
	}
}

func comm(t *tool) int {
	o := t.opts("123", nil)
	if len(o.rest) != 2 {
		t.quit(1, "two files are needed")
	}
	a, c1 := t.all(o.rest[:1])
	b, c2 := t.all(o.rest[1:])
	put := func(col int, s string) {
		if o.has(strconv.Itoa(col)) {
			return
		}
		for i := 1; i < col; i++ {
			if !o.has(strconv.Itoa(i)) {
				t.out.WriteByte('\t')
			}
		}
		t.out.WriteString(s + "\n")
	}
	for len(a) > 0 || len(b) > 0 {
		switch {
		case len(b) == 0 || len(a) > 0 && a[0] < b[0]:
			put(1, a[0])
			a = a[1:]
		case len(a) == 0 || b[0] < a[0]:
			put(2, b[0])
			b = b[1:]
		default:
			put(3, a[0])
			a, b = a[1:], b[1:]
		}
	}
	return c1 | c2
}

func tee(t *tool) int {
	o := t.opts("ai", map[string]string{"append": "a"})
	ws := []io.Writer{t.out}
	code := 0
	for _, p := range o.rest {
		mode := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if o.has("a") {
			mode = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		}
		f, err := os.OpenFile(t.path(p), mode, 0o666)
		if err != nil {
			t.failed(p, err)
			code = 1
			continue
		}
		defer f.Close()
		ws = append(ws, f)
	}
	b := make([]byte, 32<<10)
	for {
		n, err := t.in.Read(b)
		for _, w := range ws {
			w.Write(b[:n])
		}
		t.out.Flush()
		if err != nil {
			return code
		}
	}
}

// diffs is the lines of b against a's: ' ' kept, '-' gone, '+' new (Myers).
func diffs(a, b []string) []string {
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	end := 0
	for end < len(a)-head && end < len(b)-head && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	x, y := a[head:len(a)-end], b[head:len(b)-end]
	n, m := len(x), len(y)
	var out []string
	for _, s := range a[:head] {
		out = append(out, " "+s)
	}
	most := n + m
	v := map[int]int{1: 0}
	var trace []map[int]int
	var mid []string
search:
	for d := 0; d <= most; d++ {
		was := make(map[int]int, len(v))
		for k, p := range v {
			was[k] = p
		}
		trace = append(trace, was)
		for k := -d; k <= d; k += 2 {
			i := v[k-1] + 1
			if k == -d || k != d && v[k-1] < v[k+1] {
				i = v[k+1]
			}
			j := i - k
			for i < n && j < m && x[i] == y[j] {
				i, j = i+1, j+1
			}
			v[k] = i
			if i >= n && j >= m {
				break search
			}
		}
	}
	i, j := n, m
	for d := len(trace) - 1; d >= 0 && (i > 0 || j > 0); d-- {
		v, k := trace[d], i-j
		pk := k - 1
		if k == -d || k != d && v[k-1] < v[k+1] {
			pk = k + 1
		}
		pi := v[pk]
		pj := pi - pk
		for i > pi && j > pj && i > 0 && j > 0 {
			i, j = i-1, j-1
			mid = append(mid, " "+x[i])
		}
		if d > 0 {
			if pk == k+1 {
				j--
				mid = append(mid, "+"+y[j])
			} else {
				i--
				mid = append(mid, "-"+x[i])
			}
		}
	}
	slices.Reverse(mid)
	// What is gone comes before what is new, in each run of changes.
	for i := 0; i < len(mid); {
		j := i
		for j < len(mid) && mid[j][0] != ' ' {
			j++
		}
		slices.SortStableFunc(mid[i:j], func(a, b string) int { return cmp.Compare(b[0], a[0]) })
		i = j + 1
	}
	out = append(out, mid...)
	for _, s := range a[len(a)-end:] {
		out = append(out, " "+s)
	}
	return out
}
