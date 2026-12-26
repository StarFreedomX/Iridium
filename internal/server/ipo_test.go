package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ipo"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
)

func ipoCountLines(t *testing.T, p string) int {
	t.Helper()
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return 0
	}
	return len(strings.Split(s, "\n"))
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// writeRealShellFakeADB executes the actual base64-encoded shell script sent by ipo via /bin/sh,
// redirecting /data/local/tmp to fakeTmpDir and stubbing only Android-specific utilities (dumpsys, getprop, screencap).
func writeRealShellFakeADB(t *testing.T, fakeTmpDir, countFile, tamperPushFile string) string {
	t.Helper()
	binDir := t.TempDir()
	const tinyPNGB64 = "iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEElEQVR4nGP4z8AARAwQCgAf7gP9i18U1AAAAABJRU5ErkJggg=="
	writeStub := func(name, body string) {
		p := filepath.Join(binDir, name)
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeStub("getprop", "#!/bin/sh\necho x86_64\n")
	writeStub("dumpsys", "#!/bin/sh\nif [ \"$1\" = \"power\" ]; then echo 'mWakefulness=Awake'; fi\nexit 0\n")
	writeStub("screencap", "#!/bin/sh\necho '"+tinyPNGB64+"' | base64 -d\n")

	tamperLine := ""
	if tamperPushFile != "" {
		tamperLine = `cp ` + shQuote(tamperPushFile) + ` "$dst"`
	} else {
		tamperLine = `cp "$src" "$dst"`
	}
	script := `#!/bin/sh
echo x >> ` + shQuote(countFile) + `
FAKE_TMP=` + shQuote(fakeTmpDir) + `
export PATH=` + shQuote(binDir) + `:"$PATH"
if [ "$1" = "-s" ] && [ "$3" = "push" ]; then
  src="$4"
  dst=$(printf '%s' "$5" | sed "s|/data/local/tmp|$FAKE_TMP|g")
  mkdir -p "$(dirname "$dst")"
  ` + tamperLine + `
  exit 0
fi
if [ "$1" = "-s" ] && [ "$3" = "shell" ]; then
  cmd="$4"
  case "$cmd" in
    "getprop ro.product.cpu.abi")
      echo "x86_64"
      exit 0
      ;;
    "echo "*" | base64 -d | sh")
      b64=$(printf '%s' "$cmd" | sed 's/^echo //; s/ | base64 -d | sh$//')
      decoded=$(printf '%s' "$b64" | base64 -d | sed "s|/data/local/tmp|$FAKE_TMP|g")
      printf '%s\n' "$decoded" | /bin/sh
      exit $?
      ;;
  esac
fi
exit 0
`
	p := filepath.Join(binDir, "fake-adb")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestIPOUnauthorizedZeroCommand(t *testing.T) {
	w := newAccessWorld(t)
	dir := t.TempDir()
	countFile := filepath.Join(dir, "calls")
	fakeADB := writeRealShellFakeADB(t, filepath.Join(dir, "tmp"), countFile, "")

	ph, err := w.l.s.st.CreatePhone(store.Phone{Machine: store.Host, Serial: "fake-emu-1", Name: "Emu", Model: "Fake Phone", ADB: fakeADB})
	if err != nil {
		t.Fatal(err)
	}
	phoneRef := place.At(ph.Name, w.l.s.ownName())

	for _, script := range []string{"shot", "zoom C"} {
		body, _ := json.Marshal(api.PhoneRun{Phone: phoneRef, Script: script})
		code, raw := w.do('G', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		if code != http.StatusForbidden {
			t.Fatalf("unauthorized %q: got %d %s, want 403", script, code, raw)
		}
	}
	if n := ipoCountLines(t, countFile); n != 0 {
		t.Fatalf("unauthorized calls ran %d adb commands, want 0", n)
	}
}

func TestIPOUnsupportedScriptZeroCommand(t *testing.T) {
	w := newAccessWorld(t)
	dir := t.TempDir()
	countFile := filepath.Join(dir, "calls")
	fakeADB := writeRealShellFakeADB(t, filepath.Join(dir, "tmp"), countFile, "")
	ph, err := w.l.s.st.CreatePhone(store.Phone{Machine: store.Host, Serial: "fake-emu-1", Name: "Emu", Model: "Fake Phone", ADB: fakeADB})
	if err != nil {
		t.Fatal(err)
	}
	phoneRef := place.At(ph.Name, w.l.s.ownName())
	for _, script := range []string{"click C1", "wait 1", "key power", "unlock", "record start", "shot\nkey power"} {
		body, _ := json.Marshal(api.PhoneRun{Phone: phoneRef, Script: script})
		code, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		if code != http.StatusBadRequest {
			t.Fatalf("unsupported %q: want 400, got %d %s", script, code, raw)
		}
	}
	if n := ipoCountLines(t, countFile); n != 0 {
		t.Fatalf("expected 0 adb calls for unsupported scripts, got %d", n)
	}
}

func TestIPOHelperHashMismatchNeverExecutes(t *testing.T) {
	t.Run("run_time_tampered_binary", func(t *testing.T) {
		w := newAccessWorld(t)
		dir := t.TempDir()
		fakeTmp := filepath.Join(dir, "tmp")
		if err := os.MkdirAll(fakeTmp, 0o755); err != nil {
			t.Fatal(err)
		}
		countFile := filepath.Join(dir, "calls")
		markerFile := filepath.Join(dir, "ran-runtime")

		goodHelper := []byte("#!/bin/sh\necho '{\"origW\":2,\"origH\":2,\"outW\":2,\"outH\":2,\"captures\":1,\"settled\":true}'\necho '/9j/4AAQSkZJRg=='\n")
		sum := sha256.Sum256(goodHelper)
		hash16 := hex.EncodeToString(sum[:])[:16]
		w.l.s.ipo.SetHelperForTest("amd64", gzipBytes(t, goodHelper))

		// Pre-place a tampered executable at the exact helper path; executing it leaves markerFile.
		tampered := []byte("#!/bin/sh\necho TAMPERED > " + shQuote(markerFile) + "\nexit 99\n")
		tamperedPath := filepath.Join(fakeTmp, "iridium-ipo-"+hash16)
		if err := os.WriteFile(tamperedPath, tampered, 0o755); err != nil {
			t.Fatal(err)
		}
		fakeADB := writeRealShellFakeADB(t, fakeTmp, countFile, "")
		ph, err := w.l.s.st.CreatePhone(store.Phone{Machine: store.Host, Serial: "fake-emu-1", Name: "EmuRT", Model: "Fake Phone", ADB: fakeADB})
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(api.PhoneRun{Phone: place.At(ph.Name, w.l.s.ownName()), Script: "shot"})
		w.do('M', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		if _, err := os.Stat(markerFile); err == nil {
			t.Fatal("tampered helper binary was executed at runtime despite SHA-256 mismatch")
		}
	})

	t.Run("deploy_time_tampered_gz", func(t *testing.T) {
		w := newAccessWorld(t)
		dir := t.TempDir()
		fakeTmp := filepath.Join(dir, "tmp")
		if err := os.MkdirAll(fakeTmp, 0o755); err != nil {
			t.Fatal(err)
		}
		countFile := filepath.Join(dir, "calls")
		markerFile := filepath.Join(dir, "ran-deploy")

		goodHelper := []byte("#!/bin/sh\necho '{\"origW\":2,\"origH\":2,\"outW\":2,\"outH\":2,\"captures\":1,\"settled\":true}'\necho '/9j/4AAQSkZJRg=='\n")
		sum := sha256.Sum256(goodHelper)
		hash16 := hex.EncodeToString(sum[:])[:16]
		tamperedPath := filepath.Join(fakeTmp, "iridium-ipo-"+hash16)
		w.l.s.ipo.SetHelperForTest("amd64", gzipBytes(t, goodHelper))

		tampered := []byte("#!/bin/sh\necho TAMPERED_DEPLOY > " + shQuote(markerFile) + "\nexit 99\n")
		tamperedGZ := filepath.Join(dir, "bad.gz")
		if err := os.WriteFile(tamperedGZ, gzipBytes(t, tampered), 0o644); err != nil {
			t.Fatal(err)
		}
		fakeADB := writeRealShellFakeADB(t, fakeTmp, countFile, tamperedGZ)
		ph, err := w.l.s.st.CreatePhone(store.Phone{Machine: store.Host, Serial: "fake-emu-2", Name: "EmuDP", Model: "Fake Phone", ADB: fakeADB})
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(api.PhoneRun{Phone: place.At(ph.Name, w.l.s.ownName()), Script: "shot"})
		code, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		if code != http.StatusOK || !strings.Contains(raw, "backend=screencap") {
			t.Fatalf("expected clean fallback on tampered deploy gz, got %d %s", code, raw)
		}
		if _, err := os.Stat(markerFile); err == nil {
			t.Fatal("tampered deployed helper binary was executed despite SHA-256 mismatch")
		}
		if _, err := os.Stat(tamperedPath); err == nil {
			t.Fatal("tampered deployed helper binary was moved into place despite SHA-256 mismatch")
		}
		if got := w.l.s.ipo.FallbackReason(ph.ID); got != api.PhoneFallbackDeployFailed {
			t.Fatalf("expected fallback code %q, got %q", api.PhoneFallbackDeployFailed, got)
		}
	})
}

func makeSolidJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func setupControlWorld(t *testing.T, serial, name string, postHelperFail bool) (*accessWorld, string, string, string, string) {
	t.Helper()
	w := newAccessWorld(t)
	dir := t.TempDir()
	fakeTmp, pkgFile, tapFile, shellLog := filepath.Join(dir, "tmp"), filepath.Join(dir, "pkg"), filepath.Join(dir, "taps"), filepath.Join(dir, "adb.log")
	_ = os.MkdirAll(fakeTmp, 0o755)
	jpegFile := filepath.Join(dir, "frame.jpg")
	_ = os.WriteFile(pkgFile, []byte("com.android.settings"), 0o644)
	_ = os.WriteFile(jpegFile, makeSolidJPEG(t, 1080, 2400, color.RGBA{40, 80, 120, 255}), 0o644)
	failCheck := ""
	if postHelperFail {
		failCheck = `if [ "$delay" -gt 0 ]; then exit 1; fi`
	}
	helperBin := []byte("#!/bin/sh\ndelay=0; chk=\"\"\nwhile [ $# -gt 0 ]; do case \"$1\" in -delay-ms) delay=\"$2\"; shift 2 ;; -check-patch) chk=1; shift 2 ;; -expect-w|-expect-h|-px|-py|-pw|-ph|-w|-q|-wait-ms) shift 2 ;; *) shift ;; esac; done\nif [ -n \"$chk\" ]; then echo IPO_CHECK_OK; exit 0; fi\n" + failCheck + "\necho '{\"origW\":1080,\"origH\":2400,\"outW\":1080,\"outH\":2400,\"captures\":1,\"settled\":true}'\nbase64 < " + shQuote(jpegFile) + " | tr -d '\\n'\necho\n")
	w.l.s.ipo.SetHelperForTest("amd64", gzipBytes(t, helperBin))
	binDir := t.TempDir()
	const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEElEQVR4nGP4z8AARAwQCgAf7gP9i18U1AAAAABJRU5ErkJggg=="
	ws := func(n, b string) {
		if err := os.WriteFile(filepath.Join(binDir, n), []byte(b), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ws("getprop", "#!/bin/sh\necho x86_64\n")
	ws("dumpsys", "#!/bin/sh\n[ \"$1\" = power ] && echo mWakefulness=Awake\n[ \"$1\" = window ] && [ \"$2\" = windows ] && { p=$(cat "+shQuote(pkgFile)+"); echo \"  mFocusedApp=ActivityRecord{1 u0 ${p}/.Main t1}\"; echo \"  mCurrentFocus=Window{a1 u0 ${p}/.Main}\"; }\n[ \"$1\" = window ] && [ \"$2\" = displays ] && echo '  cur=1080x2400'\nexit 0\n")
	ws("screencap", "#!/bin/sh\necho '"+tinyPNG+"' | base64 -d\n")
	ws("input", "#!/bin/sh\necho \"$*\" >> "+shQuote(tapFile)+"\n")
	ws("sleep", "#!/bin/sh\nexit 0\n")
	fakeADB := filepath.Join(binDir, "fake-adb")
	ws("fake-adb", "#!/bin/sh\necho x >> "+shQuote(shellLog)+"\nFT="+shQuote(fakeTmp)+"\nexport PATH="+shQuote(binDir)+":\"$PATH\"\nif [ \"$1\" = -s ] && [ \"$3\" = push ]; then d=$(printf '%s' \"$5\" | sed \"s|/data/local/tmp|$FT|g\"); mkdir -p \"$(dirname \"$d\")\"; cp \"$4\" \"$d\"; exit 0; fi\nif [ \"$1\" = -s ] && [ \"$3\" = shell ]; then case \"$4\" in \"getprop ro.product.cpu.abi\") echo x86_64; exit 0 ;; \"echo \"*\" | base64 -d | sh\") b=$(printf '%s' \"$4\" | sed 's/^echo //; s/ | base64 -d | sh$//'); printf '%s' \"$b\" | base64 -d | sed \"s|/data/local/tmp|$FT|g\" | /bin/sh; exit $? ;; esac; fi\n")
	ph, err := w.l.s.st.CreatePhone(store.Phone{Machine: store.Host, Serial: serial, Name: name, Model: "Fake", ADB: fakeADB})
	if err != nil {
		t.Fatal(err)
	}
	return w, place.At(ph.Name, w.l.s.ownName()), pkgFile, tapFile, shellLog
}

func TestIPOFrontAppChangedBlocksEvenWithForce(t *testing.T) {
	w, ref, pkgFile, tapFile, _ := setupControlWorld(t, "ctl-1", "Ctl1", false)
	b1, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "shot"})
	if code, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", b1, "application/json"); code != http.StatusOK {
		t.Fatalf("shot failed: %d %s", code, raw)
	}
	_ = os.WriteFile(pkgFile, []byte("com.android.chrome"), 0o644)
	b2, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "tap 200,300", Force: true})
	_, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", b2, "application/json")
	var res api.CUResult
	_ = json.Unmarshal([]byte(raw), &res)
	if res.OK || !strings.Contains(res.Error, "前台应用已变化") || res.MarkedBase64 == "" || ipoCountLines(t, tapFile) != 0 {
		t.Fatalf("expected front-app block with fresh image and 0 taps, got ok=%v err=%q img=%d taps=%d", res.OK, res.Error, len(res.MarkedBase64), ipoCountLines(t, tapFile))
	}
}

func TestIPONonASCIIWholeScriptZeroCommand(t *testing.T) {
	w, ref, _, _, shellLog := setupControlWorld(t, "ctl-2", "Ctl2", false)
	body, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "tap 100,100\ntype \"你好\""})
	if code, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", body, "application/json"); code != http.StatusBadRequest || ipoCountLines(t, shellLog) != 0 {
		t.Fatalf("expected 400 and 0 adb calls, got %d calls=%d %s", code, ipoCountLines(t, shellLog), raw)
	}
}

type hookIPORunner struct {
	onRun func(context.Context, []string) (string, error)
}

func (h *hookIPORunner) Run(ctx context.Context, _ string, args ...string) (string, error) {
	return h.onRun(ctx, args)
}
func (h *hookIPORunner) RunStream(context.Context, io.Writer, string, ...string) error    { return nil }
func (h *hookIPORunner) PushHelper(context.Context, string, string, []byte, string) error { return nil }

func TestIPOMidScriptRevokedStopsRemainingLines(t *testing.T) {
	w, ref, _, tapFile, _ := setupControlWorld(t, "ctl-3", "Ctl3", false)
	phones, err := w.l.s.st.Phones()
	if err != nil || len(phones) == 0 {
		t.Fatalf("list phones: %v (%d)", err, len(phones))
	}
	phID := phones[0].ID
	for _, ph := range phones {
		if ph.Name == "Ctl3" {
			phID = ph.ID
			break
		}
	}
	gID := w.l.s.personID(w.login('G'))
	if code, raw := w.do('M', "PUT", grantPath(store.Host, gID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
		t.Fatalf("grant host bash: %d %s", code, raw)
	}
	if code, raw := w.do('M', "PUT", grantPath(store.PhoneMachine(phID), gID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
		t.Fatalf("grant phone bash: %d %s", code, raw)
	}
	ph, err := w.l.s.st.Phone(phID)
	if err != nil {
		t.Fatal(err)
	}
	syncDir := t.TempDir()
	started, proceed, once := filepath.Join(syncDir, "started"), filepath.Join(syncDir, "proceed"), filepath.Join(syncDir, "once")
	inputBin := filepath.Join(filepath.Dir(ph.ADB), "input")
	hook := "#!/bin/sh\necho \"$*\" >> " + shQuote(tapFile) + "\nif [ ! -f " + shQuote(once) + " ]; then touch " + shQuote(once) + "; echo 1 > " + shQuote(started) + "; i=0; while [ ! -f " + shQuote(proceed) + " ] && [ $i -lt 500 ]; do i=$((i+1)); if [ -x /bin/sleep ]; then /bin/sleep 0.01; else /usr/bin/sleep 0.01; fi; done; fi\n"
	if err := os.WriteFile(inputBin, []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	done := make(chan api.CUResult, 1)
	go func() {
		body, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "back\nhome"})
		_, raw := w.do('G', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		var res api.CUResult
		_ = json.Unmarshal([]byte(raw), &res)
		done <- res
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for line 1 input")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if code, raw := w.do('M', http.MethodDelete, grantPath(store.PhoneMachine(phID), gID), nil, ""); code != http.StatusOK {
		t.Fatalf("revoke phone bash: %d %s", code, raw)
	}
	if err := os.WriteFile(proceed, []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := <-done
	if res.OK || !strings.Contains(res.Error, "权限已收回") || ipoCountLines(t, tapFile) != 1 {
		t.Fatalf("expected mid-script revocation after 1 action, got ok=%v taps=%d err=%q", res.OK, ipoCountLines(t, tapFile), res.Error)
	}
}

func TestIPOQueuedScriptRechecksAuthBeforeLine1(t *testing.T) {
	w, ref, _, tapFile, _ := setupControlWorld(t, "ctl-q", "CtlQ", false)
	phones, err := w.l.s.st.Phones()
	if err != nil || len(phones) == 0 {
		t.Fatalf("list phones: %v (%d)", err, len(phones))
	}
	phID := phones[0].ID
	for _, ph := range phones {
		if ph.Name == "CtlQ" {
			phID = ph.ID
			break
		}
	}
	gID := w.l.s.personID(w.login('G'))
	if code, raw := w.do('M', "PUT", grantPath(store.Host, gID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
		t.Fatalf("grant host bash: %d %s", code, raw)
	}
	if code, raw := w.do('M', "PUT", grantPath(store.PhoneMachine(phID), gID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
		t.Fatalf("grant phone bash: %d %s", code, raw)
	}
	ph, err := w.l.s.st.Phone(phID)
	if err != nil {
		t.Fatal(err)
	}
	syncDir := t.TempDir()
	started, proceed, once := filepath.Join(syncDir, "started"), filepath.Join(syncDir, "proceed"), filepath.Join(syncDir, "once")
	inputBin := filepath.Join(filepath.Dir(ph.ADB), "input")
	hook := "#!/bin/sh\necho \"$*\" >> " + shQuote(tapFile) + "\nif [ ! -f " + shQuote(once) + " ]; then touch " + shQuote(once) + "; echo 1 > " + shQuote(started) + "; i=0; while [ ! -f " + shQuote(proceed) + " ] && [ $i -lt 500 ]; do i=$((i+1)); if [ -x /bin/sleep ]; then /bin/sleep 0.01; else /usr/bin/sleep 0.01; fi; done; fi\n"
	if err := os.WriteFile(inputBin, []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	firstDone := make(chan api.CUResult, 1)
	go func() {
		body, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "back"})
		_, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		var res api.CUResult
		_ = json.Unmarshal([]byte(raw), &res)
		firstDone <- res
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for first request action")
		}
		time.Sleep(5 * time.Millisecond)
	}
	type reply struct {
		code int
		res  api.CUResult
	}
	secondDone := make(chan reply, 1)
	go func() {
		body, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "home"})
		code, raw := w.do('G', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		var res api.CUResult
		_ = json.Unmarshal([]byte(raw), &res)
		secondDone <- reply{code: code, res: res}
	}()
	time.Sleep(50 * time.Millisecond)
	if code, raw := w.do('M', http.MethodDelete, grantPath(store.PhoneMachine(phID), gID), nil, ""); code != http.StatusOK {
		t.Fatalf("revoke phone bash: %d %s", code, raw)
	}
	if err := os.WriteFile(proceed, []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := <-firstDone; !res.OK {
		t.Fatalf("first request failed: %+v", res)
	}
	got := <-secondDone
	if got.code != http.StatusOK || got.res.OK || !strings.Contains(got.res.Error, "第 1 行") || !strings.Contains(got.res.Error, "权限已收回") || ipoCountLines(t, tapFile) != 1 {
		t.Fatalf("expected queued script stopped before line 1, got code=%d ok=%v taps=%d err=%q", got.code, got.res.OK, ipoCountLines(t, tapFile), got.res.Error)
	}
}

func TestIPOActionNoDoubleTapOnPostHelperFailure(t *testing.T) {
	t.Run("post_helper_fail_fallback_only", func(t *testing.T) {
		w, ref, _, tapFile, _ := setupControlWorld(t, "ctl-4", "Ctl4", true)
		b1, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "shot"})
		if code, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", b1, "application/json"); code != http.StatusOK {
			t.Fatalf("shot failed: %d %s", code, raw)
		}
		b2, _ := json.Marshal(api.PhoneRun{Phone: ref, Script: "tap 200,300"})
		_, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", b2, "application/json")
		var res api.CUResult
		_ = json.Unmarshal([]byte(raw), &res)
		if !res.OK || !strings.Contains(res.Text, "backend=screencap") || res.MarkedBase64 == "" || ipoCountLines(t, tapFile) != 1 {
			t.Fatalf("expected screencap fallback and 1 tap, got ok=%v taps=%d text=%q", res.OK, ipoCountLines(t, tapFile), res.Text)
		}
	})
	t.Run("inflight_timeout_uncertain_no_retry", func(t *testing.T) {
		eng := ipo.NewEngine()
		var calls atomic.Int32
		runner := &hookIPORunner{onRun: func(ctx context.Context, args []string) (string, error) {
			if len(args) >= 4 && args[3] == "getprop ro.product.cpu.abi" {
				return "x86_64\n", nil
			}
			calls.Add(1)
			<-ctx.Done()
			return "", errors.Join(ctx.Err(), context.DeadlineExceeded)
		}}
		cmds, _ := ipo.ParseScript("back")
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		var sess [32]byte
		res := eng.Exec(ctx, ipo.Target{ID: "p-to", Serial: "s1", ADBPath: "adb"}, runner, sess, cmds, false, false, false, nil)
		if res.OK || !strings.Contains(res.Error, "无法确认操作是否已生效") || calls.Load() != 1 {
			t.Fatalf("expected uncertain timeout and 1 call, got ok=%v calls=%d err=%q", res.OK, calls.Load(), res.Error)
		}
	})
}

func TestPhoneVideoSlowViewerNoBuildup(t *testing.T) {
	s := &Server{ipo: ipo.NewEngine()}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sub := &phoneStreamSub{ch: make(chan phoneStreamMsg, 24), stallWake: make(chan struct{}, 1), needKey: true}
	hub := &phoneStreamHub{s: s, key: phoneStreamKey{id: "p-slow", video: true}, ctx: ctx, cancel: cancel, subs: map[*phoneStreamSub]struct{}{sub: {}}}
	for i := 0; i < 30; i++ {
		hub.broadcastVideo(0, []byte{byte(i)}, i == 0)
	}
	s.phoneStreams.mu.Lock()
	stalled, qlen, needKey := sub.stalled, len(sub.ch), sub.needKey
	s.phoneStreams.mu.Unlock()
	if !stalled || qlen != 0 || !needKey || len(sub.stallWake) != 1 {
		t.Fatalf("want stalled=true qlen=0 needKey=true wake=1, got %v %d %v %d", stalled, qlen, needKey, len(sub.stallWake))
	}
	// Hung viewer must neither accumulate frames nor request a restart.
	hub.broadcastVideo(0, []byte("x"), true)
	s.phoneStreams.mu.Lock()
	if len(sub.ch) != 0 || hub.vRestart {
		t.Fatalf("hung viewer should stay empty without restarting: qlen=%d restart=%v", len(sub.ch), hub.vRestart)
	}
	// First drained restart fires immediately; a second within 5s is deferred, not dropped.
	vc1, vcancel1 := context.WithCancel(context.Background())
	hub.inVideo, hub.vcancel = true, vcancel1
	sub.stalled = false
	hub.reqRestartLocked(true)
	if !hub.vRestart || !hub.vDrop || vc1.Err() == nil {
		t.Fatalf("want immediate first drop+restart, got vr=%v vd=%v err=%v", hub.vRestart, hub.vDrop, vc1.Err())
	}
	vc2, vcancel2 := context.WithCancel(context.Background())
	hub.lastDrop, hub.vRestart, hub.vDrop, hub.vcancel = time.Now(), false, false, vcancel2
	hub.reqRestartLocked(true)
	deferred := hub.dropTimer != nil && hub.vDrop && vc2.Err() == nil
	if hub.dropTimer != nil {
		hub.dropTimer.Stop()
	}
	s.phoneStreams.mu.Unlock()
	if !deferred {
		t.Fatal("expected second drop inside 5s cooldown to be deferred without dropping the request")
	}
}

type fakeVideoRunner struct {
	started, stopped chan struct{}
	onceStart        sync.Once
	onceStop         sync.Once
	jpegB64          string
}

func (r *fakeVideoRunner) Run(_ context.Context, _ string, args ...string) (string, error) {
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "getprop ro.product.cpu.abi") {
		return "arm64-v8a\n", nil
	}
	return "IPO_CUR_SIZE:720x1600\nIPO_FRONT_PKG:com.test\nIPO_FOCUS_WIN:w1\nIPO_HELPER_OK\n" +
		`{"origW":720,"origH":1600,"outW":2,"outH":2,"captures":1,"settled":true,"marks":[]}` + "\n" + r.jpegB64 + "\n", nil
}
func (r *fakeVideoRunner) RunStream(ctx context.Context, out io.Writer, _ string, _ ...string) error {
	payload := base64.StdEncoding.EncodeToString([]byte{0, 0, 0, 1, 0x67, 0x42, 0xc0, 0x2a, 0, 0, 0, 1, 0x65, 0x88, 0x01})
	_, _ = io.WriteString(out, "V 1 720 1600 10 "+payload+"\n")
	r.onceStart.Do(func() { close(r.started) })
	<-ctx.Done()
	r.onceStop.Do(func() { close(r.stopped) })
	return ctx.Err()
}
func (r *fakeVideoRunner) PushHelper(context.Context, string, string, []byte, string) error {
	return nil
}

func TestPhoneVideoRevokeStopsStream(t *testing.T) {
	w, ref, _, _, _ := setupControlWorld(t, "ctl-v", "CtlV", false)
	var ph store.Phone
	phones, err := w.l.s.st.Phones()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range phones {
		if p.Name == "CtlV" {
			ph = p
		}
	}
	gCookie := w.login('G')
	gID := w.l.s.personID(gCookie)
	for _, m := range []string{store.Host, store.PhoneMachine(ph.ID)} {
		if code, raw := w.do('M', http.MethodPut, grantPath(m, gID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
			t.Fatalf("grant %s: %d %s", m, code, raw)
		}
	}
	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	_, _ = gw.Write([]byte("fake-helper"))
	_ = gw.Close()
	w.l.s.ipo.SetHelperForTest("arm64", gz.Bytes())
	var jbuf bytes.Buffer
	_ = jpeg.Encode(&jbuf, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil)
	runner := &fakeVideoRunner{started: make(chan struct{}), stopped: make(chan struct{}), jpegB64: base64.StdEncoding.EncodeToString(jbuf.Bytes())}
	w.l.s.phoneRunnerFor = func(string) ipo.Runner { return runner }

	req, _ := http.NewRequest(http.MethodGet, w.l.base+"/v1/internal/phones/stream?phone="+url.QueryEscape(ref)+"&video=1", nil)
	req.Header.Set("Authorization", "Bearer "+w.webTok)
	req.Header.Set(HeaderLogin, gCookie)
	req.Header.Set(satori.HeaderPlatform, w.l.s.self)
	resp, err := w.l.web.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("open real video stream: err=%v resp=%v", err, resp)
	}
	defer resp.Body.Close()

	sawVideo := make(chan struct{})
	eofCh := make(chan error, 1)
	go func() {
		var hdrLen [4]byte
		signaled := false
		for {
			if _, err := io.ReadFull(resp.Body, hdrLen[:]); err != nil {
				eofCh <- err
				return
			}
			hdr := make([]byte, binary.BigEndian.Uint32(hdrLen[:]))
			if _, err := io.ReadFull(resp.Body, hdr); err != nil {
				eofCh <- err
				return
			}
			var h api.CUStreamHeader
			_ = json.Unmarshal(hdr, &h)
			for _, p := range h.Patches {
				if _, err := io.CopyN(io.Discard, resp.Body, int64(p.Len)); err != nil {
					eofCh <- err
					return
				}
			}
			if h.Kind == "video" && !signaled {
				signaled = true
				close(sawVideo)
			}
		}
	}()
	select {
	case <-sawVideo:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first real video packet")
	}
	if code, raw := w.do('M', http.MethodDelete, grantPath(store.PhoneMachine(ph.ID), gID), nil, ""); code != http.StatusOK {
		t.Fatalf("revoke: %d %s", code, raw)
	}
	select {
	case <-eofCh:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP video stream did not disconnect within 2s after revoke")
	}
	select {
	case <-runner.stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("RunStream context was not canceled within 2s after revoke")
	}
}
