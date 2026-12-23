package executor

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

// A file written in pieces (wire.CapWritePart): only in order, checked whole, never over a file,
// nothing at its place till it is done; a part dropped is gone; no ID that is not one.
func TestWritePart(t *testing.T) {
	root := t.TempDir()
	e, err := New(Options{State: t.TempDir(), Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "sub", "f.bin")
	const up = "0123456789abcdef0123"
	sum := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	if err := e.writePart(p, "../x", 0, []byte("a"), nil); !wire.IsCode(err, wire.CodeBadRequest) {
		t.Errorf("an ID that is not one: %v", err)
	}
	if err := e.writePart(p, up, 3, []byte("a"), nil); !wire.IsCode(err, wire.CodeBadRequest) {
		t.Errorf("a piece with none before: %v", err)
	}
	if err := e.writePart(p, up, 0, []byte("abc"), nil); err != nil {
		t.Fatal(err)
	}
	if err := e.writePart(p, up, 5, []byte("x"), nil); !wire.IsCode(err, wire.CodeBadRequest) {
		t.Errorf("a piece out of place: %v", err)
	}
	if err := e.writePart(p, up, 3, []byte("def"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err == nil {
		t.Error("at its place before it is done")
	}
	if err := e.writeDone(p, up, sum([]byte("abcdeX")), false, nil); !wire.IsCode(err, wire.CodeBadRequest) {
		t.Errorf("a wrong sha256: %v", err)
	}
	// The part went with the wrong sum: begun again.
	e.writePart(p, up, 0, []byte("abcdef"), nil)
	if err := e.writeDone(p, up, sum([]byte("abcdef")), false, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "abcdef" {
		t.Errorf("done: %q", b)
	}
	e.writePart(p, up, 0, []byte("zz"), nil)
	if err := e.writeDone(p, up, sum([]byte("zz")), false, nil); !wire.IsCode(err, wire.CodeExists) {
		t.Errorf("over a file: %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "abcdef" {
		t.Errorf("the file there: %q", b)
	}
	e.writePart(p, up, 0, []byte("zz"), nil)
	if err := e.writeDrop(p, up); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(filepath.Dir(p)); err != nil || len(left) != 1 {
		t.Errorf("left beside the file: %v %v", left, err)
	}
}

// A write given a scope (wire.CapWriteScope) is held to it, resolved, as a read is: in pieces,
// whole, a folder made.
func TestWriteScope(t *testing.T) {
	root := t.TempDir()
	e, err := New(Options{State: t.TempDir(), Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(root, "in")
	if err := os.Mkdir(in, 0o755); err != nil {
		t.Fatal(err)
	}
	// A link inside that leads out of it.
	if err := os.Symlink(root, filepath.Join(in, "up")); err != nil {
		t.Fatal(err)
	}
	scope := []string{in}
	const up = "0123456789abcdef0123"
	data := []byte("a")
	sum := sha256.Sum256(data)
	for _, p := range []string{filepath.Join(root, "x"), filepath.Join(in, "up", "x")} {
		if err := e.writePart(p, up, 0, data, scope); !wire.IsCode(err, wire.CodeDenied) {
			t.Errorf("a piece at %s: %v", p, err)
		}
		if err := e.write(p, data, hex.EncodeToString(sum[:]), false, scope); !wire.IsCode(err, wire.CodeDenied) {
			t.Errorf("a file at %s: %v", p, err)
		}
		if _, err := e.handle(t.Context(), "fs.mkdir", []byte(`{"path":"`+p+`","scope":["`+in+`"]}`)); !wire.IsCode(err, wire.CodeDenied) {
			t.Errorf("a folder at %s: %v", p, err)
		}
		if _, err := os.Stat(p); err == nil {
			t.Errorf("written: %s", p)
		}
	}
	p := filepath.Join(in, "ok")
	if err := e.writePart(p, up, 0, data, scope); err != nil {
		t.Fatal(err)
	}
	if err := e.writeDone(p, up, hex.EncodeToString(sum[:]), false, scope); err != nil {
		t.Fatal(err)
	}
	if _, err := e.handle(t.Context(), "fs.mkdir", []byte(`{"path":"`+filepath.Join(in, "d")+`","scope":["`+in+`"]}`)); err != nil {
		t.Fatal(err)
	}
}
