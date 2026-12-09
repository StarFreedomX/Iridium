package files

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
