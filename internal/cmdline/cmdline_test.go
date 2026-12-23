package cmdline

import (
	"slices"
	"strings"
	"testing"
)

func TestWindows(t *testing.T) {
	line := `dir "C:\Program Files" & echo 中文`
	if got := Windows(Cmd, line, "pwsh"); !slices.Equal(got, []string{"cmd.exe", "/d", "/s", "/c", line}) {
		t.Errorf("cmd: %q", got)
	}
	if got := Windows("", line, "pwsh"); got[0] != "cmd.exe" {
		t.Errorf("none said: %q", got)
	}
	ps := `Get-ChildItem "C:\Program Files" | % { $_.Name + ' 中文 😀' }; exit 3`
	got := Windows(PS, ps, `C:\Program Files\PowerShell\7\pwsh.exe`)
	want := []string{`C:\Program Files\PowerShell\7\pwsh.exe`, "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-OutputFormat", "Text", "-Command"}
	if len(got) != len(want)+1 || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("ps: %q", got)
	}
	// Nothing Go or Windows would quote: no space, no ".
	if strings.ContainsAny(got[len(want)], " \t\"") {
		t.Errorf("quoted on the way: %q", got[len(want)])
	}
	script, err := Unwrap(got[len(want)])
	if err != nil || script != Script(ps) {
		t.Errorf("round trip: %q %v", script, err)
	}
	// The line stands on its own: one ending in a comment does not swallow what follows it.
	if s := Script("Get-Item nope # why"); !strings.Contains(s, "\nGet-Item nope # why\n") {
		t.Errorf("not a line of its own: %q", s)
	}
	// UTF-16LE: "tr" is 74 00 72 00.
	if got := Encode("tr"); got != "dAByAA==" {
		t.Errorf("not UTF-16LE: %q", got)
	}
}

func TestCmdExeLine(t *testing.T) {
	line := `dir "C:\Program Files" & echo "a b"`
	got, ok := CmdExeLine(Windows(Cmd, line, "pwsh"))
	if !ok || got != `cmd.exe /d /s /c "dir "C:\Program Files" & echo "a b""` {
		t.Errorf("cmd: %q %v", got, ok)
	}
	if _, ok := CmdExeLine(Windows(PS, line, "pwsh")); ok {
		t.Error("ps taken as cmd.exe")
	}
	if _, ok := CmdExeLine([]string{"cmd.exe", "/c", line}); ok {
		t.Error("another cmd.exe argv taken")
	}
}

// The longest PowerShell line still fits Windows' command line, encoded, with a long path to it.
func TestTooLong(t *testing.T) {
	if _, most := TooLong(Cmd, strings.Repeat("x", MostCmd)); most != 0 {
		t.Error("cmd at its most refused")
	}
	if n, most := TooLong(Cmd, strings.Repeat("中", MostCmd+1)); n != MostCmd+1 || most != MostCmd {
		t.Errorf("cmd: %d %d", n, most)
	}
	if n, most := TooLong(PS, strings.Repeat("😀", MostPS/2+1)); n != MostPS+2 || most != MostPS {
		t.Errorf("ps, counted in UTF-16: %d %d", n, most)
	}
	line := strings.Repeat("x", MostPS)
	if _, most := TooLong(PS, line); most != 0 {
		t.Error("ps at its most refused")
	}
	n := 0
	for _, a := range Windows(PS, line, `C:\Program Files\PowerShell\7-preview\pwsh.exe`) {
		n += len(a) + 3 // a space, quotes
	}
	if n > 32767 {
		t.Errorf("ps at its most: %d", n)
	}
}

// Which shell which system takes (ir sh, ir cmd, ir ps): one not known takes any.
func TestFits(t *testing.T) {
	for _, c := range []struct {
		goos, with string
		want       error
	}{
		{"linux", "", nil}, {"darwin", Sh, nil}, {"linux", Cmd, ErrNotWindows}, {"darwin", PS, ErrNotWindows},
		{"windows", Cmd, nil}, {"windows", PS, nil}, {"windows", "", ErrWindows}, {"windows", Sh, ErrWindows},
		{"", PS, nil}, {"", Sh, nil},
	} {
		if err := Fits(c.goos, c.with); err != c.want {
			t.Errorf("Fits(%q, %q) = %v", c.goos, c.with, err)
		}
	}
}
