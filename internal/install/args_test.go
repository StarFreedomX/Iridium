package install

import (
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/launchd"
)

// serve's options go into the unit and the task as given.
func TestArgs(t *testing.T) {
	u := UnitArgs("/opt/iridium", "/c.json", "", []string{"--no-server", "--join", "https://a", "--name", "my nas"})
	if !strings.Contains(u, `ExecStart=/opt/iridium serve -config /c.json --no-server --join https://a --name "my nas"`+"\n") {
		t.Fatalf("unit:\n%s", u)
	}
	x := TaskXML(`C:\i.exe`, `C:\c.json`, `PC\a`, "--join", "https://a", "--name", "my nas")
	if !strings.Contains(x, `<Arguments>serve -config &#34;C:\c.json&#34; --join https://a --name &#34;my nas&#34;</Arguments>`) {
		t.Fatalf("task:\n%s", x)
	}
}

// The command a service runs is read back from what Install writes, on each system.
func TestArgvOf(t *testing.T) {
	want := []string{"/opt/iridium", "serve", "-config", "/c d.json", "--no-server", "--name", `my "nas"`}
	unit := UnitArgs("/opt/iridium", "/c d.json", "", []string{"--no-server", "--name", `my "nas"`})
	plist := launchd.Job{Label: "iridium", Argv: want}.Plist()
	task := utf16File(TaskXML("/opt/iridium", "/c d.json", `PC\a`, "--no-server", "--name", `my "nas"`))
	for goos, b := range map[string][]byte{"linux": []byte(unit), "darwin": []byte(plist), "windows": task} {
		if got := argvOf(goos, b); !slices.Equal(got, want) {
			t.Errorf("%s: %q", goos, got)
		}
	}
	if got := argvOf("darwin", []byte("<plist><dict><key>Label</key><string>x</string></dict></plist>")); got != nil {
		t.Errorf("no ProgramArguments: %q", got)
	}
}
