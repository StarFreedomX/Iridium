package bash

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

const onWindows = runtime.GOOS == "windows"

// native is the path p names, as the system takes it.
func native(p string) string {
	switch {
	case p == "/dev/null":
		return os.DevNull
	case !onWindows:
		return p
	case embedded.MatchString(p):
		return native(p[embedded.FindStringSubmatchIndex(p)[2]:])
	case len(p) == 2 && p[1] == ':' && letter(p[0]):
		return p + `\`
	case p == "/tmp" || strings.HasPrefix(p, "/tmp/"):
		return filepath.Join(os.TempDir(), p[4:])
	case len(p) >= 2 && p[0] == '/' && letter(p[1]) && (len(p) == 2 || p[2] == '/'):
		return strings.ToUpper(p[1:2]) + `:\` + strings.ReplaceAll(strings.TrimLeft(p[2:], "/"), "/", `\`)
	}
	return p
}

// embedded is a whole path the interpreter put under the shell's folder, not knowing it for one:
// /c/work/D:/x.
var embedded = regexp.MustCompile(`^/(?:.*/)?([A-Za-z]:)(?:[\\/]|$)`)

// rooted is p, C:\a or relative, as the interpreter takes it on Windows: /c/a. Its paths then go
// by / alone, what a * finds too, as in a bash there.
func rooted(p string) string {
	if !onWindows || strings.HasPrefix(p, `\\`) {
		return p
	}
	p = strings.ReplaceAll(p, `\`, "/")
	if len(p) >= 2 && p[1] == ':' && letter(p[0]) {
		return "/" + strings.ToLower(p[:1]) + p[2:]
	}
	return p
}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// within is p, relative to dir, as the system takes it.
func within(dir, p string) string {
	p = native(p)
	if p == os.DevNull || filepath.IsAbs(p) {
		return p
	}
	if onWindows && strings.HasPrefix(p, "/") {
		drive := filepath.VolumeName(dir)
		if drive == "" {
			drive = filepath.VolumeName(os.Getenv("SystemRoot"))
		}
		return drive + filepath.FromSlash(p)
	}
	return filepath.Join(dir, p)
}

// slash is p as a command line writes it.
func slash(p string) string {
	if onWindows {
		return strings.ReplaceAll(p, `\`, "/")
	}
	return p
}

var unixPath = regexp.MustCompile(`^(-[A-Za-z]|--?[\w-]+=|\w+=)?(/tmp$|/tmp/|/[A-Za-z]/)`)

// msysFlag is a Windows program's flag as one writes it in Git's bash: cmd //c.
var msysFlag = regexp.MustCompile(`^//[A-Za-z?]\w*$`)

// unixArg is an argument for one of the computer's programs, which knows no /c/x and no /tmp: such
// a path as a whole, or an option's (--out=/c/x, -I/c/x).
func unixArg(a string) string {
	if onWindows && msysFlag.MatchString(a) {
		return a[1:]
	}
	m := unixPath.FindStringSubmatchIndex(a)
	if !onWindows || m == nil {
		return a
	}
	at := native(a[m[4]:])
	if _, err := os.Stat(filepath.VolumeName(at) + `\`); err != nil {
		return a
	}
	return a[:m[4]] + slash(at)
}

func splitUnix(p string) (dir, base string) {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}

var drive = regexp.MustCompile(`^[A-Za-z]:\\`)

// drivePaths reads an unquoted C:\a\b as C:/a/b: to bash each \ only quotes the letter after it,
// and C:ab is never what was meant.
func drivePaths(f *syntax.File) {
	fix := func(w *syntax.Word) {
		if w == nil || len(w.Parts) == 0 {
			return
		}
		first, ok := w.Parts[0].(*syntax.Lit)
		if !ok || !drive.MatchString(first.Value) {
			return
		}
		for _, p := range w.Parts {
			if l, ok := p.(*syntax.Lit); ok {
				l.Value = backslashes(l.Value)
			}
		}
	}
	syntax.Walk(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Word:
			fix(n)
		}
		return true
	})
}

// workingDir makes $PWD what pwd writes, a path every program takes: the interpreter's own is
// rooted's.
func workingDir(f *syntax.File) {
	fix := func(parts []syntax.WordPart) {
		for i, p := range parts {
			if x, ok := p.(*syntax.ParamExp); ok && x.Param != nil && x.Param.Value == "PWD" && x.Exp == nil && x.Repl == nil && x.Slice == nil && x.Index == nil && !x.Length && !x.Excl {
				parts[i] = &syntax.CmdSubst{Left: x.Pos(), Right: x.End(), Stmts: []*syntax.Stmt{{Position: x.Pos(), Cmd: &syntax.CallExpr{
					Args: []*syntax.Word{{Parts: []syntax.WordPart{&syntax.Lit{ValuePos: x.Pos(), ValueEnd: x.End(), Value: "pwd"}}}},
				}}}}
			}
		}
	}
	syntax.Walk(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Word:
			fix(n.Parts)
		case *syntax.DblQuoted:
			fix(n.Parts)
		}
		return true
	})
}

// backslashes makes each \ a /, but for one that quotes a space or another mark.
func backslashes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == '\\' {
			i++
		} else if i+1 < len(s) && strings.IndexByte(` ()&;'"$|<>`, s[i+1]) >= 0 {
			b.WriteString(s[i : i+2])
			i++
			continue
		}
		b.WriteByte('/')
	}
	return b.String()
}

// cause is an error's reason in the words a Unix program says it, whatever language Windows is in.
func cause(err error) error {
	for _, c := range []struct {
		is   error
		says string
	}{{fs.ErrNotExist, "No such file or directory"}, {fs.ErrPermission, "Permission denied"}, {fs.ErrExist, "File exists"}} {
		if errors.Is(err, c.is) {
			return errors.New(c.says)
		}
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err
	}
	return err
}

// why is err with its path, in those words.
func why(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return slash(pe.Path) + ": " + cause(err).Error()
	}
	return cause(err).Error()
}

// programEnv is env for a program run in dir: the paths a script wrote as bash does (/c/x) as
// Windows writes them.
func programEnv(env expand.Environ, dir string) expand.Environ {
	if !onWindows {
		return env
	}
	more := map[string]string{"PWD": slash(dir)}
	for name, v := range env.Each {
		if !v.Exported || v.Kind != expand.String || name == "PWD" {
			continue
		}
		now := unixArg(v.Str)
		if strings.EqualFold(name, "PATH") {
			now = pathList(v.Str)
		}
		if now != v.Str {
			more[name] = now
		}
	}
	return withEnv(env, more)
}

// pathList is a PATH as Windows takes it where a script wrote one as bash does (~/bin:$PATH):
// parted by ;, with a : in each.
func pathList(was string) string {
	var out []string
	for _, e := range strings.Split(was, ";") {
		from := 0
		for i := 0; i < len(e); i++ {
			if e[i] == ':' && !(i == from+1 && letter(e[from]) && i+1 < len(e) && strings.IndexByte(`\/`, e[i+1]) >= 0) {
				out = append(out, native(e[from:i]))
				from = i + 1
			}
		}
		out = append(out, native(e[from:]))
	}
	return strings.Join(out, ";")
}
