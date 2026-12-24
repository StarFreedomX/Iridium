package files

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestServePDFAndSVGAndMediaPathCSP(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := New(Options{State: filepath.Join(dir, "state")})

	pdfPath := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4\n%%EOF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.ServeFile(w, httptest.NewRequest(http.MethodGet, "/files/doc.pdf", nil), pdfPath)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("pdf ServeFile: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if csp := w.Header().Get("Content-Security-Policy"); strings.Contains(csp, "sandbox") || !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Fatalf("pdf CSP should allow same-origin iframe viewer without sandbox: %q", csp)
	}
	if disp := w.Header().Get("Content-Disposition"); !strings.HasPrefix(disp, "inline") {
		t.Fatalf("pdf Content-Disposition: %q", disp)
	}

	svgPath := filepath.Join(dir, "icon.svg")
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	s.ServeFile(w, httptest.NewRequest(http.MethodGet, "/files/icon.svg", nil), svgPath)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("svg ServeFile: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Fatalf("svg CSP must keep sandbox: %q", csp)
	}

	// ServePathContent (file browser) allows inline PDF (pdfCSP), sandboxed SVG, and sandboxed video/audio.
	now := time.Now()
	cases := []struct {
		name     string
		query    string
		wantType string
		wantDisp string
		wantSand bool
	}{
		{"a.pdf", "", "application/pdf", "inline", false},
		{"a.pdf", "?download=1", "application/octet-stream", "attachment", true},
		{"a.svg", "", "image/svg+xml", "inline", true},
		{"clip.mp4", "", "video/mp4", "inline", true},
		{"song.mp3", "", "audio/mpeg", "inline", true},
		{"voice.m4a", "", "audio/mp4", "inline", true},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		ServePathContent(rec, httptest.NewRequest(http.MethodGet, "/content"+tc.query, nil), tc.name, now, bytes.NewReader([]byte("dummy")))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != tc.wantType {
			t.Errorf("%s%s: code=%d type=%q want %q", tc.name, tc.query, rec.Code, rec.Header().Get("Content-Type"), tc.wantType)
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Disposition"), tc.wantDisp) {
			t.Errorf("%s%s: disp=%q want %q", tc.name, tc.query, rec.Header().Get("Content-Disposition"), tc.wantDisp)
		}
		hasSand := strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox")
		if hasSand != tc.wantSand {
			t.Errorf("%s%s: csp=%q sandbox=%v want %v", tc.name, tc.query, rec.Header().Get("Content-Security-Policy"), hasSand, tc.wantSand)
		}
	}
}

func TestMediaPreviewCompressionAndVideoThumb(t *testing.T) {
	if !hasFFmpeg() {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	s := New(Options{State: state})

	// 1. A high-bitrate MP4 past what is served as it is: its preview is smaller; its poster thumb.
	videoPath := filepath.Join(dir, "big.mp4")
	cmd := exec.Command(ffmpegPath(),
		"-nostdin", "-y", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "14",
		"-c:a", "aac", "-b:a", "192k",
		videoPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate test video: %v (%s)", err, out)
	}
	vst, err := os.Stat(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	if vst.Size() <= videoTranscodeMin {
		t.Fatalf("test video too small (%d bytes) to exercise transcode threshold", vst.Size())
	}

	vQuery := "?preview=media&v=" + strconv.FormatInt(vst.ModTime().UnixMilli(), 10)
	w := httptest.NewRecorder()
	s.ServeFile(w, httptest.NewRequest(http.MethodGet, "/files/big.mp4"+vQuery, nil), videoPath)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("video preview: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if w.Body.Len() == 0 || int64(w.Body.Len()) >= vst.Size() {
		t.Fatalf("expected a preview smaller than %d bytes, got %d", vst.Size(), w.Body.Len())
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("versioned media preview should be immutable: %q", w.Header().Get("Cache-Control"))
	}

	// Range request hits cached compressed file cleanly.
	wr := httptest.NewRecorder()
	rreq := httptest.NewRequest(http.MethodGet, "/files/big.mp4"+vQuery, nil)
	rreq.Header.Set("Range", "bytes=0-1023")
	s.ServeFile(wr, rreq, videoPath)
	if wr.Code != http.StatusPartialContent || wr.Body.Len() != 1024 {
		t.Fatalf("video preview range: %d len=%d", wr.Code, wr.Body.Len())
	}

	// Another video, not asked for yet: a HEAD does not wait for its copy, it begins it.
	other := filepath.Join(dir, "other.mp4")
	b, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, b, 0o600); err != nil {
		t.Fatal(err)
	}
	ask := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeFile(w, httptest.NewRequest(method, "/files/x?preview=media", nil), path)
		return w
	}
	if w := ask(http.MethodHead, other); w.Code != http.StatusAccepted {
		t.Fatalf("asked ahead: %d, want 202 while it is made", w.Code)
	}
	if w := ask(http.MethodGet, other); w.Code != http.StatusOK || int64(w.Body.Len()) >= vst.Size() {
		t.Fatalf("waited for: %d len=%d", w.Code, w.Body.Len())
	}
	if w := ask(http.MethodHead, other); w.Code != http.StatusOK {
		t.Fatalf("asked once made: %d", w.Code)
	}

	// Download always returns the original lossless bytes.
	wd := httptest.NewRecorder()
	s.ServeFile(wd, httptest.NewRequest(http.MethodGet, "/files/big.mp4?download", nil), videoPath)
	if wd.Code != http.StatusOK || int64(wd.Body.Len()) != vst.Size() {
		t.Fatalf("video download: %d len=%d want %d", wd.Code, wd.Body.Len(), vst.Size())
	}

	// Video poster thumbnail returns a valid JPEG.
	wt := httptest.NewRecorder()
	s.Thumb(wt, httptest.NewRequest(http.MethodGet, "/files/big.mp4/thumb?size=512", nil), videoPath, 512)
	if wt.Code != http.StatusOK || wt.Header().Get("Content-Type") != "image/jpeg" || !bytes.HasPrefix(wt.Body.Bytes(), []byte{0xff, 0xd8}) {
		t.Fatalf("video thumb: %d %q len=%d", wt.Code, wt.Header().Get("Content-Type"), wt.Body.Len())
	}

	// 2. An uncompressed WAV: its preview is M4A, and smaller.
	wavPath := filepath.Join(dir, "voice.wav")
	acmd := exec.Command(ffmpegPath(),
		"-nostdin", "-y", "-loglevel", "error",
		"-f", "lavfi", "-i", "sine=frequency=523:duration=3",
		wavPath,
	)
	if out, err := acmd.CombinedOutput(); err != nil {
		t.Fatalf("generate test wav: %v (%s)", err, out)
	}
	ast, err := os.Stat(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	wa := httptest.NewRecorder()
	s.ServeFile(wa, httptest.NewRequest(http.MethodGet, "/files/voice.wav?preview=media", nil), wavPath)
	if wa.Code != http.StatusOK || wa.Header().Get("Content-Type") != "audio/mp4" {
		t.Fatalf("audio preview: %d %q", wa.Code, wa.Header().Get("Content-Type"))
	}
	if wa.Body.Len() == 0 || int64(wa.Body.Len()) >= ast.Size() {
		t.Fatalf("expected a preview smaller than %d bytes, got %d", ast.Size(), wa.Body.Len())
	}

	// 3. A sound compressed already is its own preview, whatever its size: at once, as it is.
	m4aPath := filepath.Join(dir, "song.m4a")
	if out, err := exec.Command(ffmpegPath(), "-nostdin", "-y", "-loglevel", "error",
		"-f", "lavfi", "-i", "anoisesrc=duration=12", "-c:a", "aac", "-b:a", "256k", m4aPath).CombinedOutput(); err != nil {
		t.Fatalf("generate test m4a: %v (%s)", err, out)
	}
	song, err := os.ReadFile(m4aPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(song) <= audioTranscodeMin {
		t.Fatalf("test sound too small (%d bytes)", len(song))
	}
	if w := ask(http.MethodHead, m4aPath); w.Code != http.StatusOK {
		t.Fatalf("a compressed sound asked ahead: %d", w.Code)
	}
	if w := ask(http.MethodGet, m4aPath); !bytes.Equal(w.Body.Bytes(), song) {
		t.Fatalf("a compressed sound was compressed again: %d bytes of %d", w.Body.Len(), len(song))
	}
}

// The page reads an Office file as JSON wherever it is served from; a download is the file itself.
func TestServeDocument(t *testing.T) {
	t.Parallel()
	const path = "../office/testdata/t.docx"
	s := New(Options{State: t.TempDir()})
	get := func(q string, serve func(http.ResponseWriter, *http.Request)) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		serve(w, httptest.NewRequest(http.MethodGet, "/f"+q, nil))
		return w
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, serve := range map[string]func(http.ResponseWriter, *http.Request){
		"here": func(w http.ResponseWriter, r *http.Request) { s.ServeFile(w, r, path) },
		"browser": func(w http.ResponseWriter, r *http.Request) {
			ServePathContent(w, r, "t.docx", time.Now(), bytes.NewReader(b))
		},
		"given": func(w http.ResponseWriter, r *http.Request) {
			ServeGiven(w, r, "t.docx", time.Now(), bytes.NewReader(b))
		},
	} {
		if w := get("?preview=document", serve); w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), `{"kind":"text"`) {
			t.Errorf("%s: %d %.80s", name, w.Code, w.Body)
		}
		if w := get("?preview=document&download", serve); !bytes.Equal(w.Body.Bytes(), b) {
			t.Errorf("%s: a download is not the file", name)
		}
	}
	w := get("?preview=document", func(w http.ResponseWriter, r *http.Request) {
		ServeGiven(w, r, "t.docx", time.Now(), strings.NewReader("no zip"))
	})
	if w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), `"not_document"`) {
		t.Errorf("not one: %d %s", w.Code, w.Body)
	}
}
