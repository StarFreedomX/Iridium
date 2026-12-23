// Package markdown tells where a text's code is (fenced, inline), the text whole or being written.
package markdown

import "strings"

// OutsideCode calls f with each index of s, a text still being written, that is in no code, till f
// returns false. open: s ends in code not closed yet.
func OutsideCode(s string, f func(i int) bool) (open bool) {
	n := len(s)
	atLineStart := true
	var fenceChar byte
	fenceLen := 0
	fenceIndent := 0
	for i := 0; i < n; {
		if atLineStart {
			if fenceLen == 0 {
				if ch, rLen, indent, lineEnd, ok := FenceOpen(s, i, true); ok {
					fenceChar, fenceLen, fenceIndent = ch, rLen, indent
					i = lineEnd
					continue
				}
			} else if lineEnd, ok := FenceClose(s, i, fenceChar, fenceLen, fenceIndent); ok {
				fenceChar, fenceLen, fenceIndent = 0, 0, 0
				i = lineEnd
				continue
			}
		}
		if fenceLen > 0 {
			nl := strings.IndexByte(s[i:], '\n')
			if nl < 0 {
				return true
			}
			i += nl + 1
			continue
		}
		if s[i] == '`' {
			k := i
			for k < n && s[k] == '`' {
				k++
			}
			if end := SpanEnd(s, k, k-i); end >= 0 {
				i = end
				atLineStart = false
				continue
			}
			// On the final streaming line, an unmatched backtick run (other than a trailing
			// escaped \` closing a code span) means inline code is currently open to EOF.
			if strings.IndexByte(s[k:], '\n') < 0 && !(i > 0 && s[i-1] == '\\' && k-i >= 2) {
				return true
			}
			i = k
			atLineStart = false
			continue
		}
		if !f(i) {
			return false
		}
		atLineStart = s[i] == '\n'
		i++
	}
	return fenceLen > 0
}

// InCode reports whether what is written next after s goes in code.
func InCode(s string) bool { return OutsideCode(s, func(int) bool { return true }) }

// FenceOpen checks whether line start i in s opens a Markdown fenced code block (``` or ~~~).
// Top-level fences have 0..3 leading spaces; list-indented fences (>3 leading spaces) are accepted
// when closed by a matching fence (or still open at EOF while streaming). Per CommonMark §4.5, a
// backtick fence's info string cannot contain backticks.
func FenceOpen(s string, i int, streaming bool) (ch byte, fenceLen, indent, lineEnd int, ok bool) {
	n := len(s)
	j := i
	for j < n && s[j] == ' ' {
		j++
	}
	indent = j - i
	if j >= n || (s[j] != '`' && s[j] != '~') {
		return 0, 0, 0, 0, false
	}
	ch = s[j]
	k := j
	for k < n && s[k] == ch {
		k++
	}
	runLen := k - j
	if runLen < 3 {
		return 0, 0, 0, 0, false
	}
	nl := strings.IndexByte(s[k:], '\n')
	info := s[k:]
	lineEnd = n
	if nl >= 0 {
		info = s[k : k+nl]
		lineEnd = k + nl + 1
	}
	if ch == '`' && strings.IndexByte(info, '`') >= 0 {
		return 0, 0, 0, 0, false
	}
	if indent > 3 && !hasIndentedFenceClose(s, lineEnd, ch, runLen, indent, streaming) {
		return 0, 0, 0, 0, false
	}
	return ch, runLen, indent, lineEnd, true
}

func hasIndentedFenceClose(s string, from int, fenceChar byte, fenceLen, openIndent int, streaming bool) bool {
	n := len(s)
	for i := from; i < n; {
		if _, ok := FenceClose(s, i, fenceChar, fenceLen, openIndent); ok {
			return true
		}
		nl := strings.IndexByte(s[i:], '\n')
		line := s[i:]
		next := n
		if nl >= 0 {
			line = s[i : i+nl]
			next = i + nl + 1
		}
		if streaming && strings.TrimSpace(line) != "" {
			sp := 0
			for sp < len(line) && line[sp] == ' ' {
				sp++
			}
			if sp < 4 {
				return false
			}
		}
		i = next
	}
	return streaming
}

// FenceClose checks whether line start i in s closes the fence FenceOpen found there before.
func FenceClose(s string, i int, fenceChar byte, fenceLen, openIndent int) (lineEnd int, ok bool) {
	n := len(s)
	maxIndent := max(3, openIndent)
	j := i
	for j < n && j-i < maxIndent && s[j] == ' ' {
		j++
	}
	if j >= n || s[j] != fenceChar {
		return 0, false
	}
	k := j
	for k < n && s[k] == fenceChar {
		k++
	}
	if k-j < fenceLen {
		return 0, false
	}
	nl := strings.IndexByte(s[k:], '\n')
	tail := s[k:]
	lineEnd = n
	if nl >= 0 {
		tail = s[k : k+nl]
		lineEnd = k + nl + 1
	}
	if strings.TrimSpace(tail) != "" {
		return 0, false
	}
	return lineEnd, true
}

// SpanEnd scans forward from index from within the current paragraph (stopping at a
// blank line or fenced code block opening line) for the next maximal backtick run of exact length
// runLen, returning the index immediately after that closing run, or -1 if none exists.
func SpanEnd(s string, from, runLen int) int {
	n := len(s)
	for p := from; p < n; {
		switch s[p] {
		case '\n':
			lineStart := p + 1
			if BlankLine(s, lineStart) {
				return -1
			}
			if _, _, _, _, ok := FenceOpen(s, lineStart, false); ok {
				return -1
			}
			p = lineStart
		case '`':
			q := p
			for q < n && s[q] == '`' {
				q++
			}
			if q-p == runLen {
				return q
			}
			p = q
		default:
			p++
		}
	}
	return -1
}

// BlankLine: line start i in s is a line with nothing on it.
func BlankLine(s string, i int) bool {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r') {
		i++
	}
	return i < len(s) && s[i] == '\n'
}
