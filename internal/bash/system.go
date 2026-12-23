package bash

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"os/user"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/benhoyt/goawk/interp"
	"github.com/benhoyt/goawk/parser"
	"mvdan.cc/sh/v3/expand"
	shell_ "mvdan.cc/sh/v3/interp"
)

// wrappers are those that run another program.
var wrappers = map[string]bool{"env": true, "xargs": true, "timeout": true, "nohup": true, "setsid": true, "nice": true, "stdbuf": true, "sudo": true, "bash": true, "sh": true, "find": true}

func init() {
	tools = map[string]func(*tool) int{
		"grep": grep, "egrep": grep, "fgrep": grep, "sed": sed, "awk": awk, "gawk": awk,
		"cat": cat, "head": head, "tail": tail, "less": cat, "more": cat, "cut": cut, "sort": sorted, "uniq": uniq, "wc": wc, "tr": tr,
		"tac": tac, "rev": rev, "nl": nl, "paste": paste, "comm": comm, "tee": tee, "diff": diff, "cmp": cmpFiles,
		"ls": ls, "find": find, "mkdir": mkdir, "rmdir": rmdir, "rm": rm, "cp": cp, "mv": mv, "ln": ln, "touch": touch, "chmod": chmod,
		"mktemp": mktemp, "basename": basename, "dirname": dirname, "realpath": realpath, "readlink": realpath, "du": du, "stat": stat,
		"md5sum": sums, "sha1sum": sums, "sha256sum": sums, "sha512sum": sums, "base64": base64_, "xxd": xxd, "file": file,
		"date": date, "sleep": sleep, "seq": seq, "yes": yes, "which": which, "env": env, "printenv": env, "xargs": xargs, "timeout": timeout,
		"nohup": wrap, "setsid": wrap, "nice": wrap, "stdbuf": wrap, "sudo": wrap, "bash": bash, "sh": bash, "clear": func(*tool) int { return 0 },
		"uname": uname, "hostname": hostname, "whoami": whoami, "nproc": nproc, "uptime": uptime, "free": free, "df": df,
		"printf": printf, "ps": ps, "pgrep": pgrep, "pkill": pgrep, "kill": kill, "__job": newJob, "__end": endJob, "__pid": jobPid, "sync": func(*tool) int { return 0 },
	}
}

func awk(t *tool) int {
	o := &interp.Config{Argv0: "awk", Stdin: t.in, Output: t.out, Error: t.err, Environ: exportedPairs(t.hc.Env)}
	src := ""
	args := t.args
	fs := ""
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		a := args[0]
		args = args[1:]
		if a == "--" {
			break
		}
		take := func() string {
			if len(a) > 2 {
				return a[2:]
			}
			if len(args) == 0 {
				t.quit(2, "option %s needs a value", a)
			}
			v := args[0]
			args = args[1:]
			return v
		}
		switch a[1] {
		case 'F':
			fs = take()
		case 'v':
			k, v, ok := strings.Cut(take(), "=")
			if !ok {
				t.quit(2, "-v takes var=value")
			}
			o.Vars = append(o.Vars, k, v)
		case 'f':
			p := take()
			b, err := os.ReadFile(t.path(p))
			if err != nil {
				t.failed(p, err)
				return 2
			}
			s, _ := decode(b)
			src += s + "\n"
		default:
			t.quit(2, "option %s is not supported here", a)
		}
	}
	if src == "" {
		if len(args) == 0 {
			t.quit(2, "no program given")
		}
		src, args = args[0], args[1:]
	}
	if fs != "" {
		o.Vars = append(o.Vars, "FS", fs)
	}
	for _, a := range args {
		o.Args = append(o.Args, native(a))
	}
	// It opens files (its arguments, and those its program names) from the process's folder. No
	// other program here goes by that.
	if was, err := os.Getwd(); err == nil {
		defer os.Chdir(was)
	}
	if err := os.Chdir(t.hc.Dir); err != nil {
		t.fail("%v", err)
		return 2
	}
	// gawk's that people use, which it has not.
	o.Funcs = map[string]any{
		"systime": func() int { return int(time.Now().Unix()) },
		"strftime": func(f string, at ...float64) string {
			m := time.Now()
			if len(at) > 0 {
				m = time.Unix(int64(at[0]), 0)
			}
			return strftime(m, cmpOr(f, "%a %b %e %H:%M:%S %Z %Y"))
		},
	}
	prog, err := parser.ParseProgram([]byte(strings.ReplaceAll(src, "\r\n", "\n")), &parser.ParserConfig{Funcs: o.Funcs})
	if err != nil {
		t.fail("%v", err)
		return 2
	}
	code, err := interp.ExecProgram(prog, o)
	if err != nil {
		t.fail("%v", err)
		return 2
	}
	return code
}

func exportedPairs(env expand.Environ) []string {
	var out []string
	for _, kv := range exported(env) {
		k, v, _ := strings.Cut(kv, "=")
		out = append(out, k, v)
	}
	return out
}

func sums(t *tool) int {
	o := t.opts("cbtq", map[string]string{"check": "c", "quiet": "q", "status": "q"})
	sum := func(r io.Reader) string {
		var h hash.Hash
		switch t.name {
		case "md5sum":
			h = md5.New()
		case "sha1sum":
			h = sha1.New()
		case "sha512sum":
			h = sha512.New()
		default:
			h = sha256.New()
		}
		io.Copy(h, r)
		return hex.EncodeToString(h.Sum(nil))
	}
	if !o.has("c") {
		return t.each(o.rest, func(name string, r io.Reader) { t.printf("%s  %s\n", sum(r), name) })
	}
	ls, code := t.all(o.rest)
	for _, l := range ls {
		want, name, ok := strings.Cut(l, " ")
		if !ok {
			continue
		}
		name = strings.TrimLeft(name, " *")
		said := "FAILED open or read"
		if f, err := t.open(name); err == nil {
			if said = "FAILED"; strings.EqualFold(sum(f), want) {
				said = "OK"
			}
			f.Close()
		}
		if said != "OK" {
			code = 1
		}
		if said != "OK" || !o.has("q") {
			t.printf("%s: %s\n", name, said)
		}
	}
	return code
}

func base64_(t *tool) int {
	o := t.opts("dDiw:", map[string]string{"decode": "d", "wrap=": "w"})
	code := 0
	c2 := t.each(o.rest, func(_ string, r io.Reader) {
		b, _ := io.ReadAll(r)
		if o.has("d") || o.has("D") {
			b = bytes.Map(func(r rune) rune {
				if r <= ' ' {
					return -1
				}
				return r
			}, b)
			out := make([]byte, base64.StdEncoding.DecodedLen(len(b)))
			n, err := base64.StdEncoding.Decode(out, b)
			t.out.Write(out[:n])
			if err != nil {
				t.fail("invalid input")
				code = 1
			}
			return
		}
		s, wide := base64.StdEncoding.EncodeToString(b), 76
		if o.has("w") {
			wide = t.num(o.val["w"], "wrap size")
		}
		for ; wide > 0 && len(s) > wide; s = s[wide:] {
			t.out.WriteString(s[:wide] + "\n")
		}
		if t.out.WriteString(s); wide > 0 && s != "" {
			t.out.WriteString("\n")
		}
	})
	return code | c2
}

func xxd(t *tool) int {
	o := t.opts("pl:s:c:g:u", nil)
	return t.each(o.rest, func(_ string, r io.Reader) {
		if o.has("s") {
			io.CopyN(io.Discard, r, int64(t.num(o.val["s"], "offset")))
		}
		if o.has("l") {
			r = io.LimitReader(r, int64(t.num(o.val["l"], "length")))
		}
		b, _ := io.ReadAll(r)
		if o.has("p") {
			for i := 0; i < len(b); i += 30 {
				t.out.WriteString(hex.EncodeToString(b[i:min(len(b), i+30)]) + "\n")
			}
			return
		}
		for i := 0; i < len(b); i += 16 {
			row := b[i:min(len(b), i+16)]
			t.printf("%08x: ", i)
			for j := 0; j < 16; j++ {
				if j < len(row) {
					t.printf("%02x", row[j])
				} else {
					t.out.WriteString("  ")
				}
				if j%2 == 1 {
					t.out.WriteString(" ")
				}
			}
			t.out.WriteString(" ")
			for _, c := range row {
				if c < 32 || c > 126 {
					c = '.'
				}
				t.out.WriteByte(c)
			}
			t.out.WriteString("\n")
		}
	})
}

// file says a file's kind, of the few that are told apart by their first bytes.
func file(t *tool) int {
	o := t.opts("bi", map[string]string{"brief": "b", "mime-type": "i"})
	code := t.each(o.rest, func(name string, r io.Reader) {
		b := make([]byte, 64<<10)
		n, _ := io.ReadFull(r, b)
		b = b[:n]
		kind := "data"
		for _, m := range []struct{ head, says string }{{"\x89PNG", "PNG image data"}, {"\xFF\xD8\xFF", "JPEG image data"}, {"GIF8", "GIF image data"}, {"PK\x03\x04", "Zip archive data"},
			{"\x1F\x8B", "gzip compressed data"}, {"%PDF", "PDF document"}, {"MZ", "PE32 executable (Windows)"}, {"\x7FELF", "ELF executable"}, {"SQLite format 3", "SQLite 3.x database"},
			{"\xFF\xFE", "Unicode text, UTF-16, little-endian text"}, {"\xEF\xBB\xBF", "Unicode text, UTF-8 (with BOM) text"}} {
			if bytes.HasPrefix(b, []byte(m.head)) {
				kind = m.says
				break
			}
		}
		if kind == "data" && bytes.IndexByte(b, 0) < 0 {
			switch _, f := decode(b); {
			case n == 0:
				kind = "empty"
			case f == formANSI && sure(b) == 0:
				kind = "text in the system's code page"
			case bytes.IndexFunc(b, func(r rune) bool { return r > 127 }) >= 0:
				kind = "Unicode text, UTF-8 text"
			default:
				kind = "ASCII text"
			}
			if bytes.Contains(b, []byte("\r\n")) {
				kind += ", with CRLF line terminators"
			}
		}
		if !o.has("b") {
			t.out.WriteString(name + ": ")
		}
		t.out.WriteString(kind + "\n")
	})
	return code
}

func strftime(m time.Time, f string) string {
	var b strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' || i+1 >= len(f) {
			b.WriteByte(f[i])
			continue
		}
		i++
		trim := false
		if f[i] == '-' && i+1 < len(f) {
			trim = true
			i++
		}
		digits := 9
		if f[i] >= '1' && f[i] <= '9' && i+1 < len(f) && f[i+1] == 'N' {
			digits = int(f[i] - '0')
			i++
		}
		s := ""
		switch f[i] {
		case 'N':
			s = fmt.Sprintf("%09d", m.Nanosecond())[:digits]
		case 's':
			s = strconv.FormatInt(m.Unix(), 10)
		case 'j':
			s = fmt.Sprintf("%03d", m.YearDay())
		case 'u':
			s = strconv.Itoa((int(m.Weekday())+6)%7 + 1)
		case 'w':
			s = strconv.Itoa(int(m.Weekday()))
		case 'V':
			_, w := m.ISOWeek()
			s = fmt.Sprintf("%02d", w)
		case 'G':
			y, _ := m.ISOWeek()
			s = strconv.Itoa(y)
		case 'k':
			s = fmt.Sprintf("%2d", m.Hour())
		case 'n':
			s = "\n"
		case 't':
			s = "\t"
		case '%':
			s = "%"
		default:
			layout := map[byte]string{'Y': "2006", 'm': "01", 'd': "02", 'e': "_2", 'H': "15", 'I': "03", 'M': "04", 'S': "05", 'y': "06", 'F': "2006-01-02", 'T': "15:04:05", 'R': "15:04", 'D': "01/02/06",
				'a': "Mon", 'A': "Monday", 'b': "Jan", 'h': "Jan", 'B': "January", 'p': "PM", 'Z': "MST", 'z': "-0700", 'c': "Mon Jan _2 15:04:05 2006", 'x': "01/02/06", 'X': "15:04:05"}[f[i]]
			if layout == "" {
				b.WriteString("%" + f[i:i+1])
				continue
			}
			s = m.Format(layout)
		}
		if trim && len(s) > 1 {
			s = strings.TrimLeft(s, "0 ")
		}
		b.WriteString(s)
	}
	return b.String()
}

var (
	errDate = errors.New("invalid date") // internal: a program of the script says it
	ago     = regexp.MustCompile(`^([+-]?\d+)?\s*(sec|second|min|minute|hour|day|week|month|year)s?(\s+ago)?\b\s*`)
)

// parseDate is date -d's: a day, a time, both, @seconds, and "2 hours ago" after or alone.
func parseDate(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "@") {
		f, err := strconv.ParseFloat(s[1:], 64)
		return time.Unix(int64(f), int64((f-float64(int64(f)))*1e9)), err
	}
	day := func(d int) time.Time { return now.AddDate(0, 0, d) }
	at := now
	rest := s
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05 -0700", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02", "2006/01/02 15:04:05", "2006/01/02", "20060102", "Mon Jan _2 15:04:05 2006", time.RFC1123Z, time.RFC1123, "Jan _2 2006", "_2 Jan 2006"} {
		if t, err := time.ParseInLocation(l, s, now.Location()); err == nil {
			return t, nil
		}
	}
	if i := strings.IndexByte(s, ' '); i > 0 {
		if t, err := time.ParseInLocation("2006-01-02", s[:i], now.Location()); err == nil {
			at, rest = t, strings.TrimSpace(s[i:])
		}
	}
	rest = strings.ToLower(rest)
	for rest != "" {
		if m := ago.FindStringSubmatch(rest); m != nil {
			n := 1
			if m[1] != "" {
				n, _ = strconv.Atoi(m[1])
			}
			if m[3] != "" {
				n = -n
			}
			switch m[2] {
			case "sec", "second":
				at = at.Add(time.Duration(n) * time.Second)
			case "min", "minute":
				at = at.Add(time.Duration(n) * time.Minute)
			case "hour":
				at = at.Add(time.Duration(n) * time.Hour)
			case "day":
				at = at.AddDate(0, 0, n)
			case "week":
				at = at.AddDate(0, 0, 7*n)
			case "month":
				at = at.AddDate(0, n, 0)
			case "year":
				at = at.AddDate(n, 0, 0)
			}
			rest = rest[len(m[0]):]
			continue
		}
		w, after, _ := strings.Cut(rest, " ")
		switch w {
		case "now":
		case "today":
		case "yesterday":
			at = day(-1)
		case "tomorrow":
			at = day(1)
		case "midnight":
			at = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
		default:
			c, err := time.Parse("15:04:05", w)
			if err != nil {
				c, err = time.Parse("15:04", w)
			}
			if err != nil {
				return now, errDate
			}
			at = time.Date(at.Year(), at.Month(), at.Day(), c.Hour(), c.Minute(), c.Second(), 0, at.Location())
		}
		rest = strings.TrimSpace(after)
	}
	return at, nil
}

func date(t *tool) int {
	o := t.opts("ud:r:RI", map[string]string{"utc": "u", "date=": "d", "reference=": "r", "iso-8601": "I", "iso-8601=": "I", "rfc-3339=": "+3339", "rfc-email": "R"})
	at := time.Now()
	if tz := t.hc.Env.Get("TZ").String(); tz != "" {
		if l, err := time.LoadLocation(strings.TrimPrefix(tz, ":")); err == nil {
			at = at.In(l)
		}
	}
	if o.has("u") {
		at = at.UTC()
	}
	zone := at.Location()
	var err error
	if o.has("d") {
		if at, err = parseDate(o.val["d"], at); err != nil {
			t.quit(1, "invalid date '%s'", o.val["d"])
		}
		at = at.In(zone)
	}
	if o.has("r") {
		fi, err := os.Stat(t.path(o.val["r"]))
		if err != nil {
			t.quit(1, "%s: %v", o.val["r"], cause(err))
		}
		at = fi.ModTime().In(zone)
	}
	f := "%a %b %e %H:%M:%S %Z %Y"
	switch {
	case o.has("I"):
		f = "%F"
		if v := o.val["I"]; v == "seconds" {
			t.out.WriteString(at.Format("2006-01-02T15:04:05-07:00") + "\n")
			return 0
		}
	case o.has("R"):
		f = "%a, %d %b %Y %H:%M:%S %z"
	}
	for _, a := range o.rest {
		if strings.HasPrefix(a, "+") {
			f = a[1:]
		} else {
			t.quit(1, "setting the date is not supported here")
		}
	}
	t.out.WriteString(strftime(at, f) + "\n")
	return 0
}

func duration(s string) (time.Duration, bool) {
	unit := time.Second
	if s != "" {
		if i := strings.IndexByte("smhd", s[len(s)-1]); i >= 0 {
			unit = []time.Duration{time.Second, time.Minute, time.Hour, 24 * time.Hour}[i]
			s = s[:len(s)-1]
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	return time.Duration(f * float64(unit)), err == nil
}

func sleep(t *tool) int {
	var all time.Duration
	for _, a := range t.args {
		d, ok := duration(a)
		if !ok {
			t.quit(1, "invalid time interval '%s'", a)
		}
		all += d
	}
	select {
	case <-time.After(all):
		return 0
	case <-t.ctx.Done():
		return 1
	}
}

func seq(t *tool) int {
	sep, wide, form := "\n", false, ""
	args := t.args
	for len(args) > 0 {
		if args[0] == "-w" {
			wide = true
			args = args[1:]
		} else if args[0] == "-s" && len(args) > 1 {
			sep = args[1]
			args = args[2:]
		} else if args[0] == "-f" && len(args) > 1 {
			form = args[1]
			args = args[2:]
		} else if strings.HasPrefix(args[0], "-s") {
			sep = args[0][2:]
			args = args[1:]
		} else {
			break
		}
	}
	n, prec := []float64{1, 1, 1}, 0
	v := make([]float64, len(args))
	for i, a := range args {
		f, err := strconv.ParseFloat(a, 64)
		if err != nil {
			t.quit(1, "invalid floating point argument: '%s'", a)
		}
		v[i] = f
		if _, d, ok := strings.Cut(a, "."); ok {
			prec = max(prec, len(d))
		}
	}
	switch len(v) {
	case 1:
		n[2] = v[0]
	case 2:
		n[0], n[2] = v[0], v[1]
	case 3:
		n[0], n[1], n[2] = v[0], v[1], v[2]
	default:
		t.quit(1, "missing operand")
	}
	if n[1] == 0 {
		t.quit(1, "invalid Zero increment value: '0'")
	}
	width := 0
	if wide {
		width = max(len(strconv.FormatFloat(n[0], 'f', prec, 64)), len(strconv.FormatFloat(n[2], 'f', prec, 64)))
	}
	any := false
	for i := 0; !t.done(); i++ {
		x := n[0] + float64(i)*n[1]
		if n[1] > 0 && x > n[2]+1e-9 || n[1] < 0 && x < n[2]-1e-9 {
			break
		}
		if any {
			t.out.WriteString(sep)
		}
		any = true
		if form != "" {
			t.printf(form, x)
		} else {
			t.printf("%0*.*f", width, prec, x)
		}
	}
	if any {
		t.out.WriteString("\n")
	}
	return 0
}

func yes(t *tool) int {
	s := "y"
	if len(t.args) > 0 {
		s = strings.Join(t.args, " ")
	}
	for !t.done() {
		t.out.WriteString(s + "\n")
	}
	return 0
}

func which(t *tool) int {
	code, args, as := 0, t.args, ""
	// Asked by the shell's command -v, type or hash (shell.call).
	if len(args) > 0 && strings.HasPrefix(args[0], "--") {
		as, args = args[0], args[1:]
	}
	for _, n := range args {
		p, says := "/usr/bin/"+n, "%s is %s\n"
		if tools[n] == nil {
			at, err := shell_.LookPathDir(t.hc.Dir, t.hc.Env, n)
			switch {
			case strings.HasPrefix(n, "-"):
				continue
			case as != "" && shell_.IsBuiltin(n):
				p, says = n, "%s is a shell builtin\n"
			case err != nil:
				if code = 1; as == "--type" {
					fmt.Fprintf(t.err, "bash: type: %s: not found\n", n)
				}
				continue
			default:
				p = slash(at)
			}
		}
		switch {
		case as == "--type" && p == n:
			t.printf(says, n)
		case as == "--type":
			t.printf(says, n, p)
		case as != "--hash":
			t.out.WriteString(p + "\n")
		}
	}
	return code
}

// unset, as a value withEnv is given, takes the variable away.
const unset = "\x00"

// withEnv is env with these besides.
func withEnv(env expand.Environ, more map[string]string) expand.Environ {
	pairs := slices.DeleteFunc(exported(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return more[k] == unset
	})
	for k, v := range more {
		if v != unset {
			pairs = append(pairs, k+"="+v)
		}
	}
	return expand.ListEnviron(pairs...)
}

func env(t *tool) int {
	t.hc.Env = programEnv(t.hc.Env, t.hc.Dir)
	if t.name == "printenv" && len(t.args) > 0 {
		v := t.hc.Env.Get(t.args[0])
		if !v.IsSet() {
			return 1
		}
		t.out.WriteString(v.String() + "\n")
		return 0
	}
	more := map[string]string{}
	args := t.args
	for len(args) > 0 {
		if args[0] == "-u" && len(args) > 1 {
			more[args[1]] = unset
			args = args[2:]
		} else if k, v, ok := strings.Cut(args[0], "="); ok {
			more[k] = v
			args = args[1:]
		} else if args[0] == "-i" || args[0] == "-" {
			args = args[1:]
		} else {
			break
		}
	}
	if len(args) > 0 {
		return t.run(args, nil, more)
	}
	all := exported(withEnv(t.hc.Env, more))
	slices.Sort(all)
	for _, kv := range all {
		t.out.WriteString(kv + "\n")
	}
	return 0
}

func xargs(t *tool) int {
	// Its own options end at the command.
	args, zero, once, trace, empty := t.args, false, "", false, false
	most, par, sep := 0, 1, ""
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		a := args[0]
		args = args[1:]
		take := func() string {
			if len(a) > 2 {
				return a[2:]
			}
			if len(args) == 0 {
				t.quit(1, "option %s needs a value", a)
			}
			v := args[0]
			args = args[1:]
			return v
		}
		switch a[1] {
		case '0':
			zero = true
		case 'I':
			once = take()
		case 'i':
			once = "{}"
		case 'n', 'L':
			most = t.num(take(), "number")
		case 'P':
			if par = t.num(take(), "number"); par < 1 {
				par = 2 * runtime.NumCPU()
			}
		case 'd':
			sep = unescape(take())
		case 'r':
			empty = true
		case 't':
			trace = true
		case '-':
			switch a {
			case "--null":
				zero = true
			case "--no-run-if-empty":
				empty = true
			default:
				t.quit(1, "unrecognized option '%s'", a)
			}
		default:
			t.quit(1, "invalid option -- '%s'", a[1:])
		}
	}
	if len(args) == 0 {
		args = []string{"echo"}
	}
	b, _ := io.ReadAll(t.in)
	var items []string
	switch s := string(b); {
	case zero:
		items = strings.Split(strings.TrimSuffix(s, "\x00"), "\x00")
	case sep != "":
		items = strings.Split(strings.TrimSuffix(s, "\n"), sep)
	case once != "":
		for _, l := range strings.Split(s, "\n") {
			if l = strings.TrimSpace(strings.TrimSuffix(l, "\r")); l != "" {
				items = append(items, l)
			}
		}
	default:
		items = words(s)
	}
	if len(b) == 0 {
		items = nil
	}
	if len(items) == 0 && (empty || once != "" || zero) {
		return 0
	}
	var jobs [][]string
	switch {
	case once != "":
		for _, it := range items {
			j := make([]string, len(args))
			for i, a := range args {
				j[i] = strings.ReplaceAll(a, once, it)
			}
			jobs = append(jobs, j)
		}
	default:
		// Windows takes at most 32767 letters in a command line.
		for first := true; len(items) > 0 || first; first = false {
			j, n := slices.Clone(args), 0
			size := 0
			for len(items) > 0 && (most == 0 || n < most) && size+len(items[0]) < 24000 {
				j = append(j, items[0])
				size += len(items[0]) + 3
				items = items[1:]
				n++
			}
			if n == 0 && len(items) > 0 {
				t.quit(1, "argument line too long")
			}
			jobs = append(jobs, j)
		}
	}
	nothing, err := os.Open(os.DevNull)
	if err != nil {
		t.quit(1, "%v", err)
	}
	defer nothing.Close()
	code := 0
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, par)
	for _, j := range jobs {
		if t.done() {
			break
		}
		if trace {
			fmt.Fprintln(t.err, strings.Join(j, " "))
		}
		one := func(t *tool) {
			if c := t.run(j, nothing, nil); c != 0 {
				mu.Lock()
				code = 123
				if c == 127 || c == 126 {
					code = c
				}
				mu.Unlock()
			}
		}
		if par == 1 {
			one(t)
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			// What each says comes whole.
			var out, errs bytes.Buffer
			mine := *t
			mine.out, mine.err = newOut(&out), &errs
			one(&mine)
			mine.out.Flush()
			mu.Lock()
			defer mu.Unlock()
			t.out.Write(out.Bytes())
			t.err.Write(errs.Bytes())
		})
	}
	wg.Wait()
	return code
}

// words splits as xargs does: by blanks, ' " and \ quoting.
func words(s string) []string {
	var out []string
	var b strings.Builder
	in, quote := false, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				b.WriteByte(c)
			}
		case c == '\'' || c == '"':
			in, quote = true, c
		case c == '\\' && !onWindows && i+1 < len(s):
			i++
			in = true
			b.WriteByte(s[i])
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if in {
				out = append(out, b.String())
				b.Reset()
			}
			in = false
		default:
			in = true
			b.WriteByte(c)
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}

func timeout(t *tool) int {
	args := t.args
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		a := args[0]
		args = args[1:]
		if (a == "-k" || a == "-s" || a == "--kill-after" || a == "--signal") && len(args) > 0 {
			args = args[1:]
		}
	}
	if len(args) < 2 {
		t.quit(125, "missing operand")
	}
	d, ok := duration(args[0])
	if !ok {
		t.quit(125, "invalid time interval '%s'", args[0])
	}
	ctx, cancel := context.WithTimeout(t.ctx, d)
	defer cancel()
	mine := *t
	mine.ctx = ctx
	in, _ := t.hc.Stdin.(*os.File)
	code := mine.run(args[1:], in, nil)
	if ctx.Err() == context.DeadlineExceeded && t.ctx.Err() == nil {
		return 124
	}
	return code
}

// wrap is a program that only runs another: nohup, setsid, nice, stdbuf, sudo.
func wrap(t *tool) int {
	args := t.args
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		a := args[0]
		args = args[1:]
		if (a == "-n" || a == "-u" || a == "-g") && len(args) > 0 {
			args = args[1:]
		}
	}
	if len(args) == 0 {
		t.quit(1, "missing operand")
	}
	in, _ := t.hc.Stdin.(*os.File)
	return t.run(args, in, nil)
}

// bash is bash and sh: -c, a script, or one on the input.
func bash(t *tool) int {
	args := t.args
	command := false
	pre := ""
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		a := args[0]
		args = args[1:]
		if a == "--" {
			break
		}
		if a == "-s" || strings.HasPrefix(a, "--") {
			continue
		}
		if a == "-o" && len(args) > 0 {
			pre += "set -o " + args[0] + "\n"
			args = args[1:]
			continue
		}
		if strings.Contains(a, "c") {
			command = true
		}
		if f := strings.Map(func(r rune) rune {
			if strings.ContainsRune("eux", r) {
				return r
			}
			return -1
		}, a); f != "" {
			pre += "set -" + f + "\n"
		}
	}
	script, name := "", "bash"
	switch {
	case command:
		if len(args) == 0 {
			t.quit(2, "-c: option requires an argument")
		}
		script, args = args[0], args[1:]
		if len(args) > 0 {
			name, args = args[0], args[1:]
		}
	case len(args) > 0:
		b, err := os.ReadFile(t.path(args[0]))
		if err != nil {
			t.failed(args[0], err)
			return 127
		}
		script, _ = decode(b)
		name, args = args[0], args[1:]
	default:
		b, _ := io.ReadAll(t.in)
		script = string(b)
	}
	err := t.sh.sub(t.ctx, pre+script, name, args, t.out, t.err)
	var s shell_.ExitStatus
	if errors.As(err, &s) {
		return int(s)
	}
	return 0
}

func uname(t *tool) int {
	o := t.opts("asnrvmpio", map[string]string{"all": "a"})
	name := map[string]string{"windows": "Windows_NT", "darwin": "Darwin", "linux": "Linux"}[runtime.GOOS]
	host, _ := os.Hostname()
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686"}[runtime.GOARCH]
	all := []struct{ flag, val string }{{"s", name}, {"n", host}, {"r", release()}, {"m", arch}}
	var out []string
	for _, x := range all {
		if o.has("a") || o.has(x.flag) || len(o.all) == 0 && x.flag == "s" {
			out = append(out, x.val)
		}
	}
	t.out.WriteString(strings.Join(out, " ") + "\n")
	return 0
}

func hostname(t *tool) int {
	h, _ := os.Hostname()
	t.out.WriteString(h + "\n")
	return 0
}

func whoami(t *tool) int {
	name := t.hc.Env.Get("USER").String()
	if name == "" {
		if u, err := user.Current(); err == nil {
			name = u.Username
		}
	}
	t.out.WriteString(name + "\n")
	return 0
}

func nproc(t *tool) int { t.printf("%d\n", runtime.NumCPU()); return 0 }

func uptime(t *tool) int {
	d := upFor()
	days, rest := int(d.Hours())/24, d%(24*time.Hour)
	t.printf(" %s up ", time.Now().Format("15:04:05"))
	if days > 0 {
		t.printf("%d days, ", days)
	}
	t.printf("%d:%02d\n", int(rest.Hours()), int(rest.Minutes())%60)
	return 0
}

func free(t *tool) int {
	o := t.opts("hmgkb", map[string]string{"human": "h", "mebi": "m"})
	total, avail := memory()
	f := func(n uint64) string {
		switch {
		case o.has("h"):
			return sizes(int64(n)) + "i"
		case o.has("m"):
			return strconv.FormatUint(n>>20, 10)
		case o.has("g"):
			return strconv.FormatUint(n>>30, 10)
		case o.has("b"):
			return strconv.FormatUint(n, 10)
		}
		return strconv.FormatUint(n>>10, 10)
	}
	t.printf("%-7s %11s %11s %11s\n%-7s %11s %11s %11s\n", "", "total", "used", "available", "Mem:", f(total), f(total-avail), f(avail))
	return 0
}

func df(t *tool) int {
	o := t.opts("hkmTPa", map[string]string{"human-readable": "h", "output=": "+output"})
	f := func(n uint64) string {
		switch {
		case o.has("h"):
			return sizes(int64(n))
		case o.has("m"):
			return strconv.FormatUint(n>>20, 10)
		}
		return strconv.FormatUint(n>>10, 10)
	}
	at := o.rest
	if len(at) == 0 {
		at = drives()
	}
	head := "1K-blocks"
	if o.has("h") {
		head = "Size"
	}
	t.printf("%-12s %11s %11s %11s %4s %s\n", "Filesystem", head, "Used", "Avail", "Use%", "Mounted on")
	code := 0
	for _, p := range at {
		total, avail, err := disk(t.path(p))
		if err != nil {
			t.failed(p, err)
			code = 1
			continue
		}
		use := 0
		if total > 0 {
			use = int(((total-avail)*100 + total - 1) / total)
		}
		t.printf("%-12s %11s %11s %11s %3d%% %s\n", mountOf(t.path(p)), f(total), f(total-avail), f(avail), use, mountOf(t.path(p)))
	}
	return code
}

// proc is one running program.
type proc struct {
	pid, ppid int
	name      string
	line      string // its command line, or its name in [ ] where it is not told
	start     time.Time
	cpu       time.Duration
	rss       uint64
}

func (p proc) field(n string) string {
	since := time.Since(p.start)
	clock := func(d time.Duration, days bool) string {
		h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
		if days && h >= 24 {
			return fmt.Sprintf("%d-%02d:%02d:%02d", h/24, h%24, m, s)
		}
		if days && h == 0 {
			return fmt.Sprintf("%02d:%02d", m, s)
		}
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	switch n {
	case "pid", "pgid", "sid":
		return strconv.Itoa(p.pid)
	case "ppid":
		return strconv.Itoa(p.ppid)
	case "comm", "ucmd":
		return p.name
	case "args", "cmd", "command":
		return p.line
	case "rss", "rssize":
		return strconv.FormatUint(p.rss>>10, 10)
	case "vsz":
		return "0"
	case "etime":
		if p.start.IsZero() {
			return "-"
		}
		return clock(since, true)
	case "etimes":
		return strconv.Itoa(int(since.Seconds()))
	case "time", "cputime":
		return clock(p.cpu, false)
	case "pcpu", "%cpu", "c":
		if p.start.IsZero() || since <= 0 {
			return "0.0"
		}
		return fmt.Sprintf("%.1f", 100*p.cpu.Seconds()/since.Seconds())
	case "pmem", "%mem":
		total, _ := memory()
		if total == 0 {
			return "0.0"
		}
		return fmt.Sprintf("%.1f", 100*float64(p.rss)/float64(total))
	case "lstart":
		return p.start.Format("Mon Jan _2 15:04:05 2006")
	case "start", "stime", "start_time", "bsdstart":
		if since < 24*time.Hour {
			return p.start.Format("15:04")
		}
		return p.start.Format("Jan02")
	}
	return "-"
}

func ps(t *tool) int {
	var cols []string
	heads := map[string]string{"args": "COMMAND", "cmd": "CMD", "command": "COMMAND", "comm": "COMMAND", "pcpu": "%CPU", "pmem": "%MEM", "etime": "ELAPSED", "lstart": "STARTED", "etimes": "ELAPSED"}
	bare := false
	only := map[int]bool{}
	desc, by := false, ""
	args := t.args
	add := func(s string) {
		for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
			n, h, ok := strings.Cut(f, "=")
			if ok {
				if heads[n] = h; h == "" {
					bare = true
				}
			}
			cols = append(cols, n)
		}
	}
	full := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if v, ok := strings.CutPrefix(a, "--sort"); ok {
			if v = strings.TrimPrefix(v, "="); v == "" && i+1 < len(args) {
				i++
				v = args[i]
			}
			desc, by = strings.HasPrefix(v, "-"), strings.ToLower(strings.TrimLeft(v, "+-"))
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue // --no-headers and the like
		}
		for j, c := range strings.TrimPrefix(a, "-") {
			val := strings.TrimPrefix(a, "-")[j+1:]
			if strings.ContainsRune("opqC", c) {
				if val == "" && i+1 < len(args) {
					i++
					val = args[i]
				}
				if c == 'o' {
					add(val)
				} else {
					for _, p := range strings.FieldsFunc(val, func(r rune) bool { return r == ',' || r == ' ' }) {
						n, _ := strconv.Atoi(p)
						only[n] = true
					}
				}
				break
			}
			if c == 'u' && !strings.HasPrefix(a, "-") {
				full = "u"
			} else if c == 'f' && full == "" {
				full = "f"
			}
		}
	}
	if cols == nil {
		switch full {
		case "u":
			cols = []string{"user", "pid", "pcpu", "pmem", "vsz", "rss", "tty", "stat", "start", "time", "command"}
		case "f":
			cols = []string{"user", "pid", "ppid", "c", "stime", "tty", "time", "cmd"}
		default:
			cols = []string{"pid", "tty", "time", "cmd"}
		}
	}
	list := procs()
	if by != "" {
		num := func(p proc) float64 { f, _ := strconv.ParseFloat(p.field(by), 64); return f }
		slices.SortStableFunc(list, func(a, b proc) int {
			c := 0
			if x, y := num(a), num(b); x < y {
				c = -1
			} else if x > y {
				c = 1
			}
			if desc {
				c = -c
			}
			return c
		})
	}
	rows := [][]string{}
	if !bare && !slices.Contains(args, "--no-headers") {
		row := []string{}
		for _, c := range cols {
			row = append(row, cmpOr(heads[c], strings.ToUpper(c)))
		}
		rows = append(rows, row)
	}
	n := 0
	for _, p := range list {
		if len(only) > 0 && !only[p.pid] {
			continue
		}
		n++
		row := []string{}
		for _, c := range cols {
			row = append(row, p.field(c))
		}
		rows = append(rows, row)
	}
	wide := make([]int, len(cols))
	for _, r := range rows {
		for i, s := range r {
			wide[i] = max(wide[i], min(len(s), 40))
		}
	}
	for _, r := range rows {
		for i, s := range r {
			if i == len(r)-1 {
				t.out.WriteString(s)
			} else if left := cols[i] == "user" || cols[i] == "comm" || cols[i] == "command" || cols[i] == "args"; left {
				t.printf("%-*s ", wide[i], s)
			} else {
				t.printf("%*s ", wide[i], s)
			}
		}
		t.out.WriteByte('\n')
	}
	return b2i(n == 0)
}

func pgrep(t *tool) int {
	var rest []string
	flags := ""
	for i := 0; i < len(t.args); i++ {
		a := t.args[i]
		switch {
		case t.name == "pkill" && len(a) > 1 && a[0] == '-' && (a[1] >= '0' && a[1] <= '9' || a == "-TERM" || a == "-KILL" || a == "-INT" || a == "-HUP"):
		case a == "-u" || a == "-U" || a == "-P":
			i++
		case len(a) > 1 && a[0] == '-':
			flags += a[1:]
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != 1 {
		t.quit(2, "one pattern is needed")
	}
	fold := ""
	if strings.Contains(flags, "i") || onWindows {
		fold = "i"
	}
	re, _, err := compile(rest[0], extended, fold)
	if err != nil {
		t.quit(2, "%v", err)
	}
	code, n := 1, 0
	for _, p := range procs() {
		s := strings.TrimSuffix(p.name, ".exe")
		if strings.Contains(flags, "f") {
			s = p.line
		}
		hit := re.MatchString(s)
		if strings.Contains(flags, "x") {
			m := re.FindStringIndex(s)
			hit = m != nil && m[0] == 0 && m[1] == len(s)
		}
		if !hit || p.pid == os.Getpid() || p.pid == 0 {
			continue
		}
		code = 0
		n++
		switch {
		case t.name == "pkill":
			if err := end(p.pid); err != nil {
				t.fail("killing pid %d failed: %v", p.pid, cause(err))
			}
		case strings.Contains(flags, "c"):
		case strings.Contains(flags, "a"):
			t.printf("%d %s\n", p.pid, p.line)
		case strings.Contains(flags, "l"):
			t.printf("%d %s\n", p.pid, p.name)
		default:
			t.printf("%d\n", p.pid)
		}
	}
	if strings.Contains(flags, "c") {
		t.printf("%d\n", n)
	}
	return code
}

// kill ends processes by their numbers; -0 only asks whether each is there. Windows knows one way
// to end one.
func kill(t *tool) int {
	code, ask := 0, false
	args := t.args
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		a := args[0]
		args = args[1:]
		if a == "-0" {
			ask = true
		} else if a == "-s" && len(args) > 0 {
			args = args[1:]
		} else if a == "-l" {
			t.out.WriteString("HUP INT KILL TERM\n")
			return 0
		} else if a == "--" {
			break
		}
	}
	for _, a := range args {
		pid := t.num(strings.TrimPrefix(a, "-"), "process id")
		if ask {
			if !slices.ContainsFunc(procs(), func(p proc) bool { return p.pid == pid }) {
				t.fail("(%d) - No such process", pid)
				code = 1
			}
			continue
		}
		if err := endTree(pid); err != nil {
			t.fail("(%d) - %v", pid, cause(err))
			code = 1
		}
	}
	return code
}

func end(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return errors.New("No such process")
	}
	defer p.Release()
	return p.Kill()
}

// endTree ends pid and all it started.
func endTree(pid int) error {
	all := procs()
	var down func(pid int)
	down = func(pid int) {
		for _, p := range all {
			if p.ppid == pid && p.pid != pid {
				down(p.pid)
				_ = end(p.pid)
			}
		}
	}
	err := end(pid)
	down(pid)
	return err
}

// printf is the builtin's, with what the interpreter's own leaves out (%.2f, %5.1f, %e).
func printf(t *tool) int {
	args := t.args
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		t.quit(2, "usage: printf format [arguments]")
	}
	f, args, code := args[0], args[1:], 0
	// esc writes the \ at s[i], and is where it ends; \c ends all (%b's, too).
	esc := func(s string, i int) int {
		if i+1 >= len(s) {
			t.out.WriteByte('\\')
			return i
		}
		i++
		switch c := s[i]; c {
		case 'n', 't', 'r', 'a', 'b', 'f', 'v', '\\', '"', '\'':
			t.out.WriteByte(map[byte]byte{'n': '\n', 't': '\t', 'r': '\r', 'a': 7, 'b': 8, 'f': 12, 'v': 11, '\\': '\\', '"': '"', '\'': '\''}[c])
		case 'e', 'E':
			t.out.WriteByte(27)
		case 'c':
			panic(stop{code})
		case 'x', 'u', 'U':
			j := i + 1
			for j < len(s) && j <= i+map[byte]int{'x': 2, 'u': 4, 'U': 8}[c] && strings.IndexByte("0123456789abcdefABCDEF", s[j]) >= 0 {
				j++
			}
			n, err := strconv.ParseUint(s[i+1:j], 16, 32)
			if err != nil {
				t.out.WriteString(s[i-1 : i+1])
				break
			}
			if c == 'x' {
				t.out.WriteByte(byte(n))
			} else {
				t.out.WriteRune(rune(n))
			}
			i = j - 1
		case '0', '1', '2', '3', '4', '5', '6', '7':
			j := i
			for j < len(s) && j < i+3+b2i(c == '0') && s[j] >= '0' && s[j] <= '7' {
				j++
			}
			n, _ := strconv.ParseUint(s[i:j], 8, 32)
			t.out.WriteByte(byte(n))
			i = j - 1
		default:
			t.out.WriteByte('\\')
			t.out.WriteByte(c)
		}
		return i
	}
	for {
		took := false
		next := func() string {
			took = true
			if len(args) == 0 {
				return ""
			}
			a := args[0]
			args = args[1:]
			return a
		}
		num := func(s string) (n float64, whole int64) {
			if s == "" {
				return 0, 0
			}
			if s[0] == '\'' || s[0] == '"' {
				for _, r := range s[1:] {
					return float64(r), int64(r)
				}
			}
			if i, err := strconv.ParseInt(s, 0, 64); err == nil {
				return float64(i), i
			}
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.fail("%s: invalid number", s)
				code = 1
			}
			return v, int64(v)
		}
		for i := 0; i < len(f); i++ {
			switch {
			case f[i] == '\\':
				i = esc(f, i)
			case f[i] != '%' || i+1 >= len(f):
				t.out.WriteByte(f[i])
			case f[i+1] == '%':
				i++
				t.out.WriteByte('%')
			default:
				j := i + 1
				spec := "%"
				for j < len(f) && strings.IndexByte("-+ #0123456789.*'l", f[j]) >= 0 {
					switch f[j] {
					case '*':
						_, n := num(next())
						spec += strconv.FormatInt(n, 10)
					case '\'', 'l':
					default:
						spec += f[j : j+1]
					}
					j++
				}
				if j >= len(f) {
					t.quit(1, "`%s': missing format character", f[i:])
				}
				switch c := f[j]; c {
				case 's':
					t.printf(spec+"s", next())
				case 'q':
					t.printf(spec+"s", "'"+strings.ReplaceAll(next(), "'", `'\''`)+"'")
				case 'b':
					s := next()
					for k := 0; k < len(s); k++ {
						if s[k] == '\\' {
							k = esc(s, k)
						} else {
							t.out.WriteByte(s[k])
						}
					}
				case 'c':
					for _, r := range next() {
						t.out.WriteRune(r)
						break
					}
				case 'd', 'i':
					_, n := num(next())
					t.printf(spec+"d", n)
				case 'u':
					_, n := num(next())
					t.printf(spec+"d", uint64(n))
				case 'x', 'X', 'o':
					_, n := num(next())
					t.printf(spec+string(c), uint64(n))
				case 'f', 'F', 'e', 'E', 'g', 'G':
					n, _ := num(next())
					t.printf(spec+string(c), n)
				default:
					t.quit(1, "`%c': invalid format character", c)
				}
				i = j
			}
		}
		if len(args) == 0 || !took {
			return code
		}
	}
}
