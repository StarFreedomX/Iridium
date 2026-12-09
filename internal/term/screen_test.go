package term

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func text(s *Screen) string {
	l, _ := s.Lines()
	return strings.Join(l, "\n")
}

func feed(cols, rows int, in string) *Screen {
	s := NewScreen(cols, rows)
	_, _ = s.Write([]byte(in))
	return s
}

func TestScreenCharacterAcrossWrites(t *testing.T) {
	s := NewScreen(10, 2)
	b := []byte("好的")
	for i := range b {
		_, _ = s.Write(b[i : i+1])
	}
	if got := text(s); got != "好的" {
		t.Fatalf("read %q", got)
	}
}

func TestScreenOtherScreen(t *testing.T) {
	s := feed(20, 4, "before\r\n$ vi\r\n\x1b[?1049h\x1b[2J\x1b[Hfile text\x1b[4;1H-- INSERT --")
	if got := text(s); got != "file text\n\n\n-- INSERT --" {
		t.Fatalf("a full-screen program's screen read %q", got)
	}
	if !s.Asking() {
		t.Fatal("a full-screen program is one that waits for typing")
	}
	_, _ = s.Write([]byte("\x1b[?1049l$ "))
	if got := text(s); got != "before\n$ vi\n$" {
		t.Fatalf("after it left, read %q", got)
	}
}

func TestScreenAnswers(t *testing.T) {
	s := NewScreen(20, 5)
	var got []string
	s.Reply = func(b []byte) { got = append(got, string(b)) }
	_, _ = s.Write([]byte("ab\r\ncd\x1b[6n\x1b[c\x1b[>c\x1b[5n"))
	want := []string{"\x1b[2;3R", "\x1b[?1;2c", "\x1b[>0;276;0c", "\x1b[0n"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("answered %q, want %q", got, want)
	}
}

func TestScreenResized(t *testing.T) {
	s := feed(10, 3, "1\r\n2\r\n3")
	s.Resize(20, 2)
	_, _ = s.Write([]byte("\r\n4"))
	if got := text(s); got != "1\n2\n3\n4" {
		t.Fatalf("read %q", got)
	}
	if c, r := s.Size(); c != 20 || r != 2 {
		t.Fatalf("size %d by %d", c, r)
	}
}

func TestScreenPastIsBounded(t *testing.T) {
	s := NewScreen(10, 2)
	for range histMax + 50 {
		_, _ = s.Write([]byte("x\r\n"))
	}
	l, dropped := s.Lines()
	if dropped != 49 || len(l) != histMax+1 {
		t.Fatalf("%d lines, %d dropped", len(l), dropped)
	}
}

// What real programs wrote to a terminal of 80 by 24 (testdata/screens/*.raw: ls, git, vi, less,
// man, nano, bash, python, wide characters…), read as xterm.js reads it (*.want, made with
// @xterm/headless 6.0.0: its lines, then the cursor and which screen): the page draws with
// xterm.js, and an agent must be told the same.
func TestScreenAsXterm(t *testing.T) {
	raws, _ := filepath.Glob("testdata/screens/*.raw")
	if len(raws) < 10 {
		t.Fatalf("%d recordings", len(raws))
	}
	for _, f := range raws {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".raw"), func(t *testing.T) {
			in, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(strings.TrimSuffix(f, ".raw") + ".want")
			if err != nil {
				t.Fatal(err)
			}
			// In pieces of every size, as it would come.
			for _, piece := range []int{len(in), 1, 7, 4096} {
				s := NewScreen(80, 24)
				for i := 0; i < len(in); i += piece {
					_, _ = s.Write(in[i:min(len(in), i+piece)])
				}
				which := "main"
				if s.onAlt {
					which = "alt"
				}
				got := text(s) + fmt.Sprintf("\n@%d,%d,%s\n", s.b.x, s.b.y, which)
				if got == string(want) {
					continue
				}
				gl, wl := strings.Split(got, "\n"), strings.Split(string(want), "\n")
				for i := range max(len(gl), len(wl)) {
					var g, w string
					if i < len(gl) {
						g = gl[i]
					}
					if i < len(wl) {
						w = wl[i]
					}
					if g != w {
						t.Fatalf("in pieces of %d, line %d of %d/%d:\n got %q\nwant %q", piece, i+1, len(gl), len(wl), g, w)
					}
				}
			}
		})
	}
}
