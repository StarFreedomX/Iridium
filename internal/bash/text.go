package bash

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

// Text on Windows comes in several forms: CRLF, UTF-16 (PowerShell's > writes it), the system's
// code page (GBK on a Chinese one). To whoever reads it here it is UTF-8 with LF.

// ansi is text in the system's code page as UTF-8, toANSI back. Tests put their own.
var ansi, toANSI = fromCodePage, toCodePage

// textWriter turns text written to it into UTF-8 with LF, line by line. What begins as something
// else (a NUL in it) goes through as it is.
type textWriter struct {
	mu     sync.Mutex // jobs in the background write to the same output
	w      io.Writer
	begun  bool
	binary bool
	held   []byte // the end of a line not known whole yet
	err    error
}

func newTextWriter(w io.Writer) *textWriter { return &textWriter{w: w} }

func (t *textWriter) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.err != nil {
		return 0, t.err
	}
	if !t.begun && len(p) > 0 {
		t.begun = true
		t.binary = bytes.IndexByte(p[:min(len(p), 8192)], 0) >= 0
	}
	if t.binary {
		n, err := t.w.Write(p)
		t.err = err
		return n, err
	}
	b := p
	if len(t.held) > 0 {
		b = append(t.held, p...)
		t.held = nil
	}
	var out []byte
	for {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			break
		}
		out = append(append(out, plain(b[:i])...), '\n')
		b = b[i+1:]
	}
	// A line begun: written now as far as it is sure (a prompt, a progress line).
	if n := sure(b); n > 0 {
		out = append(out, b[:n]...)
		b = b[n:]
	}
	t.held = append([]byte(nil), b...)
	if len(out) > 0 {
		if _, t.err = t.w.Write(out); t.err != nil {
			return 0, t.err
		}
	}
	return len(p), nil
}

// Flush writes what was held back.
func (t *textWriter) Flush() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.held) > 0 && t.err == nil {
		b := t.held
		if utf8.Valid(b) {
			_, t.err = t.w.Write(b)
		} else {
			_, t.err = t.w.Write(ansi(b))
		}
	}
	t.held = nil
}

// plain is a line (its LF taken off) as UTF-8 without its CR.
func plain(b []byte) []byte {
	b = bytes.TrimSuffix(b, []byte{'\r'})
	if utf8.Valid(b) {
		return b
	}
	return ansi(b)
}

// sure is how much of the begun line b is UTF-8 for certain: up to a last \r (of a CRLF, maybe)
// and a last character not whole; none if it is not UTF-8.
func sure(b []byte) int {
	n := len(b)
	if n > 0 && b[n-1] == '\r' {
		n--
	}
	for i := 1; i <= utf8.UTFMax && i <= n; i++ {
		if c := b[n-i]; utf8.RuneStart(c) {
			if !utf8.FullRune(b[n-i : n]) {
				n -= i
			}
			break
		}
	}
	if !utf8.Valid(b[:n]) {
		return 0
	}
	return n
}

// pipeText is w for what a program writes: through a textWriter, unless w is one or a file on the
// disk, which gets what was written.
func pipeText(w io.Writer) (io.Writer, func()) {
	if _, ok := w.(*textWriter); ok || isFile(w) {
		return w, func() {}
	}
	t := newTextWriter(w)
	return t, t.Flush
}

// isFile: w is a file on the disk, or nothing (/dev/null).
func isFile(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && (fi.Mode().IsRegular() || fi.Mode()&os.ModeCharDevice != 0)
}

// The forms a whole file's text may have (decode).
type form int

const (
	formUTF8 form = iota
	formBOM       // UTF-8 with a mark before it
	formUTF16
	formUTF16BE
	formANSI
)

// decode is b as UTF-8, and the form it had.
func decode(b []byte) (string, form) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:]), formBOM
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return fromUTF16(b[2:], binary.LittleEndian), formUTF16
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return fromUTF16(b[2:], binary.BigEndian), formUTF16BE
	case !utf8.Valid(b) && bytes.IndexByte(b, 0) < 0:
		return string(ansi(b)), formANSI
	}
	return string(b), formUTF8
}

// encode is decode undone.
func encode(s string, f form) []byte {
	switch f {
	case formBOM:
		return append([]byte{0xEF, 0xBB, 0xBF}, s...)
	case formUTF16:
		return append([]byte{0xFF, 0xFE}, toUTF16(s, binary.LittleEndian)...)
	case formUTF16BE:
		return append([]byte{0xFE, 0xFF}, toUTF16(s, binary.BigEndian)...)
	case formANSI:
		return toANSI([]byte(s))
	}
	return []byte(s)
}

func fromUTF16(b []byte, o binary.ByteOrder) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = o.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

func toUTF16(s string, o binary.ByteOrder) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		o.PutUint16(b[2*i:], c)
	}
	return b
}

// lines reads text line by line.
type lines struct {
	r      *bufio.Reader
	begun  bool
	binary bool   // a NUL near its start
	eol    string // the last line's end: "\n", "\r\n", "" (the last without one)
	idle   func() // called before a read that may wait
}

func newLines(r io.Reader) *lines { return &lines{r: bufio.NewReaderSize(r, 64<<10)} }

// next is the next line as UTF-8, without its end.
func (l *lines) next() (string, bool) {
	if l.idle != nil && l.r.Buffered() == 0 {
		l.idle()
	}
	if !l.begun {
		l.begun = true
		head, _ := l.r.Peek(3)
		switch {
		case bytes.HasPrefix(head, []byte{0xEF, 0xBB, 0xBF}):
			l.r.Discard(3)
		case bytes.HasPrefix(head, []byte{0xFF, 0xFE}), bytes.HasPrefix(head, []byte{0xFE, 0xFF}):
			b, _ := io.ReadAll(l.r)
			s, _ := decode(b)
			l.r = bufio.NewReader(strings.NewReader(s))
		default:
			head, _ = l.r.Peek(l.r.Buffered())
			l.binary = bytes.IndexByte(head, 0) >= 0
		}
	}
	b, err := l.r.ReadBytes('\n')
	if err != nil && len(b) == 0 {
		return "", false
	}
	l.eol = ""
	if b[len(b)-1] == '\n' {
		l.eol, b = "\n", b[:len(b)-1]
		if len(b) > 0 && b[len(b)-1] == '\r' {
			l.eol, b = "\r\n", b[:len(b)-1]
		}
	}
	if !l.binary && !utf8.Valid(b) {
		b = ansi(b)
	}
	return string(b), true
}
