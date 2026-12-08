package files

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An HTML preview drawn in a message (?embed) carries the height reporter at its end; the same
// preview elsewhere, and a download, do not. The CSP is the preview's own, unchanged: inline
// script allowed by 'unsafe-inline' alone (a hash or nonce would turn it off).
func TestHTMLEmbedReporter(t *testing.T) {
	const page = "<!doctype html><html><body><p>Graph</p></body></html>"
	get := func(q string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		ServePathContent(w, httptest.NewRequest("GET", "/x?"+q, nil), "a.html", time.Unix(1, 0), strings.NewReader(page))
		return w
	}
	w := get("preview=html&embed")
	body, csp := w.Body.String(), w.Header().Get("Content-Security-Policy")
	if w.Code != http.StatusOK || !strings.HasPrefix(body, page) || !strings.HasSuffix(body, heightReporter) {
		t.Fatalf("embed: %d %q", w.Code, body)
	}
	if !strings.Contains(heightReporter, `type:"ir-embed-height"`) || !strings.Contains(heightReporter, "ResizeObserver") {
		t.Fatal("the reporter tells the height")
	}
	if !strings.HasPrefix(csp, "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' https://persistent.oaistatic.com/plugins/visualize/;") ||
		strings.Contains(csp, "nonce-") || strings.Contains(csp, "sha256-") || strings.Contains(csp, "allow-same-origin") || !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Fatalf("csp: %s", csp)
	}
	if w := get("preview=html"); strings.Contains(w.Body.String(), "ir-embed-height") || w.Body.String() != page {
		t.Fatalf("a preview not embedded has no reporter: %q", w.Body.String())
	}
	if w := get("preview=html&embed&download"); w.Body.String() != page {
		t.Fatalf("a download is the file: %q", w.Body.String())
	}
	// A fragment: its head first, the reporter last.
	w = httptest.NewRecorder()
	ServeHTMLPreview(w, httptest.NewRequest("GET", "/x?preview=html&embed", nil), "f.html", "", strings.NewReader("<h2>x</h2>"))
	if b := w.Body.String(); !strings.HasPrefix(b, "<!doctype html>") || !strings.HasSuffix(b, "<h2>x</h2>"+heightReporter) {
		t.Fatalf("fragment: %q", b)
	}
}

// A preview is kept and asked again (no-cache, never immutable): 304 while the file is the same,
// 200 once it changed; the embedded and the plain one have their own ETags.
func TestHTMLPreviewRevalidates(t *testing.T) {
	r := newRig(t)
	path := filepath.Join(t.TempDir(), "a.html")
	if err := os.WriteFile(path, []byte("<p>one</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func(q, match string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/x?"+q, nil)
		if match != "" {
			req.Header.Set("If-None-Match", match)
		}
		w := httptest.NewRecorder()
		r.s.ServeFile(w, req, path)
		return w
	}
	first := get("preview=html&embed", "")
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || tag == "" || first.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("first: %d %s", first.Code, first.Header())
	}
	if plain := get("preview=html", "").Header().Get("ETag"); plain == tag || plain == "" {
		t.Fatalf("plain and embedded share an ETag: %s", plain)
	}
	if again := get("preview=html&embed", tag); again.Code != http.StatusNotModified || again.Body.Len() != 0 || again.Header().Get("ETag") != tag {
		t.Fatalf("unchanged: %d %s", again.Code, again.Header())
	}
	if err := os.WriteFile(path, []byte("<p>two, longer</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed := get("preview=html&embed", tag)
	if changed.Code != http.StatusOK || !strings.Contains(changed.Body.String(), "two") || changed.Header().Get("ETag") == tag {
		t.Fatalf("changed: %d %s", changed.Code, changed.Header())
	}
	// Bytes given with no validator (another Iridium's): an ETag of the bytes, revalidated too.
	w := httptest.NewRecorder()
	ServeHTMLPreview(w, httptest.NewRequest("GET", "/x?preview=html", nil), "g.html", "", strings.NewReader("<p>g</p>"))
	given := w.Header().Get("ETag")
	req := httptest.NewRequest("GET", "/x?preview=html", nil)
	req.Header.Set("If-None-Match", given)
	w = httptest.NewRecorder()
	ServeHTMLPreview(w, req, "g.html", "", strings.NewReader("<p>g</p>"))
	if given == "" || w.Code != http.StatusNotModified {
		t.Fatalf("given: %q %d", given, w.Code)
	}
}
