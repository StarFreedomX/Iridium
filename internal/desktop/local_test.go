package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSetLocal(t *testing.T) {
	var c Config
	c.add("https://ir.example.com")
	c.setLocal("http://127.0.0.1:7810", true)
	if len(c.Servers) != 2 || !c.Servers[0].Local || c.Servers[0].URL != "http://127.0.0.1:7810" || c.current() != "http://127.0.0.1:7810" {
		t.Fatalf("first start: %+v current %q", c.Servers, c.current())
	}
	// Its public address turned on: the entry moves with it, still the one shown.
	c.setLocal("https://me.example.com", false)
	if len(c.Servers) != 2 || c.local().URL != "https://me.example.com" || c.current() != "https://me.example.com" {
		t.Fatalf("moved: %+v current %q", c.Servers, c.current())
	}
	// Another shown: a later start keeps it.
	c.Current = "https://ir.example.com"
	c.setLocal("https://me.example.com", false)
	if c.current() != "https://ir.example.com" {
		t.Fatalf("later start shows %q", c.current())
	}
}

func TestLocalAddress(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	t.Setenv("IRIDIUM_CONFIG", path)
	if a, err := localAddress(); err != nil || a != "http://127.0.0.1:7810" {
		t.Fatalf("default: %q %v", a, err)
	}
	os.WriteFile(path, []byte(`{"listen": "0.0.0.0:7899"}`), 0o600)
	if a, err := localAddress(); err != nil || a != "http://127.0.0.1:7899" {
		t.Fatalf("any address: %q %v", a, err)
	}
	// On the internet too: the window stays on loopback, no login (otae-c, 2026-11-30).
	os.WriteFile(path, []byte(`{"listen": "127.0.0.1:7899", "public": {"origin": "https://me.example.com"}}`), 0o600)
	if a, err := localAddress(); err != nil || a != "http://127.0.0.1:7899" {
		t.Fatalf("public: %q %v", a, err)
	}
}

// health answers as an Iridium does.
func health() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ir/health" {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
}

func TestEnsureRunning(t *testing.T) {
	srv := health()
	defer srv.Close()
	selfExe = func() (string, error) { t.Fatal("started one while one answers"); return "", nil }
	defer func() { selfExe = os.Executable }()
	var l localState
	if err := l.ensure(context.Background(), srv.URL, t.Logf); err != nil {
		t.Fatal(err)
	}
	if st, _ := l.get(); st != localRunning {
		t.Fatalf("state %q", st)
	}
}
