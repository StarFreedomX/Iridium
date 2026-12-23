package bash

import (
	"errors"
	"regexp"
	"strings"
)

// The kinds of pattern grep and sed take.
type kind int

const (
	basic    kind = iota // \( \) \{ \} \| are the marks
	extended             // ( ) { } | are
	perl
	fixed
)

var errBackref = errors.New(`\1 within a pattern is not supported here`) // internal: a program of the script says it

// compile is pattern as Go's regexp; keep is the group that is the match itself (\K, (?<=…)), 0
// the whole. GNU's take the longest of what matches first, Perl's the first.
func compile(pattern string, k kind, flags string) (re *regexp.Regexp, keep int, err error) {
	switch k {
	case fixed:
		pattern = regexp.QuoteMeta(pattern)
	case perl:
		pattern, keep, err = around(pattern)
	default:
		pattern, err = translate(pattern, k == extended)
	}
	if err != nil {
		return nil, 0, err
	}
	if flags != "" {
		pattern = "(?" + flags + ")" + pattern
	}
	re, err = regexp.Compile(pattern)
	if err != nil {
		return nil, 0, err
	}
	if k != perl {
		re.Longest()
	}
	return re, keep, nil
}

// around rewrites what Go's regexp has not: \K, a (?<=…) at the start, a (?=…) at the end. Each
// only says which part of the match is meant: a group of its own says it as well.
func around(p string) (string, int, error) {
	pre, post := "", ""
	if i := strings.Index(p, `\K`); i >= 0 {
		pre, p = p[:i], p[i+2:]
	} else if strings.HasPrefix(p, "(?<=") {
		if i := closing(p, 0); i > 0 {
			pre, p = p[4:i], p[i+1:]
		}
	}
	if i := strings.LastIndex(p, "(?="); i >= 0 && closing(p, i) == len(p)-1 {
		p, post = p[:i], p[i+3:len(p)-1]
	}
	if strings.Contains(p, "(?=") || strings.Contains(p, "(?!") || strings.Contains(p, "(?<") && !strings.Contains(p, "(?<n") {
		return "", 0, errors.New("lookaround is supported only as (?<=…) at the start and (?=…) at the end")
	}
	if pre == "" && post == "" {
		return p, 0, nil
	}
	re, err := regexp.Compile(pre)
	if err != nil {
		return "", 0, err
	}
	return "(?:" + pre + ")(" + p + ")(?:" + post + ")", re.NumSubexp() + 1, nil
}

// closing is where the ( at i of p is closed, -1 nowhere.
func closing(p string, i int) int {
	depth := 0
	for ; i < len(p); i++ {
		switch p[i] {
		case '\\':
			i++
		case '[':
			i = classEnd(p, i) - 1
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// classEnd is just past the […] at i of p.
func classEnd(p string, i int) int {
	j := i + 1
	if j < len(p) && p[j] == '^' {
		j++
	}
	if j < len(p) && p[j] == ']' {
		j++
	}
	for j < len(p) && p[j] != ']' {
		if p[j] == '[' && j+1 < len(p) && strings.IndexByte(":.=", p[j+1]) >= 0 {
			if e := strings.Index(p[j+2:], p[j+1:j+2]+"]"); e >= 0 {
				j += e + 4
				continue
			}
		}
		j++
	}
	return min(j+1, len(p))
}

// class is a POSIX […] as Go writes it: a \ in it is a \, but for \n, \t, \] and the like, which
// GNU's sed and people mean.
func class(c string) string {
	var b strings.Builder
	b.WriteByte('[')
	i := 1
	if i < len(c) && c[i] == '^' {
		b.WriteByte('^')
		i++
	}
	first := true
	for ; i < len(c)-1; i++ {
		switch {
		case c[i] == ']' && first:
			b.WriteString(`\]`)
		case c[i] == '[' && i+1 < len(c) && c[i+1] == ':':
			if e := strings.Index(c[i:], ":]"); e >= 0 {
				b.WriteString(c[i : i+e+2])
				i += e + 1
				break
			}
			b.WriteString(`\[`)
		case c[i] == '[':
			b.WriteString(`\[`)
		case c[i] == '\\' && i+1 < len(c)-1 && strings.IndexByte(`ntrdwsDWS\`, c[i+1]) >= 0:
			b.WriteString(c[i : i+2])
			i++
		case c[i] == '\\':
			b.WriteString(`\\`)
		default:
			b.WriteByte(c[i])
		}
		first = false
	}
	b.WriteByte(']')
	return b.String()
}

// translate is a POSIX pattern as Go's.
func translate(p string, ext bool) (string, error) {
	var b strings.Builder
	start := true // where a pattern, or a group or a choice in it, begins
	for i := 0; i < len(p); i++ {
		c := p[i]
		began := start
		start = false
		switch {
		case c == '[':
			e := classEnd(p, i)
			if p[e-1] != ']' || e-i < 3 {
				return "", errors.New("Unmatched [, [^, [:, [., or [=")
			}
			b.WriteString(class(p[i:e]))
			i = e - 1
		case c == '\\' && i+1 < len(p):
			i++
			switch d := p[i]; {
			case !ext && strings.IndexByte("(){}|+?", d) >= 0:
				if d == '{' && !strings.Contains(p[i:], `\}`) {
					return "", errors.New(`Unmatched \{`)
				}
				b.WriteByte(d)
				start = d == '(' || d == '|'
			case d == '<' || d == '>':
				b.WriteString(`\b`)
			case d == '`':
				b.WriteString(`\A`)
			case d == '\'':
				b.WriteString(`\z`)
			case d >= '1' && d <= '9':
				return "", errBackref
			case strings.IndexByte("wWsSbBntrdDfv", d) >= 0:
				b.WriteByte('\\')
				b.WriteByte(d)
			default:
				if d < 0x80 {
					b.WriteString(regexp.QuoteMeta(string(d)))
				} else {
					b.WriteByte(d)
				}
			}
		case c == '\\':
			return "", errors.New("Trailing backslash")
		case c == '*' && began:
			b.WriteString(`\*`)
		case ext && (c == '(' || c == '|'):
			b.WriteByte(c)
			start = true
		case ext && c == '{' && !repeat(p[i:]):
			b.WriteString(`\{`)
		case !ext && strings.IndexByte("(){}|+?", c) >= 0:
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '^' && !ext && !began:
			b.WriteString(`\^`)
		case c == '^':
			b.WriteByte(c)
			start = true
		case c == '$' && !ext && i+1 < len(p) && !strings.HasPrefix(p[i+1:], `\)`) && !strings.HasPrefix(p[i+1:], `\|`):
			b.WriteString(`\$`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

// repeat: p begins with {n}, {n,}, {n,m} or {,m}.
func repeat(p string) bool {
	e := strings.IndexByte(p, '}')
	return e > 1 && strings.Trim(p[1:e], "0123456789,") == ""
}
