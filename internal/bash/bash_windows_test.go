package bash

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// What only Windows has: drives, code pages, CRLF, its own programs, its processes. {D} is the
// folder as C:/…, {U} as /c/…, {W} as C:\….
func TestWindows(t *testing.T) {
	dir := folder(t)
	put := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("crlf.txt", []byte("one 1\r\ntwo 2\r\nthree 3\r\n"))
	u := utf16.Encode([]rune("\ufeff第一行\r\nsecond\r\n"))
	b := make([]byte, 0, 2*len(u))
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	put("utf16.txt", b)
	put("p.py", []byte("import sys, os\nprint('参数', sys.argv[1:], os.getcwd() == sys.argv[1] if len(sys.argv) > 1 else '')\n"))
	put("run.sh", []byte("#!/bin/bash\necho \"$0 $# $1\"\nexit 3\n"))
	put("t.bat", []byte("@echo bat %1 %2\r\n@exit /b 4\r\n"))
	slashed := filepath.ToSlash(dir)
	for _, c := range []struct{ script, want string }{
		// Where it is.
		{`pwd; echo $PWD; echo "$PWD/x"`, "{D}\n{D}\n{D}/x\n[0]"},
		{`cd src && pwd && cd .. && pwd; cd - >/dev/null; pwd`, "{D}/src\n{D}\n{D}/src\n[0]"},
		{`cd {D}/src && ls`, "app.ts\nmain.go\nnode_modules\nutil\n[0]"},
		{`cd {U}/src && ls *.go && ls {U}/src/*.ts`, "main.go\n{U}/src/app.ts\n[0]"},
		{`cd {W}\src && ls -d */`, "node_modules/\nutil/\n[0]"},
		{`cd '{W}\src\util' && pwd`, "{D}/src/util\n[0]"},
		{`ls {D}/*.csv; for f in {W}\src\*.go; do echo "$f"; done`, "{D}/data.csv\n{D}/src/main.go\n[0]"},
		{`cat '{W}\noeol.txt'; echo; cat {W}\noeol.txt | wc -c`, "one\ntwo\n7\n[0]"},
		{`[ -f '{W}\a.txt' ] && [ -d {D}/src ] && [ -e {U}/src ] && [ ! -e {D}/no ] && echo yes`, "yes\n[0]"},
		{`echo hi > {W}\out.txt; cat < {U}/out.txt; rm {D}/out.txt; ls {D}/out.txt 2>&1`, "hi\nls: cannot access '{D}/out.txt': No such file or directory\n[2]"},
		{`cat < nothere`, "[1]"},
		{`cd ~ && [ "$(pwd)" = "$HOME" ] && cd && [ "$PWD" = "$HOME" ] && echo home`, "home\n[0]"},
		{`cd / && pwd; cd /tmp && [ -d "$PWD" ] && echo t`, "C:/\nt\n[0]"},
		{`mkdir -p gone/x && cd gone && awk 'BEGIN{print 1}' && cd .. && rm -rf gone && ls -d gone 2>/dev/null`, "1\n[2]"},
		// Names that differ in case alone.
		{`f=1; F=2; echo $f$F; for path in a b; do echo $path; done; ls >/dev/null && echo $PATH | grep -ic windows`, "12\na\nb\n1\n[0]"},
		// Text.
		{`cat 中文.md | head -3 | tail -1; grep -c 数据 中文.md`, "第一行 数据\n2\n[0]"},
		{`cat crlf.txt | awk '{print $2 "|"}'; grep -n 'two 2$' crlf.txt; [ "$(head -1 crlf.txt)" = "one 1" ] && echo same`, "1|\n2|\n3|\n2:two 2\nsame\n[0]"},
		{`sed -i 's/two/TWO/' crlf.txt && od -c crlf.txt 2>/dev/null; xxd -p crlf.txt`, "*"},
		{`cat utf16.txt; grep -c 第一行 utf16.txt`, "第一行\nsecond\n1\n[0]"},
		{`cat a.txt | sort | uniq -d; cmd /c "echo 中文" | cat`, "alpha 1\n中文\n[0]"},
		{`cmd /c "dir nothere.zzz" >/dev/null 2>&1 || echo failed`, "failed\n[0]"},
		{`ipconfig | grep -c IPv4 | awk '{print ($1>0)}'`, "1\n[0]"},
		// Programs.
		{`python3 p.py '{W}' b`, "参数 ['{Q}', 'b'] True\n[0]"},
		{`python3 - <<'X'
print("你好", 1+1)
X`, "你好 2\n[0]"},
		{`python3 -c 'import sys; print(sys.argv[1:])' "a b" 'c"d' '' '\' '*.txt' {U}/a.txt --x={U}/b`, `['a b', 'c"d', '', '\\', '*.txt', '{D}/a.txt', '--x={D}/b']` + "\n[0]"},
		{`A={U}/z python3 -c 'import os; print(os.environ["A"], os.environ["PWD"])'`, "{D}/z {D}\n[0]"},
		{`./run.sh x y; echo $?; bash run.sh z; sh -c 'echo $0 $1' n m`, "./run.sh 2 x\n3\nrun.sh 1 z\nn m\n[0]"},
		{`./t.bat 1 2; echo $?`, "bat 1 2\n4\n[0]"},
		{`nothere; echo $?`, "127\n[0]"},
		{`command -v python3 >/dev/null && command -v grep nothere; which cmd | grep -ic cmd.exe; type cd ls; hash ls && echo ok`, "/usr/bin/grep\n1\ncd is a shell builtin\nls is /usr/bin/ls\nok\n[0]"},
		{`env | grep ^PWD=; [ "$TMPDIR" = "$(env | sed -n 's/^TMPDIR=//p')" ] && [ -d "$TMPDIR" ] && echo t; X=1 env -u X | grep -c ^X=`, "PWD={D}\nt\n0\n[1]"},
		{`diff <(sort a.txt) <(sort b.txt)`, "4,5c4\n< alpha 1\n< beta 22\n---\n> beta 23\n7a7\n> new line\n[1]"},
		{`python3 -c 'import sys; print(len(open(sys.argv[1]).read()))' <(printf abc)`, "3\n[0]"},
		{`PATH={U}/conf:$PATH; python3 -c 'import os; print(os.environ["PATH"].split(";")[0])'`, "{V}\\conf\n[0]"},
		// Processes.
		{`sleep 30 & p=$!; kill $p; wait $p 2>/dev/null; echo ended`, "ended\n[0]"},
		{`python3 -c 'import time; time.sleep(20)' ir-bash-mark & sleep 1.5; pgrep -f ir-bash-mark | wc -l | awk '{print ($1>0)}'; ps aux | grep -v grep | grep -c 'sleep(20). ir-bash-mark'; pkill -f 'sleep.20.. ir-bash-mark'; sleep 0.5; pgrep -f 'sleep.20.. ir-bash-mark' | wc -l`, "1\n1\n0\n[0]"},
		{`python3 -c 'import time; time.sleep(25)' & p=$!; sleep 0.5; kill $p; wait $p; pgrep -f 'sleep.25.' | wc -l`, "0\n[0]"},
		{`python3 -m http.server 18397 --bind 127.0.0.1 >web.log 2>&1 & sleep 2; curl -s http://127.0.0.1:18397/noeol.txt; kill %1; sleep 0.5; curl -s http://127.0.0.1:18397/ || echo " gone"`, "one\ntwo gone\n[0]"},
		{`nohup python3 -c 'import time; time.sleep(1.5); print("on")' > on.log 2>&1 &`, "[0]"},
		{`sleep 3; cat on.log`, "on\n[0]"},
		{`python3 -c 'import time; time.sleep(26)' & echo $! > pid`, "[0]"},
		{`ps -p $(cat pid) | grep -c python; kill $(cat pid); sleep 0.3; kill -0 $(cat pid) 2>/dev/null || echo ended`, "1\nended\n[0]"},
		{`cmd //c echo hi; reg query 'HKCU\Environment' 2>&1 | head -2 | tail -1`, "hi\nHKEY_CURRENT_USER\\Environment\n[0]"},
		{`timeout 1 python3 -c 'import time; time.sleep(20)'; echo $?`, "124\n[0]"},
		{`df -h / | tail -1 | grep -c %; free -m | grep -c Mem; uname -s | cut -c1-5; nproc | grep -c '[0-9]'; uptime | grep -c up`, "*"},
		{`echo a b c | xargs -n1 cmd /c echo`, "a\nb\nc\n[0]"},
		{`find . -name '*.go' -exec grep -l TODO {} + | sort; find {D}/src -name '*.ts'`, "./src/main.go\n./src/util/util.go\n{D}/src/app.ts\n[0]"},
		{`curl -s -o /dev/null -w '%{exitcode}\n' http://127.0.0.1:1/ ; tar -cf x.tar a.txt && tar -tf x.tar`, "7\na.txt\n[0]"},
	} {
		in := func(s string) string {
			return strings.NewReplacer("{D}", slashed, "{U}", rooted(dir), "{W}", dir, "{Q}", strings.ReplaceAll(dir, `\`, `\\`), "{V}", strings.ToUpper(dir[:1])+dir[1:]).Replace(s)
		}
		script, want := in(c.script), in(c.want)
		var out, errs bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		from := time.Now()
		code := Run(ctx, script, Options{Dir: dir, Env: os.Environ(), Stdout: &out, Stderr: &errs})
		defer cancel() // not now: what it left in the background runs on
		got := strings.TrimSuffix(answer(out.Bytes(), code), "\n")
		if c.want == "*" {
			t.Logf("$ %s\n%s\n%s", script, got, errs.String())
		} else if got != want {
			t.Errorf("$ %s\ngot:\n%s\nwant:\n%s\nstderr: %s", script, got, want, errs.String())
		}
		if took := time.Since(from); took > 4*time.Second {
			t.Logf("$ %s took %v", script, took)
		}
		if n := regexp.MustCompile(`\r`).FindStringIndex(out.String()); n != nil {
			t.Errorf("$ %s: a CR in what it wrote", script)
		}
	}
}
