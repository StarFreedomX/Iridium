package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/installer"
	"github.com/kumoSleeping/iridium/internal/session"
)

func TestProgramJobs(t *testing.T) {
	t.Parallel()
	l := start(t)
	e := installer.New(t.TempDir(), []string{"PATH="})
	e.Run = func(context.Context, string, ...string) (string, error) { return "1.2.3", nil }
	release := make(chan struct{})
	defer close(release)
	e.Fetch = func(ctx context.Context, _ string) (io.ReadCloser, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return io.NopCloser(strings.NewReader(`{"version":"2.0.0"}`)), nil
		}
	}
	l.s.programs.engine = e
	path := "/v1/internal/harness"
	req := programRequest{Agent: api.AgentClaude, Action: "check"}
	l.want(400, "web", "POST", path, programRequest{Agent: req.Agent, Action: "exec"}, nil)
	for _, bad := range []programRequest{
		{Agent: api.AgentClaude, Action: "addon-install", Addon: "usage"},
		{Agent: api.AgentPi, Action: "addon-install", Addon: "other"},
		{Agent: api.AgentDsh, Action: "addon-remove"},
		{Agent: api.AgentPi, Action: "uninstall", Addon: "usage"},
	} {
		l.want(400, "web", "POST", path, bad, nil)
	}
	l.want(202, "web", "POST", path, req, nil)
	l.want(409, "web", "POST", path, req, nil)
	// A foreground request must not wait on the registry.
	var rows []programState
	l.want(200, "web", "GET", path, nil, &rows)
	if len(rows) == 0 {
		t.Fatal("no program rows")
	}
	l.s.programs.mu.Lock()
	running := l.s.programs.rows[req.Agent].Running
	l.s.programs.mu.Unlock()
	if running != "check" {
		t.Fatal(running)
	}
	select {
	case release <- struct{}{}:
	case <-time.After(5 * time.Second):
		t.Fatal("check did not reach fake registry")
	}
}

func makeAgyArchive(t *testing.T, script string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	data := []byte(script)
	if err := tw.WriteHeader(&tar.Header{
		Name:     "antigravity",
		Mode:     0o755,
		Size:     int64(len(data)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	sum := sha512.Sum512(raw)
	return raw, hex.EncodeToString(sum[:])
}

func TestProgramUpgradeWarmsChoices(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake agy CLI")
	}
	home, _ := filepath.EvalSymlinks(t.TempDir()) // or the program in it is taken for one put there by hand
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	agyPath := filepath.Join(bin, "agy")
	v1Script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.5.9"; exit 0; fi
cat <<'EOF'
{"conversation_id":"","status":"SUCCESS","command":{"name":"models","data":{"models":[
  {"id":"old-flash-low","label":"Old Flash (Low)"},
  {"id":"old-flash-high","label":"Old Flash (High)"}
]}}}
EOF
`
	if err := os.WriteFile(agyPath, []byte(v1Script), 0o755); err != nil {
		t.Fatal(err)
	}

	s, cfg, work := setupWith(t, func(o *session.Options) {
		delete(o.Config.Programs, "agy")
		o.Config.Path = bin + string(os.PathListSeparator) + os.Getenv("PATH")
	})
	l := serveLive(t, s, cfg, work, nil)

	// 1. Pre-upgrade: ?probe=1 populates choices:agy: and Manager's 10-min probe cache via DirectModels.
	var pre api.AgentChoices
	l.want(200, "web", "GET", "/v1/internal/agents/agy/choices?probe=1", nil, &pre)
	if len(pre.Models) != 1 || pre.Models[0].Value != "old-flash" {
		t.Fatalf("pre-upgrade choices = %+v, want [old-flash]", pre)
	}

	// 2. Upgrade agy via POST /v1/internal/harness to v2.0.0 with new models.
	v2Script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "2.0.0"; exit 0; fi
cat <<'EOF'
{"conversation_id":"","status":"SUCCESS","command":{"name":"models","data":{"models":[
  {"id":"gemini-4-neon-low","label":"Gemini Neon (Low)"},
  {"id":"gemini-4-neon-high","label":"Gemini Neon (High)"},
  {"id":"gemini-4-hydrogen-low","label":"Gemini Hydrogen (Low)"},
  {"id":"gemini-4-hydrogen-high","label":"Gemini Hydrogen (High)"}
]}}}
EOF
`
	archive, sha := makeAgyArchive(t, v2Script)
	archiveURL := "https://storage.googleapis.com/antigravity-public/antigravity-cli/2.0.0/agy.tar.gz"
	manifestJSON, _ := json.Marshal(map[string]string{
		"Version": "2.0.0",
		"URL":     archiveURL,
		"SHA512":  sha,
	})

	e := installer.New(home, []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")})
	e.Fetch = func(_ context.Context, url string) (io.ReadCloser, error) {
		if url == archiveURL {
			return io.NopCloser(bytes.NewReader(archive)), nil
		}
		return io.NopCloser(bytes.NewReader(manifestJSON)), nil
	}
	l.s.programs.engine = e

	l.want(202, "web", "POST", "/v1/internal/harness", programRequest{Agent: api.AgentAgy, Action: "upgrade"}, nil)

	// 3. Wait for upgrade job and background pre-warm to finish; non-probing GET /choices must
	// serve the new v2.0.0 models with gemini-4-hydrogen marked default (zero sessions started).
	deadline := time.Now().Add(10 * time.Second)
	var post api.AgentChoices
	for time.Now().Before(deadline) {
		post = api.AgentChoices{} // refreshing is left out once false
		l.want(200, "web", "GET", "/v1/internal/agents/agy/choices", nil, &post)
		if len(post.Models) == 2 && !post.Stale && !post.Refreshing {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(post.Models) != 2 || post.Models[0].Value != "gemini-4-neon" || post.Models[1].Value != "gemini-4-hydrogen" || !post.Models[1].Default {
		t.Fatalf("post-upgrade warmed choices = %+v, want [gemini-4-neon, gemini-4-hydrogen(default)]", post)
	}
}

func waitProgramIdle(t *testing.T, l *live, agent api.Agent) programState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var rows []programState
		l.want(200, "web", "GET", "/v1/internal/harness", nil, &rows)
		for _, r := range rows {
			if r.Agent == agent && r.Running == "" {
				return r
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("program %s did not finish", agent)
	return programState{}
}

func TestProgramAddonUpdates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake pi CLI")
	}
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	piDir := filepath.Join(home, ".pi", "agent")
	modPkg := filepath.Join(piDir, "npm", "node_modules", "pi-usage-for-iridium", "package.json")
	writeFile := func(path, content string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(bin, "pi"), "#!/bin/sh\necho 1.5.0\n", 0o755)
	writeFile(filepath.Join(piDir, "settings.json"), `{"packages":["npm:pi-usage-for-iridium"]}`, 0o600)
	writeFile(modPkg, `{"name":"pi-usage-for-iridium","version":"0.1.0"}`, 0o600)

	s, cfg, work := setupWith(t, func(o *session.Options) {
		delete(o.Config.Programs, "pi")
		o.Config.Path = bin + string(os.PathListSeparator) + os.Getenv("PATH")
	})
	l := serveLive(t, s, cfg, work, nil)

	var (
		cliLatest    atomic.Value
		addonLatest  atomic.Value
		cliFail      atomic.Bool
		addonFail    atomic.Bool
		gateMu       sync.Mutex
		addonGate    chan struct{}
		addonEntered chan struct{}
		upgradeCalls atomic.Int32
		upgradeBump  atomic.Bool
	)
	cliLatest.Store("1.5.0")
	addonLatest.Store("0.2.0")

	e := installer.New(home, []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "PI_CODING_AGENT_DIR=" + piDir})
	e.Run = func(_ context.Context, exe string, args ...string) (string, error) {
		if len(args) == 1 && args[0] == "--version" {
			return "1.5.0", nil
		}
		upgradeCalls.Add(1)
		if upgradeBump.Load() {
			writeFile(modPkg, `{"name":"pi-usage-for-iridium","version":"0.2.0"}`, 0o600)
		}
		return "", nil
	}
	e.Fetch = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if strings.Contains(url, "pi-usage-for-iridium") {
			gateMu.Lock()
			entered, gate := addonEntered, addonGate
			gateMu.Unlock()
			if entered != nil {
				select {
				case entered <- struct{}{}:
				default:
				}
			}
			if gate != nil {
				select {
				case <-gate:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			if addonFail.Load() {
				return nil, errors.New("addon registry down")
			}
			return io.NopCloser(strings.NewReader(`{"version":"` + addonLatest.Load().(string) + `"}`)), nil
		}
		if cliFail.Load() {
			return nil, errors.New("cli registry down")
		}
		return io.NopCloser(strings.NewReader(`{"version":"` + cliLatest.Load().(string) + `"}`)), nil
	}
	l.s.programs.engine = e
	path := "/v1/internal/harness"

	// Wait for initial detect to settle.
	waitProgramIdle(t, l, api.AgentPi)

	// Invalid addon-check rejected.
	l.want(400, "web", "POST", path, programRequest{Agent: api.AgentClaude, Action: "addon-check", Addon: "usage"}, nil)

	// 1. addon-check succeeds with 200 and fills newer without occupying running.
	var checked programState
	l.want(200, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "addon-check", Addon: "usage"}, &checked)
	if checked.Running != "" || checked.Addon("usage") == nil || checked.Addon("usage").Newer != "0.2.0" {
		t.Fatalf("addon-check = %+v", checked)
	}

	// 2. addon-check failure returns error and preserves previous newer.
	addonFail.Store(true)
	l.want(502, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "addon-check", Addon: "usage"}, nil)
	row := waitProgramIdle(t, l, api.AgentPi)
	if row.Addon("usage").Newer != "0.2.0" {
		t.Fatalf("newer lost on failed addon-check: %+v", row.Addon("usage"))
	}
	addonFail.Store(false)

	// 3. Concurrent addon-check while a check job starts: busy when running, and results never clobber.
	gateMu.Lock()
	gate := make(chan struct{})
	entered := make(chan struct{}, 1)
	addonGate = gate
	addonEntered = entered
	gateMu.Unlock()
	l.want(202, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "check"}, nil)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("check did not reach addon registry")
	}
	l.want(409, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "addon-check", Addon: "usage"}, nil)
	gateMu.Lock()
	addonGate = nil
	addonEntered = nil
	gateMu.Unlock()
	close(gate)
	row = waitProgramIdle(t, l, api.AgentPi)
	if row.Error != "" || row.Latest != "1.5.0" || row.Addon("usage").Newer != "0.2.0" {
		t.Fatalf("after check: %+v", row)
	}

	// 4. Manual check partial failures keep the succeeding side.
	cliFail.Store(true)
	addonLatest.Store("0.3.0")
	l.want(202, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "check"}, nil)
	row = waitProgramIdle(t, l, api.AgentPi)
	if row.Error == "" || row.Latest != "1.5.0" || row.Addon("usage").Newer != "0.3.0" {
		t.Fatalf("cli fail / addon ok: %+v", row)
	}

	cliFail.Store(false)
	cliLatest.Store("1.6.0")
	addonFail.Store(true)
	l.want(202, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "check"}, nil)
	row = waitProgramIdle(t, l, api.AgentPi)
	if row.Error == "" || row.Latest != "1.6.0" || row.Addon("usage").Newer != "0.3.0" {
		t.Fatalf("cli ok / addon fail: %+v", row)
	}
	addonFail.Store(false)

	// 5. addon-upgrade with no newer version succeeds without running CLI.
	addonLatest.Store("0.1.0")
	l.want(202, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "addon-upgrade", Addon: "usage"}, nil)
	row = waitProgramIdle(t, l, api.AgentPi)
	if row.Error != "" || upgradeCalls.Load() != 0 {
		t.Fatalf("no-op upgrade: err=%q calls=%d", row.Error, upgradeCalls.Load())
	}

	// 6. addon-upgrade returning 0 without changing installed version fails.
	addonLatest.Store("0.2.0")
	l.want(202, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "addon-upgrade", Addon: "usage"}, nil)
	row = waitProgramIdle(t, l, api.AgentPi)
	if row.Error == "" || upgradeCalls.Load() != 1 || row.Addon("usage").Version != "0.1.0" {
		t.Fatalf("unchanged upgrade should fail: %+v calls=%d", row, upgradeCalls.Load())
	}

	// 7. addon-upgrade updating installed version succeeds and clears newer.
	upgradeBump.Store(true)
	l.want(202, "web", "POST", path, programRequest{Agent: api.AgentPi, Action: "addon-upgrade", Addon: "usage"}, nil)
	row = waitProgramIdle(t, l, api.AgentPi)
	if row.Error != "" || upgradeCalls.Load() != 2 || row.Addon("usage").Version != "0.2.0" || row.Addon("usage").Newer != "" {
		t.Fatalf("successful upgrade: %+v calls=%d", row, upgradeCalls.Load())
	}
}
