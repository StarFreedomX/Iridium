package server

import (
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

func webPageBaseURL(raw string) string {
	base, _, _ := strings.Cut(raw, "?")
	return base
}

func webPageWithQuery(raw, extra string) string {
	if strings.Contains(raw, "?") {
		return raw + "&" + extra
	}
	return raw + "?" + extra
}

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
	req := httptest.NewRequest(http.MethodGet, webPageWithQuery(statPage.ServeURL, "theme=dark&layout=phone"), nil)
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
	statBase := webPageBaseURL(statPage.ServeURL)
	recJS := httptest.NewRecorder()
	reqJS := httptest.NewRequest(http.MethodGet, statBase+"app.js", nil)
	reqJS.Host = "ir.test.local"
	webH.ServeHTTP(recJS, reqJS)
	if recJS.Code != http.StatusOK || !strings.Contains(recJS.Body.String(), `console.log("ok")`) {
		t.Fatalf("static asset failed: status=%d body=%s", recJS.Code, recJS.Body.String())
	}

	// Dotfiles and traversal must be rejected.
	for _, bad := range []string{".secret", "../etc/passwd"} {
		recBad := httptest.NewRecorder()
		reqBad := httptest.NewRequest(http.MethodGet, statBase+bad, nil)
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

	// 3. A page's address stays through reads of the list and another name: a new one loads the
	// frame again. It changes with the entry file.
	served := func(id string) string {
		t.Helper()
		var got api.WebPageList
		l.want(200, "socket", "GET", fmt.Sprintf("/v1/internal/webpages?channel=%s", url.QueryEscape(made.ID)), nil, &got)
		for _, p := range got.Pages {
			if p.ID == id {
				return p.ServeURL
			}
		}
		t.Fatalf("page %s not listed", id)
		return ""
	}
	name := "Renamed"
	l.want(200, "socket", "PATCH", "/v1/internal/webpages/demo-svc", api.WebPagePatch{Title: &name}, nil)
	if a, b := served("demo-svc"), served("demo-svc"); a != svcPage.ServeURL || b != a {
		t.Fatalf("service address changed: %q, %q, %q", svcPage.ServeURL, a, b)
	}
	if got := served("demo-static"); got != statPage.ServeURL {
		t.Fatalf("static address changed: %q, was %q", got, statPage.ServeURL)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "index.html"), later, later); err != nil {
		t.Fatal(err)
	}
	editedURL := served("demo-static")
	if editedURL == statPage.ServeURL {
		t.Fatal("an edited page kept its address")
	}
	if webPageBaseURL(editedURL) != statBase {
		t.Fatalf("entry edit rotated token path prefix: got %q, want %q", webPageBaseURL(editedURL), statBase)
	}

	// Patching access revokes previous serve token immediately.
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

func TestWebPagesSelectedWhitelistAndPerPageOwnership(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)

	master := l.addGuest("master-u")
	memberB := l.addGuest("member-b")
	memberC := l.addGuest("member-c")
	restricted := l.addGuest("restricted-u")
	l.want(200, "socket", "PUT", "/v1/internal/machines/host/master", api.SetMaster{Who: l.s.personID(master)}, nil)
	if err := l.s.setHostAccess(memberB, store.Access{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}); err != nil {
		t.Fatal(err)
	}
	if err := l.s.setHostAccess(memberC, store.Access{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}); err != nil {
		t.Fatal(err)
	}
	if err := l.s.setHostAccess(restricted, store.Access{All: true}); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<!doctype html><html><body>private-vnc</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}

	var ch struct {
		ID string `json:"id"`
	}
	l.wantSat(200, "web", "channel.create", map[string]any{"_data": map[string]any{"cwd": atHost(l.work)}}, &ch)

	// 1. Master mounts a selected-only webpage allowing only master.
	var page api.WebPage
	if code := l.asLogin(l.s.webToken, master, "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:         "kumo-vnc-page",
		Channel:    ch.ID,
		Title:      "Kumo VNC",
		Path:       dir,
		Access:     "selected",
		AllowUsers: []string{master},
	}, &page); code != 200 {
		t.Fatalf("master create webpage = %d", code)
	}
	if !page.Allowed || !page.CanManage || page.ServeURL == "" || page.CreatedBy != master {
		t.Fatalf("unexpected master view: %+v", page)
	}

	// Non-whitelisted Member (memberB) MUST NOT bypass selected allow_users or manage Master's page.
	listURL := fmt.Sprintf("/v1/internal/webpages?channel=%s", url.QueryEscape(ch.ID))
	var listB api.WebPageList
	if code := l.asLogin(l.s.webToken, memberB, "GET", listURL, nil, &listB); code != 200 {
		t.Fatalf("memberB list = %d", code)
	}
	if len(listB.Pages) != 1 {
		t.Fatalf("memberB pages = %d, want 1", len(listB.Pages))
	}
	if listB.Pages[0].Allowed || listB.Pages[0].ServeURL != "" || listB.Pages[0].CanManage || listB.Pages[0].Path != "" {
		t.Fatalf("memberB bypassed selected whitelist or manage flag: %+v", listB.Pages[0])
	}

	// Restricted user also blocked.
	var listR api.WebPageList
	if code := l.asLogin(l.s.webToken, restricted, "GET", listURL, nil, &listR); code != 200 {
		t.Fatalf("restricted list = %d", code)
	}
	if len(listR.Pages) != 1 || listR.Pages[0].Allowed || listR.Pages[0].ServeURL != "" || listR.Pages[0].CanManage {
		t.Fatalf("restricted unexpectedly allowed: %+v", listR.Pages)
	}

	// Non-owner Member cannot self-grant via PATCH, overwrite via POST with same ID, or DELETE.
	allAcc := "all"
	selfAllow := []string{master, memberB}
	if code := l.asLogin(l.s.webToken, memberB, "PATCH", "/v1/internal/webpages/kumo-vnc-page", api.WebPagePatch{
		Access:     &allAcc,
		AllowUsers: &selfAllow,
	}, nil); code != 403 {
		t.Fatalf("memberB PATCH master page = %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, memberB, "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:      "kumo-vnc-page",
		Channel: ch.ID,
		Title:   "Hijacked",
		Path:    dir,
		Access:  "all",
	}, nil); code != 403 {
		t.Fatalf("memberB overwrite master page = %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, memberB, "DELETE", "/v1/internal/webpages/kumo-vnc-page", nil, nil); code != 403 {
		t.Fatalf("memberB DELETE master page = %d, want 403", code)
	}

	// 2. Master switches whitelist to [memberB] only:
	// Master itself is NOT allowed to open (strict whitelist), but keeps CanManage=true;
	// memberB IS allowed to open, but still has CanManage=false.
	onlyB := []string{memberB}
	var patched api.WebPage
	if code := l.asLogin(l.s.webToken, master, "PATCH", "/v1/internal/webpages/kumo-vnc-page", api.WebPagePatch{
		AllowUsers: &onlyB,
	}, &patched); code != 200 {
		t.Fatalf("master PATCH allow_users = %d", code)
	}
	if patched.Allowed || patched.ServeURL != "" || !patched.CanManage {
		t.Fatalf("master should be strict-excluded from open while keeping CanManage: %+v", patched)
	}

	listB = api.WebPageList{}
	if code := l.asLogin(l.s.webToken, memberB, "GET", listURL, nil, &listB); code != 200 {
		t.Fatalf("memberB list2 = %d", code)
	}
	if !listB.Pages[0].Allowed || listB.Pages[0].ServeURL == "" || listB.Pages[0].CanManage {
		t.Fatalf("whitelisted memberB should open without managing: %+v", listB.Pages[0])
	}

	var listC api.WebPageList
	if code := l.asLogin(l.s.webToken, memberC, "GET", listURL, nil, &listC); code != 200 {
		t.Fatalf("memberC list = %d", code)
	}
	if listC.Pages[0].Allowed || listC.Pages[0].ServeURL != "" || listC.Pages[0].CanManage {
		t.Fatalf("memberC should remain blocked: %+v", listC.Pages[0])
	}

	// 3. memberB creates its own webpage: memberB and Master can manage, memberC cannot.
	var pageB api.WebPage
	if code := l.asLogin(l.s.webToken, memberB, "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:      "member-b-page",
		Channel: ch.ID,
		Title:   "Member B Page",
		Path:    dir,
		Access:  "all",
	}, &pageB); code != 200 {
		t.Fatalf("memberB create own page = %d", code)
	}
	if pageB.CreatedBy != memberB || !pageB.CanManage {
		t.Fatalf("unexpected memberB page: %+v", pageB)
	}
	if code := l.asLogin(l.s.webToken, memberC, "DELETE", "/v1/internal/webpages/member-b-page", nil, nil); code != 403 {
		t.Fatalf("memberC DELETE memberB page = %d, want 403", code)
	}
	if code := l.asLogin(l.s.webToken, master, "DELETE", "/v1/internal/webpages/member-b-page", nil, nil); code != 200 {
		t.Fatalf("master DELETE memberB page = %d, want 200", code)
	}
}

func TestWebPagesCachingCompressionAndStableTokens(t *testing.T) {
	t.Parallel()
	l := start(t)

	dir := t.TempDir()
	largeHTML := "<!doctype html><html><head><title>Report</title></head><body>" + strings.Repeat("<p>row data payload</p>", 200) + "</body></html>"
	largeJS := "window.DATA = " + strconv.Quote(strings.Repeat("abcdef0123456789", 100)) + ";\n"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(largeHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bundle.js"), []byte(largeJS), 0o644); err != nil {
		t.Fatal(err)
	}

	var ch struct{ ID string `json:"id"` }
	l.wantSat(200, "web", "channel.create", map[string]any{"_data": map[string]any{"cwd": atHost(l.work)}}, &ch)

	var statPage api.WebPage
	l.want(200, "socket", "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:      "cache-static",
		Channel: ch.ID,
		Title:   "报表",
		Path:    dir,
	}, &statPage)
	webH := l.s.Handler(false)

	// 1. Static HTML returns ETag + gzip when accepted, and 304 on matching If-None-Match.
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, webPageWithQuery(statPage.ServeURL, "theme=light&layout=desktop"), nil)
	req1.Host = "ir.test.local"
	req1.Header.Set("Accept-Encoding", "gzip")
	webH.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("static html status=%d", rec1.Code)
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("static html missing ETag")
	}
	if rec1.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("static html Content-Encoding=%q, want gzip", rec1.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(rec1.Body)
	if err != nil {
		t.Fatalf("gzip decode static html: %v", err)
	}
	plain, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil || !strings.Contains(string(plain), "data-ir-stage") || !strings.Contains(string(plain), "row data payload") {
		t.Fatalf("decoded static html invalid: err=%v len=%d", err, len(plain))
	}

	rec304 := httptest.NewRecorder()
	req304 := httptest.NewRequest(http.MethodGet, webPageWithQuery(statPage.ServeURL, "theme=light&layout=desktop"), nil)
	req304.Host = "ir.test.local"
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", etag)
	webH.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("static html conditional status=%d bodyLen=%d, want 304 empty", rec304.Code, rec304.Body.Len())
	}

	// 2. Compressible subresource returns ETag + gzip and 304 on If-None-Match, even after entry HTML changes.
	statBase := webPageBaseURL(statPage.ServeURL)
	recJS := httptest.NewRecorder()
	reqJS := httptest.NewRequest(http.MethodGet, statBase+"bundle.js", nil)
	reqJS.Host = "ir.test.local"
	reqJS.Header.Set("Accept-Encoding", "gzip")
	webH.ServeHTTP(recJS, reqJS)
	if recJS.Code != http.StatusOK || recJS.Header().Get("Content-Encoding") != "gzip" || recJS.Header().Get("ETag") == "" {
		t.Fatalf("bundle.js status=%d enc=%q etag=%q", recJS.Code, recJS.Header().Get("Content-Encoding"), recJS.Header().Get("ETag"))
	}
	jsGR, err := gzip.NewReader(recJS.Body)
	if err != nil {
		t.Fatalf("gzip decode bundle.js: %v", err)
	}
	jsPlain, err := io.ReadAll(jsGR)
	_ = jsGR.Close()
	if err != nil || string(jsPlain) != largeJS {
		t.Fatalf("decoded bundle.js mismatch: err=%v len=%d", err, len(jsPlain))
	}
	jsETag := recJS.Header().Get("ETag")

	later := time.Now().Add(2 * time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "index.html"), later, later); err != nil {
		t.Fatal(err)
	}
	var afterEdit api.WebPageList
	l.want(200, "socket", "GET", fmt.Sprintf("/v1/internal/webpages?channel=%s", url.QueryEscape(ch.ID)), nil, &afterEdit)
	if len(afterEdit.Pages) != 1 || webPageBaseURL(afterEdit.Pages[0].ServeURL) != statBase || afterEdit.Pages[0].ServeURL == statPage.ServeURL {
		t.Fatalf("unexpected ServeURL after entry edit: %+v vs %q", afterEdit.Pages, statPage.ServeURL)
	}
	recJS304 := httptest.NewRecorder()
	reqJS304 := httptest.NewRequest(http.MethodGet, webPageBaseURL(afterEdit.Pages[0].ServeURL)+"bundle.js", nil)
	reqJS304.Host = "ir.test.local"
	reqJS304.Header.Set("If-None-Match", jsETag)
	webH.ServeHTTP(recJS304, reqJS304)
	if recJS304.Code != http.StatusNotModified {
		t.Fatalf("bundle.js after entry edit status=%d, want 304", recJS304.Code)
	}

	// 3. Token survives simulated server restart (fresh in-memory webPageTokens sharing same store).
	var freshTokens webPageTokens
	holder := webPageHolder{page: "cache-static", local: true}
	t1 := l.s.wpTokens.issueForStore(l.s.st, holder)
	t2 := freshTokens.issueForStore(l.s.st, holder)
	if t1 == "" || t1 != t2 {
		t.Fatalf("token changed across restart: %q vs %q", t1, t2)
	}

	// 4. Service proxy strips upstream ETag on injected HTML, compresses with gzip, and pauses 502 retries when hidden.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("ETag", `"upstream-raw"`)
		_, _ = io.WriteString(w, largeHTML)
	}))
	t.Cleanup(backend.Close)
	u, _ := url.Parse(backend.URL)
	port, _ := strconv.Atoi(u.Port())

	var svcPage api.WebPage
	l.want(200, "socket", "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:      "cache-svc",
		Channel: ch.ID,
		Title:   "服务",
		Port:    port,
	}, &svcPage)

	recSvc := httptest.NewRecorder()
	reqSvc := httptest.NewRequest(http.MethodGet, svcPage.ServeURL, nil)
	reqSvc.Host = "ir.test.local"
	reqSvc.Header.Set("Accept", "text/html")
	reqSvc.Header.Set("Accept-Encoding", "gzip")
	webH.ServeHTTP(recSvc, reqSvc)
	if recSvc.Code != http.StatusOK || recSvc.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("service html status=%d enc=%q", recSvc.Code, recSvc.Header().Get("Content-Encoding"))
	}
	if recSvc.Header().Get("ETag") != "" {
		t.Fatalf("service html leaked stale upstream ETag %q", recSvc.Header().Get("ETag"))
	}

	// Close an ephemeral listener to trigger 502 error page and inspect visibility-aware retry script.
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := deadLn.Addr().(*net.TCPAddr).Port
	_ = deadLn.Close()
	var deadPage api.WebPage
	l.want(200, "socket", "POST", "/v1/internal/webpages", api.WebPageUpsert{
		ID:      "dead-svc",
		Channel: ch.ID,
		Title:   "离线服务",
		Port:    deadPort,
	}, &deadPage)
	rec502 := httptest.NewRecorder()
	req502 := httptest.NewRequest(http.MethodGet, deadPage.ServeURL, nil)
	req502.Host = "ir.test.local"
	webH.ServeHTTP(rec502, req502)
	if rec502.Code != http.StatusBadGateway {
		t.Fatalf("dead service status=%d, want 502", rec502.Code)
	}
	body502 := rec502.Body.String()
	if strings.Contains(body502, `http-equiv="refresh"`) || !strings.Contains(body502, `ir-stage-visibility`) {
		t.Fatalf("502 page should use ir-stage-visibility instead of meta refresh: %s", body502)
	}
}

func TestWebPageTokensLRUEviction(t *testing.T) {
	t.Parallel()
	var wt webPageTokens
	base := time.Now().Add(-time.Hour)
	wt.tokens = make(map[string]webPageGrant, webPageTokenCap)
	wt.byHolder = make(map[webPageHolder]string, webPageTokenCap)
	// Fill to cap with monotonically increasing lastUsed so oldest entries are deterministic.
	for i := 0; i < webPageTokenCap; i++ {
		h := webPageHolder{page: fmt.Sprintf("p-%d", i), local: true}
		tok := fmt.Sprintf("tok-%04d", i)
		wt.tokens[tok] = webPageGrant{
			holder:   h,
			gen:      0,
			exp:      time.Now().Add(time.Hour),
			lastUsed: base.Add(time.Duration(i) * time.Second),
		}
		wt.byHolder[h] = tok
	}
	// Touch tok-0000 via resolve so it becomes the most recently used and must survive eviction.
	if page, ok := wt.resolve("tok-0000"); !ok || page != "p-0" {
		t.Fatalf("resolve tok-0000 = (%q, %v)", page, ok)
	}
	// Issuing one more token triggers eviction of oldest quarter (tok-0001..tok-0512).
	fresh := wt.issue(webPageHolder{page: "p-new", local: true}, 0)
	if _, ok := wt.resolve(fresh); !ok {
		t.Fatal("fresh token not resolvable")
	}
	if _, ok := wt.resolve("tok-0000"); !ok {
		t.Fatal("recently resolved tok-0000 was evicted")
	}
	if _, ok := wt.resolve("tok-0001"); ok {
		t.Fatal("oldest tok-0001 survived LRU eviction")
	}
	if _, ok := wt.resolve(fmt.Sprintf("tok-%04d", webPageTokenCap-1)); !ok {
		t.Fatal("recent token was evicted")
	}
}
