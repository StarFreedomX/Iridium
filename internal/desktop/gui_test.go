package desktop

import (
	"path/filepath"
	"testing"
)

func TestIsServer(t *testing.T) {
	c := Config{Servers: []Server{{URL: "https://ir.kumo.ltd"}, {URL: "http://127.0.0.1:7811"}}}
	for o, want := range map[string]bool{
		"https://ir.kumo.ltd": true, "https://IR.kumo.ltd": true, "http://ir.kumo.ltd": false, "https://ir.kumo.ltd.evil.com": false,
		"http://127.0.0.1:7811": true, "http://127.0.0.1:7810": false, "mygo://localhost": false, "": false, "null": false,
	} {
		if got := isServer(c, o); got != want {
			t.Errorf("isServer(%q) = %v", o, got)
		}
	}
}

// An Iridium's page loads with the app's theme, 风味装饰, language and sidebar width (otae-c, 2026-12-07); no
// language chosen: none said, the page its own.
func TestThemedLook(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	if got := themed("https://ir.example.com/#/s/1"); got != "https://ir.example.com/?theme=auto&fun=0#/s/1" {
		t.Fatalf("none: %s", got)
	}
	saveConfig(Config{Theme: "dark", Fun: true, Lang: "en", SidebarW: 300})
	if got := themed("https://ir.example.com/?a=1"); got != "https://ir.example.com/?a=1&theme=dark&fun=1&lang=en&sw=300" {
		t.Fatalf("set: %s", got)
	}
}
