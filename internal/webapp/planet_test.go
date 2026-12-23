package webapp

import (
	"compress/gzip"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

// A page names the planet's scripts by what they hold; named so they are kept, else never.
func TestPlanetScriptsKept(t *testing.T) {
	page := string(Stamp([]byte(`<link href="/_ir/planet.js"><link href="/_ir/planet-engine.js">`)))
	for _, p := range []string{"/_ir/planet.js", "/_ir/planet-engine.js"} {
		if !strings.Contains(page, p+"?v="+planetV+`"`) {
			t.Fatalf("%s not named in %s", p, page)
		}
		for path, want := range map[string]string{p: "no-store", p + "?v=old": "no-store", p + "?v=" + planetV: "public, max-age=31536000, immutable"} {
			w := httptest.NewRecorder()
			if !Planet(w, httptest.NewRequest("GET", path, nil)) || w.Header().Get("Cache-Control") != want {
				t.Fatalf("%s: %v", path, w.Header())
			}
		}
		plain, r := httptest.NewRecorder(), httptest.NewRequest("GET", p, nil)
		Planet(plain, r)
		r.Header.Set("Accept-Encoding", "gzip, br")
		w := httptest.NewRecorder()
		Planet(w, r)
		z, err := gzip.NewReader(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(z); string(got) != plain.Body.String() || len(got) == 0 {
			t.Fatalf("%s: gzipped differs", p)
		}
	}
	if Planet(httptest.NewRecorder(), httptest.NewRequest("GET", "/_ir/gate.js", nil)) {
		t.Fatal("gate.js is not the planet's")
	}
}
