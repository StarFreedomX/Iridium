// Package bash runs bash command lines where there is no bash: ir sh at a Windows computer
// (kumo, 2026-12-24). The language is mvdan.cc/sh's interpreter; the everyday programs (grep,
// sed, ls, find…) are this package's own, as Windows has none, or others by the same name (find,
// sort). Everything else (git, python) is the computer's, from its PATH.
//
// What differs between Windows and what a command line expects is settled here:
//   - paths: C:/x, /c/x and an unquoted C:\x are one place, /tmp the temporary folder (path.go);
//   - text: what goes to a pipe is UTF-8 with LF, whatever wrote it; to a file, as it is (text.go);
//   - variables: f and F are two (names.go).
package bash

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// Options is one run.
type Options struct {
	Dir    string // "": the current one
	Env    []string
	Stdin  *os.File // nil: nothing to read
	Stdout io.Writer
	Stderr io.Writer
	Name   string // the script's, for $0 and its errors
	Args   []string
}

// Main is `iridium bash [<script> [<arg>...]]`: a script's file, else the command line read from
// stdin, so of any length and quoted by nobody.
func Main(args []string) int {
	utf8Console()
	var script []byte
	var err error
	o := Options{Env: os.Environ(), Stdout: os.Stdout, Stderr: os.Stderr}
	if len(args) > 0 {
		script, err = os.ReadFile(args[0])
		o.Name, o.Args, o.Stdin = args[0], args[1:], os.Stdin
	} else {
		script, err = io.ReadAll(os.Stdin)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bash:", err)
		return 1
	}
	if o.Dir, err = os.Getwd(); err == nil && onWindows {
		// Windows deletes no folder a process stands in; the script may well (cd .. && rm -r x).
		_ = os.Chdir(filepath.VolumeName(o.Dir) + `\`)
	}
	return Run(context.Background(), string(script), o)
}

// Run runs script and is its exit code.
func Run(ctx context.Context, script string, o Options) int {
	if o.Dir == "" {
		o.Dir, _ = os.Getwd()
	}
	if o.Stdin == nil {
		f, err := os.Open(os.DevNull)
		if err != nil {
			fmt.Fprintln(o.Stderr, "bash:", err)
			return 1
		}
		defer f.Close()
		o.Stdin = f
	}
	o.Env = environ(o.Env)
	sh := &shell{subst: map[string]chan struct{}{}}
	// What the script leaves behind for its reader is text, as what goes to a pipe is.
	stdout, stderr := newTextWriter(o.Stdout), newTextWriter(o.Stderr)
	code := sh.run(ctx, script, o, stdout, stderr)
	for p := range sh.subst {
		_ = os.Remove(native(p))
	}
	stdout.Flush()
	stderr.Flush()
	return code
}

// shell is what a run's scripts share.
type shell struct {
	jobs jobs

	mu    sync.Mutex
	subst map[string]chan struct{} // process substitutions' files, closed once written

	echoes atomic.Bool // the script may have a function named echo
}

func (sh *shell) run(ctx context.Context, script string, o Options, stdout, stderr io.Writer) int {
	name := o.Name
	if name == "" {
		name = "bash"
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(strings.ReplaceAll(strings.TrimPrefix(script, "\ufeff"), "\r\n", "\n")), name)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	drivePaths(file)
	workingDir(file)
	if err := asJobs(file); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	splitNames(file, o.Env)
	syntax.Walk(file, func(n syntax.Node) bool {
		if f, ok := n.(*syntax.FuncDecl); ok && f.Name != nil && f.Name.Value == "echo" {
			sh.echoes.Store(true)
		}
		return true
	})
	r, err := interp.New(
		interp.Dir(o.Dir),
		interp.Env(expand.ListEnviron(o.Env...)),
		interp.StdIO(o.Stdin, stdout, stderr),
		interp.Params(append([]string{"--"}, o.Args...)...),
		interp.CallHandler(sh.call),
		interp.ExecHandlers(sh.exec),
		interp.OpenHandler(sh.open),
		interp.StatHandler(func(ctx context.Context, p string, follow bool) (os.FileInfo, error) {
			if follow {
				return os.Stat(within(here(ctx).Dir, p))
			}
			return os.Lstat(within(here(ctx).Dir, p))
		}),
		interp.ReadDirHandler2(func(ctx context.Context, p string) ([]os.DirEntry, error) {
			return os.ReadDir(within(here(ctx).Dir, p))
		}),
		interp.AccessHandler(func(ctx context.Context, p string, mode interp.AccessMode) error {
			return access(ctx, within(here(ctx).Dir, p), mode)
		}),
		interp.ProcSubstHandler(sh.procSubst),
	)
	if err != nil {
		fmt.Fprintln(stderr, "bash:", err)
		return 1
	}
	r.Dir = rooted(r.Dir)
	err = r.Run(ctx, file)
	sh.jobs.settle(ctx, r)
	var status interp.ExitStatus
	switch {
	case err == nil:
		return 0
	case errors.As(err, &status):
		return int(status)
	}
	fmt.Fprintln(stderr, "bash:", err)
	return 1
}

var ofJob = regexp.MustCompile(`^(%|g\d+$)`)

var access = interp.DefaultAccessHandler()

// here is the context of ctx's command, its folder as the system names it (run gives the
// interpreter it as rooted does).
func here(ctx context.Context) interp.HandlerContext {
	hc := interp.HandlerCtx(ctx)
	hc.Dir = within("", hc.Dir)
	return hc
}

// call sees every simple command before the interpreter does: what its own builtins would get
// wrong here goes to this package's.
func (sh *shell) call(ctx context.Context, args []string) ([]string, error) {
	hc := here(ctx)
	switch args[0] {
	case "pwd":
		return []string{"/bin/printf", `%s\n`, slash(hc.Dir)}, nil
	case "cd", "pushd":
		if !onWindows {
			break
		}
		out := append([]string(nil), args...)
		if len(out) == 1 && args[0] == "cd" {
			out = append(out, hc.Env.Get("HOME").String())
		}
		for i, a := range out[1:] {
			out[i+1] = rooted(a)
		}
		return out, nil
	case "command", "type", "hash":
		// Our own programs are found as any other.
		names := args[1:]
		for len(names) > 0 && strings.HasPrefix(names[0], "-") {
			names = names[1:]
		}
		if !slices.ContainsFunc(names, func(n string) bool { return tools[n] != nil }) || args[0] == "command" && args[1] != "-v" && args[1] != "-V" {
			break
		}
		if len(names) == len(args)-1 {
			return append([]string{"/bin/which", "--" + args[0]}, names...), nil // type, hash
		}
		return append([]string{"/bin/which", "--command"}, names...), nil
	case "printf":
		// The interpreter's own knows no %.2f.
		if len(args) > 1 && args[1] != "-v" {
			return append([]string{"/bin/printf"}, args[1:]...), nil
		}
	case "eval", "source", ".":
		sh.echoes.Store(true) // not seen here
	case "echo":
		// The interpreter's own writes word by word: jobs that speak at once would mix theirs.
		if text, ok := echoed(args[1:]); ok && !sh.echoes.Load() {
			return []string{"builtin", "printf", "%s", text}, nil
		}
	case "wait":
		return sh.jobs.named(args), nil
	case "kill":
		// A job (%1, $! of a loop or a program of ours) the interpreter knows itself.
		if len(args) > 1 && !slices.ContainsFunc(args[1:], func(a string) bool { return ofJob.MatchString(a) }) {
			return append([]string{"/bin/kill"}, args[1:]...), nil
		}
	}
	return args, nil
}

var echoFlags = regexp.MustCompile(`^-[neE]+$`)

// echoed is what echo writes; false with -e, which the interpreter writes at once itself.
func echoed(args []string) (string, bool) {
	end := "\n"
	for ; len(args) > 0 && echoFlags.MatchString(args[0]); args = args[1:] {
		if strings.Contains(args[0], "e") {
			return "", false
		}
		if strings.Contains(args[0], "n") {
			end = ""
		}
	}
	return strings.Join(args, " ") + end, true
}

// exec runs what is no builtin and no function: this package's program by that name, else the
// computer's.
func (sh *shell) exec(interp.ExecHandlerFunc) interp.ExecHandlerFunc {
	return func(ctx context.Context, args []string) error {
		hc := here(ctx)
		for _, a := range args[1:] {
			if done := sh.written(a); done != nil {
				select {
				case <-done:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}
		name := args[0]
		if dir, base := splitUnix(name); dir == "/bin" || dir == "/usr/bin" || dir == "/usr/local/bin" {
			name = base
		}
		out, flush := pipeText(hc.Stdout)
		defer flush()
		errw, flushErr := pipeText(hc.Stderr)
		defer flushErr()
		if fn := tools[name]; fn != nil {
			if !wrappers[name] {
				sh.jobs.of(hc).runs(&sh.jobs, 0)
			}
			return runTool(ctx, sh, fn, append([]string{name}, args[1:]...), out, errw)
		}
		if script, ok := sh.script(hc, name); ok {
			return sh.runFile(ctx, script, name, args[1:], out, errw)
		}
		return sh.program(ctx, append([]string{name}, args[1:]...), out, errw)
	}
}

// program runs one of the computer's.
func (sh *shell) program(ctx context.Context, args []string, out, errw io.Writer) error {
	hc := here(ctx)
	job := sh.jobs.of(hc)
	args = append([]string(nil), args...)
	args[0] = native(args[0])
	if args[0] == "python3" || args[0] == "pip3" {
		// Windows calls it python; its python3.exe is the Store's, which only opens the Store.
		if p, err := interp.LookPathDir(hc.Dir, hc.Env, args[0]); err != nil || strings.Contains(p, "WindowsApps") {
			if _, err := interp.LookPathDir(hc.Dir, hc.Env, strings.TrimSuffix(args[0], "3")); err == nil {
				args[0] = strings.TrimSuffix(args[0], "3")
			}
		}
	}
	for i, a := range args[1:] {
		args[i+1] = unixArg(a)
	}
	hc.Stdout, hc.Stderr = out, errw
	hc.Env = programEnv(hc.Env, hc.Dir)
	p, err := interp.LookPathDir(hc.Dir, hc.Env, args[0])
	if err != nil {
		fmt.Fprintf(errw, "bash: %s: command not found\n", args[0])
		return interp.ExitStatus(127)
	}
	if ext := strings.ToLower(filepath.Ext(p)); ext == ".bat" || ext == ".cmd" {
		args[0] = p // cmd.exe runs it by this word, and knows no ./x
	}
	cmd := exec.CommandContext(ctx, p)
	cmd.Args, cmd.Env, cmd.Dir = args, exported(hc.Env), hc.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = hc.Stdin, hc.Stdout, hc.Stderr
	cmd.Cancel = func() error { return endTree(cmd.Process.Pid) }
	// One it leaves running (a build's daemon) does not hold the script by its output.
	cmd.WaitDelay = 2 * time.Second
	if err = cmd.Start(); err == nil {
		job.runs(&sh.jobs, cmd.Process.Pid)
		err = cmd.Wait()
	}
	job.runs(&sh.jobs, 0)
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		return nil
	case errors.As(err, &exit):
		if code := uint8(exit.ExitCode()); code != 0 {
			return interp.ExitStatus(code)
		}
		return interp.ExitStatus(1) // Windows' are of 32 bits
	case cmd.ProcessState != nil:
		return interp.ExitStatus(141) // what it wrote was not read to its end: x | head -1
	}
	fmt.Fprintf(errw, "bash: %s: %v\n", args[0], cause(err))
	return interp.ExitStatus(126)
}

// script is the shell script name is, if it is one: ./gradlew, a file that starts with #!…sh.
// One with a Windows twin (gradlew.bat) is run by that.
func (sh *shell) script(hc interp.HandlerContext, name string) (string, bool) {
	if !strings.ContainsAny(name, `/\`) || filepath.Ext(name) != "" && filepath.Ext(name) != ".sh" {
		return "", false
	}
	p := within(hc.Dir, name)
	if runtime.GOOS == "windows" && filepath.Ext(name) == "" {
		for _, ext := range []string{".exe", ".bat", ".cmd"} {
			if _, err := os.Stat(p + ext); err == nil {
				return "", false
			}
		}
	}
	f, err := os.Open(p)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b := make([]byte, 128)
	n, _ := f.Read(b)
	line, _, _ := strings.Cut(string(b[:n]), "\n")
	return p, strings.HasPrefix(line, "#!") && strings.Contains(line, "sh") || filepath.Ext(name) == ".sh"
}

// runFile runs the script at p, called name, as `bash name args…` does.
func (sh *shell) runFile(ctx context.Context, p, name string, args []string, out, errw io.Writer) error {
	b, err := os.ReadFile(p)
	if err != nil {
		fmt.Fprintln(errw, "bash:", why(err))
		return interp.ExitStatus(127)
	}
	return sh.sub(ctx, string(b), name, args, out, errw)
}

// sub runs script in a shell of its own, within ctx's command.
func (sh *shell) sub(ctx context.Context, script, name string, args []string, out, errw io.Writer) error {
	hc := here(ctx)
	in, _ := hc.Stdin.(*os.File)
	if code := sh.run(ctx, script, Options{Dir: hc.Dir, Env: append(exported(hc.Env), jobVar+"="+hc.Env.Get(jobVar).String()), Stdin: in, Name: name, Args: args}, out, errw); code != 0 {
		return interp.ExitStatus(code)
	}
	return nil
}

func (sh *shell) open(ctx context.Context, p string, flag int, perm os.FileMode) (io.ReadWriteCloser, error) {
	hc := here(ctx)
	if done := sh.written(p); done != nil {
		<-done
	}
	n := within(hc.Dir, p)
	if n == os.DevNull {
		flag &^= os.O_TRUNC
	}
	f, err := os.OpenFile(n, flag, perm)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: slash(n), Err: cause(err)}
	}
	return f, nil
}

// procSubst is <(…) and >(…) by a file: Windows has no named pipe a program opens by its path.
// Who reads it waits till it is written whole.
func (sh *shell) procSubst(ctx context.Context, op syntax.ProcOperator) (*interp.ProcSubstFile, error) {
	if op != syntax.CmdIn {
		return nil, errors.New(">(…) does not run on Windows: write to a file, then read it")
	}
	f, err := os.CreateTemp("", "ir-sub-")
	if err != nil {
		return nil, err
	}
	p, done := slash(f.Name()), make(chan struct{})
	sh.mu.Lock()
	sh.subst[p] = done
	sh.mu.Unlock()
	return &interp.ProcSubstFile{
		Path:         p,
		OpenSubshell: func(context.Context) (io.ReadWriteCloser, error) { return &substFile{File: f, done: done}, nil },
		OpenConsumer: func(ctx context.Context, flag int) (io.ReadWriteCloser, error) {
			select {
			case <-done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return os.OpenFile(native(p), flag, 0)
		},
	}, nil
}

type substFile struct {
	*os.File
	done chan struct{}
	once sync.Once
}

func (f *substFile) Close() error {
	err := f.File.Close()
	f.once.Do(func() { close(f.done) })
	return err
}

func (sh *shell) written(p string) chan struct{} {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	return sh.subst[slash(native(p))]
}

// environ is the environment a command line expects: HOME, USER, TMPDIR and SHELL, which Windows
// names otherwise, and Python writing UTF-8.
func environ(env []string) []string {
	out := append([]string(nil), env...)
	get := func(k string) string {
		for _, kv := range out {
			if n, v, ok := strings.Cut(kv, "="); ok && strings.EqualFold(n, k) {
				return v
			}
		}
		return ""
	}
	set := func(k, v string) {
		if get(k) == "" && v != "" {
			out = append(out, k+"="+v)
		}
	}
	home := get("HOME")
	if home == "" {
		home = get("USERPROFILE")
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	out = append(out, "HOME="+slash(home))
	set("USER", get("USERNAME"))
	set("TMPDIR", slash(strings.TrimRight(os.TempDir(), `\/`)))
	set("SHELL", "/bin/bash")
	set("PYTHONUTF8", "1")
	return out
}

func exported(env expand.Environ) []string {
	var out []string
	for name, v := range env.Each {
		if v.Exported && v.IsSet() && !strings.HasPrefix(name, "__ir_") {
			out = append(out, name+"="+v.String())
		}
	}
	return out
}

// started is when this process began, for `uptime` where the system does not say.
var started = time.Now()
