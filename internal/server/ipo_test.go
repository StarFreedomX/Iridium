package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/place"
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

	for _, script := range []string{
		"tap C1",
		"shot\nclick 10,20",
		"wait 1",
		"sleep 2",
		"shot\nback",
	} {
		body, _ := json.Marshal(api.PhoneRun{Phone: phoneRef, Script: script})
		code, raw := w.do('M', http.MethodPost, "/v1/internal/phones/run", body, "application/json")
		if code != http.StatusBadRequest || !strings.Contains(raw, "现在只能看") {
			t.Fatalf("unsupported %q: want 400 with 现在只能看, got %d %s", script, code, raw)
		}
	}
	if n := ipoCountLines(t, countFile); n != 0 {
		t.Fatalf("unsupported scripts ran %d adb commands, want 0", n)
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
