package bash

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// addr is a sed address: a line, $ (last), a pattern, first~step, or as a second one +n, ~n.
type addr struct {
	line, step int
	kind       byte // 'n' line, '$', '/', '~', '+', '%' (~n as a second)
	re         *regexp.Regexp
}

type sedCmd struct {
	a, b   *addr
	not    bool
	on     bool // within its range
	until  int  // the line its range ends at, 0 by b's pattern
	name   byte
	text   string // a i c; the file of r w; the label of b t T
	jump   int    // { past its }, b t T to their label
	re     *regexp.Regexp
	repl   []piece
	global bool
	print  bool
	nth    int
	file   *bufio.Writer
	from   []rune
	to     []rune
	code   int
}

// piece of s's replacement: text, or a group (n, -1 none), or a case change (\U \L \u \l \E).
type piece struct {
	text  string
	group int
	fold  byte
}

type sedParser struct {
	t      *tool
	s      string
	i      int
	kind   kind
	cmds   []*sedCmd
	open   []int
	labels map[string]int
	files  map[string]*bufio.Writer
	last   *regexp.Regexp
}

func (p *sedParser) fail(f string, a ...any) {
	p.t.quit(1, "-e expression #1, char %d: %s", p.i, fmt.Sprintf(f, a...))
}

func (p *sedParser) space(marks string) {
	for p.i < len(p.s) && strings.IndexByte(marks, p.s[p.i]) >= 0 {
		p.i++
	}
}

func (p *sedParser) number() (int, bool) {
	j := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	n, err := strconv.Atoi(p.s[j:p.i])
	return n, err == nil
}

// until reads up to end, which a \ keeps; \end is end itself.
func (p *sedParser) until(end byte, class bool) string {
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '\\' && p.i+1 < len(p.s):
			if p.s[p.i+1] == end && end != '\\' {
				if class && strings.IndexByte(`|+?(){}.*[]^$`, end) >= 0 && p.kind == extended {
					b.WriteByte('\\') // it stays a letter, no mark
				}
				b.WriteByte(end)
			} else {
				b.WriteString(p.s[p.i : p.i+2])
			}
			p.i += 2
			continue
		case class && c == '[':
			if e := classEnd(p.s, p.i); e > p.i+1 && p.s[e-1] == ']' {
				b.WriteString(p.s[p.i:e])
				p.i = e
				continue
			}
		case c == end:
			p.i++
			return b.String()
		case c == '\n' && class:
			p.fail("unterminated address regex")
		}
		b.WriteByte(c)
		p.i++
	}
	p.fail("unterminated `%c' command", end)
	return ""
}

func (p *sedParser) regex(s, flags string) *regexp.Regexp {
	if s == "" {
		return nil // the last one used
	}
	re, _, err := compile(s, p.kind, "s"+flags)
	if err != nil {
		p.fail("%v", err)
	}
	return re
}

func (p *sedParser) address(second bool) *addr {
	if p.i >= len(p.s) {
		return nil
	}
	switch c := p.s[p.i]; {
	case c >= '0' && c <= '9':
		n, _ := p.number()
		if p.i < len(p.s) && p.s[p.i] == '~' && !second {
			p.i++
			step, _ := p.number()
			return &addr{kind: '~', line: n, step: step}
		}
		return &addr{kind: 'n', line: n}
	case c == '$':
		p.i++
		return &addr{kind: '$'}
	case c == '/' || c == '\\':
		p.i++
		end := byte('/')
		if c == '\\' {
			end = p.s[p.i]
			p.i++
		}
		s := p.until(end, true)
		flags := ""
		for p.i < len(p.s) && (p.s[p.i] == 'I' || p.s[p.i] == 'M') {
			flags += strings.ToLower(strings.ReplaceAll(p.s[p.i:p.i+1], "I", "i"))
			p.i++
		}
		return &addr{kind: '/', re: p.regex(s, flags)}
	case second && (c == '+' || c == '~'):
		p.i++
		n, _ := p.number()
		if c == '~' {
			c = '%'
		}
		return &addr{kind: c, line: n}
	}
	return nil
}

func (p *sedParser) parse() {
	for {
		p.space(" \t\n;")
		if p.i >= len(p.s) {
			break
		}
		if p.s[p.i] == '#' {
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
			continue
		}
		c := &sedCmd{a: p.address(false)}
		p.space(" \t")
		if c.a != nil && p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
			p.space(" \t")
			if c.b = p.address(true); c.b == nil {
				p.fail("unexpected `,'")
			}
			p.space(" \t")
		}
		for p.i < len(p.s) && p.s[p.i] == '!' {
			c.not = true
			p.i++
			p.space(" \t")
		}
		if p.i >= len(p.s) {
			p.fail("missing command")
		}
		c.name = p.s[p.i]
		p.i++
		p.cmds = append(p.cmds, c)
		p.command(c)
	}
	if len(p.open) > 0 {
		p.fail("unmatched `{'")
	}
	for _, c := range p.cmds {
		if strings.IndexByte("btT", c.name) >= 0 {
			to, ok := p.labels[c.text]
			if !ok && c.text != "" {
				p.t.quit(1, "can't find label for jump to `%s'", c.text)
			}
			if c.jump = to; c.text == "" {
				c.jump = len(p.cmds)
			}
		}
	}
}

func (p *sedParser) word(marks string) string {
	p.space(" \t")
	j := p.i
	for p.i < len(p.s) && strings.IndexByte(marks, p.s[p.i]) < 0 {
		p.i++
	}
	return strings.TrimRight(p.s[j:p.i], " \t")
}

func (p *sedParser) command(c *sedCmd) {
	switch c.name {
	case '{':
		p.open = append(p.open, len(p.cmds)-1)
		return
	case '}':
		if len(p.open) == 0 {
			p.fail("unexpected `}'")
		}
		p.cmds[p.open[len(p.open)-1]].jump = len(p.cmds)
		p.open = p.open[:len(p.open)-1]
	case 'a', 'i', 'c':
		p.space(" \t")
		if p.i < len(p.s) && p.s[p.i] == '\\' {
			p.i++
			p.space(" \t")
			if p.i < len(p.s) && p.s[p.i] == '\n' {
				p.i++
			}
		}
		var b strings.Builder
		for p.i < len(p.s) && p.s[p.i] != '\n' {
			if p.s[p.i] == '\\' && p.i+1 < len(p.s) {
				p.i++
				if p.s[p.i] == 't' {
					b.WriteByte('\t')
					p.i++
					continue
				}
			}
			b.WriteByte(p.s[p.i])
			p.i++
		}
		c.text = b.String()
		return
	case ':':
		p.labels[p.word("\n;")] = len(p.cmds) - 1
	case 'b', 't', 'T':
		c.text = p.word("\n;}")
	case 'r', 'w':
		c.text = p.word("\n")
		if c.name == 'w' {
			c.file = p.writer(c.text)
		}
	case 's':
		p.subst(c)
	case 'y':
		end := p.s[p.i]
		p.i++
		c.from, c.to = []rune(unescape(p.until(end, false))), []rune(unescape(p.until(end, false)))
		if len(c.from) != len(c.to) {
			p.fail("strings for `y' command are different lengths")
		}
	case 'q', 'Q':
		p.space(" \t")
		c.code, _ = p.number()
	case 'p', 'P', 'd', 'D', 'n', 'N', 'g', 'G', 'h', 'H', 'x', '=', 'l', 'z', 'F':
	default:
		p.fail("unknown command: `%c'", c.name)
	}
	p.space(" \t")
	if p.i < len(p.s) && strings.IndexByte(";\n}#", p.s[p.i]) < 0 {
		p.fail("extra characters after command")
	}
}

func (p *sedParser) writer(name string) *bufio.Writer {
	if name == "/dev/stdout" {
		return p.t.out
	}
	if w := p.files[name]; w != nil {
		return w
	}
	f, err := os.Create(p.t.path(name))
	if err != nil {
		p.t.quit(4, "couldn't open file %s: %v", name, cause(err))
	}
	w := bufio.NewWriter(f)
	p.files[name] = w
	return w
}

func (p *sedParser) subst(c *sedCmd) {
	if p.i >= len(p.s) {
		p.fail("unterminated `s' command")
	}
	end := p.s[p.i]
	p.i++
	pattern := p.until(end, true)
	c.repl = replacement(p.until(end, false), end)
	flags := ""
	for p.i < len(p.s) {
		switch f := p.s[p.i]; {
		case f == 'g':
			c.global = true
		case f == 'p':
			c.print = true
		case f == 'i' || f == 'I':
			flags += "i"
		case f == 'm' || f == 'M':
			flags += "m"
		case f >= '0' && f <= '9':
			c.nth, _ = p.number()
			continue
		case f == 'w':
			p.i++
			c.file = p.writer(p.word("\n"))
			c.re = p.regex(pattern, flags)
			return
		default:
			c.re = p.regex(pattern, flags)
			if strings.IndexByte(" \t;\n}#", f) < 0 {
				p.fail("unknown option to `s'")
			}
			return
		}
		p.i++
	}
	c.re = p.regex(pattern, flags)
}

func replacement(s string, end byte) []piece {
	var out []piece
	var b strings.Builder
	cut := func() {
		if b.Len() > 0 {
			out = append(out, piece{text: b.String(), group: -1})
			b.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '&' && end != '&':
			cut()
			out = append(out, piece{group: 0})
		case c == '\\' && i+1 < len(s):
			i++
			switch d := s[i]; {
			case d >= '0' && d <= '9':
				cut()
				out = append(out, piece{group: int(d - '0')})
			case strings.IndexByte("ULEul", d) >= 0:
				cut()
				out = append(out, piece{group: -1, fold: d})
			case d == 'n':
				b.WriteByte('\n')
			case d == 't':
				b.WriteByte('\t')
			case d == 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(d)
			}
		default:
			b.WriteByte(c)
		}
	}
	cut()
	return out
}

func unescape(s string) string {
	return strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\t`, "\t").Replace(s)
}

// replace writes the replacement of match m of s.
func (c *sedCmd) replace(b *strings.Builder, s string, m []int) {
	fold, once := byte('E'), byte(0)
	put := func(s string) {
		if s == "" {
			return
		}
		switch fold {
		case 'U':
			s = strings.ToUpper(s)
		case 'L':
			s = strings.ToLower(s)
		}
		if once != 0 {
			r := []rune(s)
			if once == 'u' {
				r[0] = unicode.ToUpper(r[0])
			} else {
				r[0] = unicode.ToLower(r[0])
			}
			s, once = string(r), 0
		}
		b.WriteString(s)
	}
	for _, p := range c.repl {
		switch {
		case p.fold == 'u' || p.fold == 'l':
			once = p.fold
		case p.fold != 0:
			fold = p.fold
		case p.group < 0:
			put(p.text)
		case 2*p.group+1 < len(m) && m[2*p.group] >= 0:
			put(s[m[2*p.group]:m[2*p.group+1]])
		}
	}
}

// sedInput is the lines of one file, or of all one after another, with the next known: $ is the
// last.
type sedInput struct {
	t     *tool
	files []string
	l     *lines
	close io.Closer
	next  string
	eol   string
	ok    bool
	bad   bool
}

func (in *sedInput) advance() {
	for {
		if in.l != nil {
			if in.next, in.ok = in.l.next(); in.ok {
				in.eol = in.l.eol
				return
			}
			in.close.Close()
			in.l = nil
		}
		if len(in.files) == 0 {
			in.ok = false
			return
		}
		p := in.files[0]
		in.files = in.files[1:]
		f, err := in.t.open(p)
		if err != nil {
			in.t.fail("can't read %s: %v", p, cause(err))
			in.bad = true
			continue
		}
		in.l, in.close = in.t.lines(f), f
	}
}

type sedRun struct {
	t        *tool
	cmds     []*sedCmd
	in       *sedInput
	out      *bufio.Writer
	quiet    bool
	line     int
	space    string
	eol      string
	hold     string
	last     *regexp.Regexp
	appended []func()
	quit     bool
	code     int
}

func (r *sedRun) read() bool {
	if !r.in.ok {
		return false
	}
	r.space, r.eol = r.in.next, r.in.eol
	r.line++
	r.in.advance()
	return true
}

func (r *sedRun) hit(re *regexp.Regexp) bool {
	if re == nil {
		if re = r.last; re == nil {
			r.t.quit(1, "no previous regular expression")
		}
	}
	r.last = re
	return re.MatchString(r.space)
}

func (r *sedRun) at(a *addr) bool {
	switch a.kind {
	case 'n':
		return r.line == a.line
	case '$':
		return !r.in.ok
	case '/':
		return r.hit(a.re)
	case '~':
		if a.step <= 0 {
			return r.line == a.line
		}
		return r.line >= a.line && (r.line-a.line)%a.step == 0
	}
	return false
}

func (r *sedRun) chosen(c *sedCmd) bool {
	if c.a == nil {
		return true
	}
	if c.b == nil {
		return r.at(c.a)
	}
	if c.on {
		switch {
		case c.until > 0:
			if r.line >= c.until {
				c.on = false
			}
			return r.line <= c.until
		default:
			if r.at(c.b) {
				c.on = false
			}
			return true
		}
	}
	if !(r.at(c.a) || c.a.kind == 'n' && c.a.line == 0 && r.line == 1) {
		return false
	}
	c.on, c.until = true, 0
	switch c.b.kind {
	case 'n':
		c.until = c.b.line
	case '+':
		c.until = r.line + c.b.line
	case '%':
		if c.until = r.line; c.b.line > 0 {
			c.until = (r.line + c.b.line - 1) / c.b.line * c.b.line
		}
	case '$':
		if !r.in.ok {
			c.on = false
		}
	case '/':
		if c.a.kind == 'n' && c.a.line == 0 && r.hit(c.b.re) {
			c.on = false
		}
	}
	if c.until > 0 && c.until <= r.line {
		c.on = false
	}
	return true
}

func (r *sedRun) put(s string) {
	r.out.WriteString(s)
	r.out.WriteString(r.eol)
}

func (r *sedRun) endCycle() {
	if !r.quiet {
		r.put(r.space)
	}
	r.flushAppended()
}

func (r *sedRun) flushAppended() {
	for _, f := range r.appended {
		f()
	}
	r.appended = nil
}

func (r *sedRun) run() {
	again := false // D: the cycle begins with what is left
	for again || r.read() {
		if r.t.done() {
			return
		}
		again = false
		replaced := false
		ended := false // no printing at its end
		for pc := 0; pc < len(r.cmds); pc++ {
			c := r.cmds[pc]
			if r.chosen(c) == c.not {
				if c.name == '{' {
					pc = c.jump - 1
				}
				continue
			}
			nl := r.eol
			if nl == "" {
				nl = "\n"
			}
			switch c.name {
			case 's':
				if r.substitute(c) {
					replaced = true
				}
			case 'p':
				r.put(r.space)
			case 'P':
				s, _, _ := strings.Cut(r.space, "\n")
				r.out.WriteString(s + nl)
			case 'd':
				ended = true
			case 'D':
				if _, rest, ok := strings.Cut(r.space, "\n"); ok {
					r.space, again = rest, true
				}
				ended = true
			case 'n':
				if !r.quiet {
					r.put(r.space)
				}
				r.flushAppended()
				if !r.read() {
					return
				}
			case 'N':
				r.flushAppended()
				had := r.space
				if !r.in.ok {
					r.endCycle()
					return
				}
				r.read()
				r.space = had + "\n" + r.space
			case 'g':
				r.space = r.hold
			case 'G':
				r.space += "\n" + r.hold
			case 'h':
				r.hold = r.space
			case 'H':
				r.hold += "\n" + r.space
			case 'x':
				r.space, r.hold = r.hold, r.space
			case 'z':
				r.space = ""
			case '=':
				fmt.Fprintf(r.out, "%d%s", r.line, nl)
			case 'F':
				r.out.WriteString("-" + nl)
			case 'l':
				q := strconv.QuoteToASCII(r.space)
				r.out.WriteString(strings.ReplaceAll(q[1:len(q)-1], `\"`, `"`) + "$" + nl)
			case 'a':
				text := c.text
				r.appended = append(r.appended, func() {
					if r.eol == "" {
						r.out.WriteString("\n")
					}
					r.out.WriteString(strings.ReplaceAll(text, "\n", nl) + nl)
				})
			case 'i':
				r.out.WriteString(strings.ReplaceAll(c.text, "\n", nl) + nl)
			case 'c':
				if c.b == nil || !c.on || c.not {
					r.out.WriteString(strings.ReplaceAll(c.text, "\n", nl) + nl)
				}
				ended = true
			case 'y':
				r.space = strings.Map(func(x rune) rune {
					for i, f := range c.from {
						if f == x {
							return c.to[i]
						}
					}
					return x
				}, r.space)
			case 'r':
				p := c.text
				r.appended = append(r.appended, func() {
					if b, err := os.ReadFile(r.t.path(p)); err == nil {
						s, _ := decode(b)
						if nl == "\r\n" {
							s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
						}
						r.out.WriteString(s)
					}
				})
			case 'w':
				c.file.WriteString(r.space + nl)
			case 'q', 'Q':
				if c.name == 'q' {
					r.endCycle()
				}
				r.quit, r.code = true, c.code
				return
			case 'b':
				pc = c.jump - 1
			case 't':
				if replaced {
					replaced = false
					pc = c.jump - 1
				}
			case 'T':
				if !replaced {
					pc = c.jump - 1
				}
				replaced = false
			}
			if ended {
				break
			}
		}
		if ended {
			r.flushAppended()
			continue
		}
		r.endCycle()
	}
}

func (r *sedRun) substitute(c *sedCmd) bool {
	re := c.re
	if re == nil {
		if re = r.last; re == nil {
			r.t.quit(1, "no previous regular expression")
		}
	}
	r.last = re
	ms := re.FindAllStringSubmatchIndex(r.space, -1)
	first := max(c.nth, 1)
	if len(ms) < first {
		return false
	}
	var b strings.Builder
	at := 0
	for i, m := range ms {
		if i+1 < first || i+1 > first && !c.global {
			continue
		}
		b.WriteString(r.space[at:m[0]])
		c.replace(&b, r.space, m)
		at = m[1]
	}
	b.WriteString(r.space[at:])
	r.space = b.String()
	if c.print {
		r.put(r.space)
	}
	if c.file != nil {
		c.file.WriteString(r.space + "\n")
	}
	return true
}

func sed(t *tool) int {
	// -i's suffix is written to it (-i.bak); alone it takes no word.
	inPlace, suffix := false, ""
	var args []string
	for i, a := range t.args {
		if a == "--" {
			args = append(args, t.args[i:]...)
			break
		}
		if a == "--in-place" || strings.HasPrefix(a, "--in-place=") {
			inPlace, suffix = true, strings.TrimPrefix(strings.TrimPrefix(a, "--in-place"), "=")
			continue
		}
		if len(a) > 1 && a[0] == '-' && a[1] != '-' {
			if j := strings.IndexByte(a, 'i'); j > 0 && strings.Trim(a[1:j], "nErszu") == "" {
				inPlace, suffix = true, a[j+1:]
				if a = a[:j]; a == "-" {
					continue
				}
			}
		}
		args = append(args, a)
	}
	t.args = args
	o := t.opts("nErszue:f:", map[string]string{"quiet": "n", "silent": "n", "regexp-extended": "E", "separate": "s", "expression=": "e", "file=": "f", "unbuffered": "u", "posix": "+", "debug": "+"})
	if o.has("z") {
		t.quit(1, "-z is not supported here")
	}
	var script []string
	for _, x := range o.all {
		switch x.name {
		case "e":
			script = append(script, x.val)
		case "f":
			b, err := os.ReadFile(t.path(x.val))
			if err != nil {
				t.quit(1, "couldn't open file %s: %v", x.val, cause(err))
			}
			s, _ := decode(b)
			script = append(script, strings.ReplaceAll(s, "\r\n", "\n"))
		}
	}
	files := o.rest
	if script == nil {
		if len(files) == 0 {
			t.quit(1, "no script given")
		}
		script, files = files[:1], files[1:]
	}
	p := &sedParser{t: t, s: strings.Join(script, "\n"), labels: map[string]int{}, files: map[string]*bufio.Writer{}}
	if o.has("E") || o.has("r") {
		p.kind = extended
	}
	p.parse()
	defer func() {
		for _, w := range p.files {
			w.Flush()
		}
	}()
	if inPlace {
		code := 0
		for _, f := range files {
			if err := sedInPlace(t, p, f, suffix, o.has("n")); err != nil {
				t.fail("can't read %s: %v", f, cause(err))
				code = 2
			}
		}
		return code
	}
	if len(files) == 0 {
		files = []string{"-"}
	}
	r := &sedRun{t: t, cmds: p.cmds, in: &sedInput{t: t, files: files}, out: t.out, quiet: o.has("n")}
	r.in.advance()
	r.run()
	if r.in.l != nil {
		r.in.close.Close()
	}
	if r.code == 0 && r.in.bad {
		return 2
	}
	return r.code
}

// sedInPlace edits the file f: its form (UTF-16, the code page, a mark, CRLF) stays as it was, and
// it is replaced whole.
func sedInPlace(t *tool, p *sedParser, f, suffix string, quiet bool) error {
	at := t.path(f)
	b, err := os.ReadFile(at)
	if err != nil {
		return err
	}
	fi, err := os.Stat(at)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	s, form := decode(b)
	var out strings.Builder
	w := bufio.NewWriter(&out)
	for _, c := range p.cmds {
		c.on = false
	}
	r := &sedRun{t: t, cmds: p.cmds, in: &sedInput{t: t}, out: w, quiet: quiet}
	r.in.l, r.in.close = newLines(strings.NewReader(s)), io.NopCloser(nil)
	r.in.advance()
	r.run()
	if r.quit { // q: the rest of the file stays
		for r.read() {
			r.put(r.space)
		}
	}
	w.Flush()
	if suffix != "" {
		if err := os.WriteFile(at+suffix, b, fi.Mode()); err != nil {
			return err
		}
	}
	return replaceFile(at, encode(out.String(), form), fi.Mode())
}

// replaceFile puts b at p by a file beside it, renamed over it.
func replaceFile(p string, b []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(p), ".ir-sed-")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Chmod(f.Name(), mode)
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
