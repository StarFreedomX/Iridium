package bash

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/interp"
)

// tool is one run of a program of this package.
type tool struct {
	ctx  context.Context
	sh   *shell
	hc   interp.HandlerContext
	name string
	args []string // without the name
	in   io.Reader
	out  *bufio.Writer
	err  io.Writer
}

// tools are this package's programs, by name (init: some of them run others).
var tools map[string]func(*tool) int

// stop ends a program at once, from anywhere in it.
type stop struct{ code int }

// guard is a program's output: once nobody reads it, the program ends, as by SIGPIPE.
type guard struct{ w io.Writer }

func (g guard) Write(p []byte) (int, error) {
	n, err := g.w.Write(p)
	if err != nil {
		panic(stop{141})
	}
	return n, nil
}

func runTool(ctx context.Context, sh *shell, fn func(*tool) int, args []string, out, errw io.Writer) (err error) {
	hc := here(ctx)
	t := &tool{ctx: ctx, sh: sh, hc: hc, name: args[0], args: args[1:], in: hc.Stdin, out: bufio.NewWriterSize(guard{out}, 32<<10), err: errw}
	defer func() {
		if p := recover(); p != nil {
			s, ok := p.(stop)
			if !ok {
				panic(p)
			}
			err = status(s.code)
		}
	}()
	code := func() (code int) {
		defer func() {
			if p := recover(); p != nil {
				s, ok := p.(stop)
				if !ok {
					panic(p)
				}
				code = s.code
			}
		}()
		return fn(t)
	}()
	t.out.Flush()
	return status(code)
}

func status(code int) error {
	if code == 0 {
		return nil
	}
	return interp.ExitStatus(code)
}

// path is p as the system takes it, relative to the shell's folder.
func (t *tool) path(p string) string { return within(t.hc.Dir, p) }

func (t *tool) printf(f string, a ...any) { fmt.Fprintf(t.out, f, a...) }

func (t *tool) fail(f string, a ...any) {
	t.out.Flush()
	fmt.Fprintf(t.err, t.name+": "+f+"\n", a...)
}

// failed says what the system refused of p (as the command line wrote it).
func (t *tool) failed(p string, err error) { t.fail("%s: %v", p, cause(err)) }

// quit fails the program with code.
func (t *tool) quit(code int, f string, a ...any) {
	t.fail(f, a...)
	panic(stop{code})
}

func (t *tool) done() bool { return t.ctx.Err() != nil }

// run runs args as a command within the program (xargs, find -exec): a builtin, one of this
// package's, or one of the computer's.
func (t *tool) run(args []string, in *os.File, env map[string]string) int {
	t.out.Flush()
	hc := t.hc
	// As they were given: what it leaves running (nohup x > log &) writes to the file itself.
	if in != nil {
		hc.Stdin = in
	}
	if len(env) > 0 {
		hc.Env = withEnv(hc.Env, env)
	}
	ctx := interp.WithHandlerContext(t.ctx, hc)
	var err error
	if interp.IsBuiltin(args[0]) && tools[args[0]] == nil && args[0] != "kill" {
		err = t.builtin(args)
	} else {
		err = t.sh.exec(nil)(ctx, args)
	}
	t.out.Flush()
	if err == nil {
		return 0
	}
	var s interp.ExitStatus
	if errors.As(err, &s) {
		return int(s)
	}
	return 1
}

// builtin runs one of the shell's own (echo, printf, test) by a shell of its own.
func (t *tool) builtin(args []string) error {
	words := make([]string, len(args))
	for i, a := range args {
		words[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return t.sh.sub(t.ctx, strings.Join(words, " "), "bash", nil, t.out, t.err)
}

// open is the file p, "-" the program's input.
func (t *tool) open(p string) (io.ReadCloser, error) {
	if p == "-" || p == "/dev/stdin" {
		return io.NopCloser(t.in), nil
	}
	f, err := os.Open(t.path(p))
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err == nil && fi.IsDir() {
		f.Close()
		return nil, errors.New("Is a directory")
	}
	return f, nil
}

// each opens the files named in turn, the program's input if none is; its code is 1 if one could
// not be read.
func (t *tool) each(files []string, fn func(name string, r io.Reader)) int {
	if len(files) == 0 {
		files = []string{"-"}
	}
	code := 0
	for _, p := range files {
		f, err := t.open(p)
		if err != nil {
			t.failed(p, err)
			code = 1
			continue
		}
		fn(p, f)
		f.Close()
	}
	return code
}

// lines reads r's lines; what is written is seen before a wait for more.
func (t *tool) lines(r io.Reader) *lines {
	l := newLines(r)
	l.idle = func() { t.out.Flush() }
	return l
}

// opts are a program's options as they were given.
type opts struct {
	val  map[string]string
	all  []opt // in order
	rest []string
}

type opt struct{ name, val string }

func (o *opts) has(n string) bool { _, ok := o.val[n]; return ok }

func (t *tool) num(s, what string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		t.quit(2, "invalid %s: '%s'", what, s)
	}
	return n
}

// opts reads the options as GNU's do: anywhere among the words, till --. short is getopt's (a
// letter, : after one that takes a value); long, name to letter, one with = taking a value by =
// or the next word ("include=": "+include" for one with no letter).
func (t *tool) opts(short string, long map[string]string) *opts {
	o := &opts{val: map[string]string{}}
	add := func(n, v string) { o.val[n] = v; o.all = append(o.all, opt{n, v}) }
	args := t.args
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			o.rest = append(o.rest, args[i+1:]...)
			return o
		case strings.HasPrefix(a, "--"):
			name, v, given := strings.Cut(a[2:], "=")
			if to, ok := long[name+"="]; ok {
				if !given {
					if i++; i >= len(args) {
						t.quit(2, "option '--%s' requires an argument", name)
					}
					v = args[i]
				}
				add(to, v)
			} else if to, ok := long[name]; ok {
				add(to, v)
			} else {
				t.quit(2, "unrecognized option '--%s'", name)
			}
		case len(a) > 1 && a[0] == '-':
			for j := 1; j < len(a); j++ {
				k := strings.IndexByte(short, a[j])
				if k < 0 || a[j] == ':' {
					t.quit(2, "invalid option -- '%c'", a[j])
				}
				if k+1 < len(short) && short[k+1] == ':' {
					v := a[j+1:]
					if v == "" {
						if i++; i >= len(args) {
							t.quit(2, "option requires an argument -- '%c'", a[j])
						}
						v = args[i]
					}
					add(a[j:j+1], v)
					break
				}
				add(a[j:j+1], "")
			}
		default:
			o.rest = append(o.rest, a)
		}
	}
	return o
}

// count is -20 as -n 20 (head, tail; grep's -3 as -C 3). takes are the options whose value is the
// next word: that one is as it is (-n -5).
func count(args []string, letter, takes string) []string {
	out := make([]string, 0, len(args)+1)
	for i, a := range args {
		if a == "--" {
			return append(out, args[i:]...)
		}
		if i > 0 && len(args[i-1]) > 1 && args[i-1][0] == '-' && args[i-1][1] != '-' && strings.IndexByte(takes, args[i-1][len(args[i-1])-1]) >= 0 {
			out = append(out, a)
			continue
		}
		if len(a) > 1 && a[0] == '-' && a[1] >= '0' && a[1] <= '9' {
			d := 1
			for d < len(a) && a[d] >= '0' && a[d] <= '9' {
				d++
			}
			if d < len(a) {
				out = append(out, "-"+a[d:])
			}
			out = append(out, "-"+letter, a[1:d])
			continue
		}
		out = append(out, a)
	}
	return out
}

// size is a number with K, M, G after it.
func size(s string) (int64, bool) {
	mul := int64(1)
	if s != "" {
		if i := strings.IndexByte("bkKMGT", s[len(s)-1]); i >= 0 {
			mul = []int64{512, 1 << 10, 1 << 10, 1 << 20, 1 << 30, 1 << 40}[i]
			s = s[:len(s)-1]
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n * mul, err == nil
}

func newOut(w io.Writer) *bufio.Writer { return bufio.NewWriterSize(w, 32<<10) }
