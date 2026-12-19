package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestWebPagesStaticAndProxy(t *testing.T) {
	t.Parallel()
	l := start(t)

	// Prepare a static web directory with index.html, sub-asset, and a secret dotfile.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<!doctype html><html><head><title>Demo</title></head><body><h1>Hi</h1><script src="./app.js"></script></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte(`console.log("ok");`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".secret"), []byte(`nope`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a channel so we can mount channel-scoped pages.
	var made struct {
		ID string `json:"id"`
	}
	l.wantSat(200, "web", "channel.create", map[string]any{"_data": map[string]any{"cwd": atHost(l.work)}}, &made)

	// 1. Mount static directory to channel.
	var statPage api.WebPage
	l.want(200, "socket", "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:      "demo-static",
		Channel: made.ID,
		Title:   "静态演示",
		Path:    dir,
	}, &statPage)
	if statPage.Kind != "static" || statPage.ServeURL == "" || !statPage.Allowed || statPage.Access != "all" {
		t.Fatalf("unexpected static webpage: %+v", statPage)
	}

	// Fetch static HTML via /w/{tok}/ directly on the web handler (no cookies, simulating opaque sandbox iframe).
	webH := l.s.Handler(false)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, statPage.ServeURL+"?theme=dark&layout=phone", nil)
	req.Host = "ir.test.local"
	webH.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("static index status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-ir-stage`) || !strings.Contains(body, `"dark"`) || !strings.Contains(body, `"phone"`) {
		t.Fatalf("missing injected theme/layout shim in HTML: %s", body)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("expected opaque-origin sandbox CSP, got %q", csp)
	}

	// Fetch relative asset ./app.js through same token.
	recJS := httptest.NewRecorder()
	reqJS := httptest.NewRequest(http.MethodGet, statPage.ServeURL+"app.js", nil)
	reqJS.Host = "ir.test.local"
	webH.ServeHTTP(recJS, reqJS)
	if recJS.Code != http.StatusOK || !strings.Contains(recJS.Body.String(), `console.log("ok")`) {
		t.Fatalf("static asset failed: status=%d body=%s", recJS.Code, recJS.Body.String())
	}

	// Dotfiles and traversal must be rejected.
	for _, bad := range []string{".secret", "../etc/passwd"} {
		recBad := httptest.NewRecorder()
		reqBad := httptest.NewRequest(http.MethodGet, statPage.ServeURL+bad, nil)
		webH.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusForbidden && recBad.Code != http.StatusNotFound {
			t.Fatalf("expected 403/404 for %q, got %d", bad, recBad.Code)
		}
	}

	// 2. Mount a backend-backed service webpage proxying a local HTTP server.
	var gotCookie string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		if r.URL.Path == "/api/ping" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"pong":true}`)
			return
		}
		w.Header().Set("Set-Cookie", "evil=1")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html><head></head><body>backend-ok</body></html>`)
	}))
	t.Cleanup(backend.Close)
	u, _ := url.Parse(backend.URL)
	port, _ := strconv.Atoi(u.Port())

	var svcPage api.WebPage
	l.want(200, "socket", "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:      "demo-svc",
		Channel: made.ID,
		Title:   "服务看板",
		Port:    port,
	}, &svcPage)
	if svcPage.Kind != "service" || svcPage.Port != port || svcPage.ServeURL == "" {
		t.Fatalf("unexpected service webpage: %+v", svcPage)
	}

	// Request HTML through proxy with an Iridium cookie attached: cookie must be stripped before reaching backend.
	recSvc := httptest.NewRecorder()
	reqSvc := httptest.NewRequest(http.MethodGet, svcPage.ServeURL, nil)
	reqSvc.Host = "ir.test.local"
	reqSvc.Header.Set("Accept", "text/html")
	reqSvc.Header.Set("Cookie", "ir_session=supersecret")
	webH.ServeHTTP(recSvc, reqSvc)
	if recSvc.Code != http.StatusOK {
		t.Fatalf("service index status=%d body=%s", recSvc.Code, recSvc.Body.String())
	}
	if gotCookie != "" {
		t.Fatalf("upstream received Cookie header %q, want stripped", gotCookie)
	}
	if recSvc.Header().Get("Set-Cookie") != "" {
		t.Fatalf("upstream Set-Cookie leaked to client")
	}
	if !strings.Contains(recSvc.Body.String(), "backend-ok") || !strings.Contains(recSvc.Body.String(), "data-ir-stage") {
		t.Fatalf("service HTML missing body or injected shim: %s", recSvc.Body.String())
	}

	// Request API subpath through proxy.
	recAPI := httptest.NewRecorder()
	reqAPI := httptest.NewRequest(http.MethodGet, svcPage.ServeURL+"api/ping", nil)
	reqAPI.Host = "ir.test.local"
	webH.ServeHTTP(recAPI, reqAPI)
	if recAPI.Code != http.StatusOK || strings.TrimSpace(recAPI.Body.String()) != `{"pong":true}` {
		t.Fatalf("service api proxy failed: status=%d body=%s", recAPI.Code, recAPI.Body.String())
	}

	// 3. Patching access revokes previous serve token immediately.
	oldURL := svcPage.ServeURL
	newAccess := "selected"
	allow := []string{"alice"}
	var patched api.WebPage
	l.want(200, "socket", "PATCH", "/v1/internal/webpages/demo-svc", api.WebPagePatch{
		Access:     &newAccess,
		AllowUsers: &allow,
	}, &patched)
	if patched.Access != "selected" || len(patched.AllowUsers) != 1 || patched.AllowUsers[0] != "alice" {
		t.Fatalf("unexpected patched page: %+v", patched)
	}
	recRevoked := httptest.NewRecorder()
	webH.ServeHTTP(recRevoked, httptest.NewRequest(http.MethodGet, oldURL, nil))
	if recRevoked.Code != http.StatusForbidden {
		t.Fatalf("revoked token status=%d, want 403", recRevoked.Code)
	}

	// 4. List channel webpages returns both.
	var list api.WebPageList
	l.want(200, "web", "GET", fmt.Sprintf("/v1/internal/webpages?channel=%s", url.QueryEscape(made.ID)), nil, &list)
	if len(list.Pages) != 2 {
		t.Fatalf("got %d pages, want 2: %+v", len(list.Pages), list.Pages)
	}

	// 5. Delete removes page and revokes its tokens.
	l.want(200, "socket", "DELETE", "/v1/internal/webpages/demo-static", nil, nil)
	recGone := httptest.NewRecorder()
	webH.ServeHTTP(recGone, httptest.NewRequest(http.MethodGet, statPage.ServeURL, nil))
	if recGone.Code != http.StatusForbidden {
		t.Fatalf("deleted page token status=%d, want 403", recGone.Code)
	}
}
