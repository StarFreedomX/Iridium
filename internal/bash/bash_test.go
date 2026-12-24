package bash

import (
	"bytes"
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write testdata/cases.txt's answers anew, from this system's bash and GNU programs")

// TestMain: this test's program is `iridium bash` too, for a test that needs one.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "bash" {
		os.Exit(Main(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// folder is what the cases work on.
func folder(t *testing.T) string {
	dir := t.TempDir()
	put := func(p, s string) {
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("a.txt", "alpha 1\nbeta 22\ngamma 3\nBeta 4\n\ndelta 100\nalpha 1\n")
	put("b.txt", "alpha 1\nbeta 23\ngamma 3\nnew line\nBeta 4\n\ndelta 100\n")
	put("中文.md", "# 标题\n\n第一行 数据\n第二行 数据\nend\n")
	put("data.csv", "id,name,size\n3,cc,10K\n1,aa,2M\n2,bb,512\n10,dd,1G\n")
	put("src/main.go", "package main\n\nimport \"fmt\"\n\n// TODO: say more\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n\nfunc helper(x int) int { return x + 1 }\n")
	put("src/util/util.go", "package util\n\n// TODO(kumo): rename\nfunc Util() string { return \"u\" }\n")
	put("src/util/util_test.go", "package util\n\nfunc TestUtil() {}\n")
	put("src/node_modules/x/index.js", "console.log('TODO')\n")
	put("src/app.ts", "export const a = 1\nexport function b() {}\n")
	put("conf/app.json", "{\n  \"name\": \"demo\",\n  \"port\": 7810,\n  \"on\": true\n}\n")
	put("noeol.txt", "one\ntwo")
	put("log.txt", "2026-12-24 10:00:01 INFO start\n2026-12-24 10:00:02 ERROR db down\n2026-12-24 10:00:03 WARN slow 12ms\n2026-12-24 10:00:09 ERROR retry\n2026-12-24 10:01:00 INFO done\n")
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	filepath.WalkDir(dir, func(p string, _ os.DirEntry, _ error) error { return os.Chtimes(p, at, at) })
	return dir
}

var testEnv = []string{"LC_ALL=C.UTF-8", "TZ=UTC", "HOME=/home/x"}

type testCase struct{ script, want string }

// TestCases runs each command line of testdata/cases.txt: what this system's bash and GNU's
// programs answered (-update) is what this package answers, on any system.
func TestCases(t *testing.T) {
	const file = "testdata/cases.txt"
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cases []testCase
	for _, c := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n$$ ")[1:] {
		script, want, _ := strings.Cut(c, "\n--\n")
		cases = append(cases, testCase{strings.TrimSuffix(script, "\n"), want})
	}
	if *update {
		var out strings.Builder
		out.WriteString("Command lines, each with what bash and GNU's programs write and answer (go test -update).\n")
		for _, c := range cases {
			cmd := exec.Command("bash", "-c", c.script)
			cmd.Dir, cmd.Env = folder(t), append([]string{"PATH=" + os.Getenv("PATH")}, testEnv...)
			got, _ := cmd.Output()
			out.WriteString("\n$$ " + c.script + "\n--\n" + answer(got, cmd.ProcessState.ExitCode()))
		}
		if err := os.WriteFile(file, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp) // Windows': TMP
	t.Setenv("TMP", tmp)
	for _, c := range cases {
		var out, errs bytes.Buffer
		code := Run(context.Background(), c.script, Options{Dir: folder(t), Env: append(os.Environ(), testEnv...), Stdout: &out, Stderr: &errs})
		if got := answer(out.Bytes(), code); got != strings.TrimSuffix(c.want, "\n")+"\n" && got != c.want {
			t.Errorf("$ %s\ngot:\n%s\nwant:\n%s\nstderr: %s", c.script, got, c.want, errs.String())
		}
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "ir-sub-*")); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}

func answer(out []byte, code int) string {
	s := string(out)
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "<no end>\n"
	}
	return s + "[" + string(rune('0'+min(code, 9))) + "]\n"
}

// A script as Windows' programs write it: a byte order mark, CRLF.
func TestWindowsScript(t *testing.T) {
	var out bytes.Buffer
	if code := Run(context.Background(), "\ufeffecho a\r\necho b\r\n", Options{Dir: t.TempDir(), Stdout: &out, Stderr: &out}); code != 0 || out.String() != "a\nb\n" {
		t.Errorf("%d %q", code, out.String())
	}
}
