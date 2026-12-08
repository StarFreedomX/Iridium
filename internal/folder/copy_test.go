package folder_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/folder"
)

// A copy to this computer's folder or a computer's: it goes on with its asker gone before it
// began; the same asked while it runs is the same copy; the file arrives whole, its sha256 said;
// never over a file.
func TestCopies(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, to folder.Folder, dir string) {
		from := folder.Host(files.New(files.Options{State: t.TempDir()}))
		src := filepath.Join(t.TempDir(), "big.bin")
		data := bytes.Repeat([]byte("Iridium!"), 300_000)
		os.WriteFile(src, data, 0o640)
		st, err := from.Stat(t.Context(), src)
		if err != nil {
			t.Fatal(err)
		}
		gone, cancel := context.WithCancel(context.Background())
		cancel()
		release := make(chan struct{})
		var once sync.Once
		var c folder.Copies
		c.Piece = func(int64) { once.Do(func() { <-release }) }
		dst := filepath.Join(dir, "big.bin")
		j := c.Start(gone, from, src, st, to, dst)
		if again := c.Start(t.Context(), from, src, st, to, dst); again != j {
			t.Error("the same copy asked again: another")
		}
		close(release)
		<-j.Done()
		res, err := j.Result()
		sum := sha256.Sum256(data)
		if err != nil || res.Path != dst || res.Size != int64(len(data)) || res.Sha256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("copied: %+v %v", res, err)
		}
		if b, _ := os.ReadFile(dst); !bytes.Equal(b, data) {
			t.Fatal("there: not the same")
		}
		j = c.Start(t.Context(), from, src, st, to, dst)
		<-j.Done()
		if _, err := j.Result(); err == nil {
			t.Error("copied over a file")
		}
	})
}

// A copy here cut off (its source failing midway) leaves its part; asked again, it is taken up
// from where the part ends, the source read from there alone, and the part goes.
func TestCopiesTakenUp(t *testing.T) {
	t.Parallel()
	to := folder.Host(files.New(files.Options{State: t.TempDir()}))
	dir := t.TempDir()
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	src := &flaky{Folder: to, data: data, failAt: 300_000, from: -1}
	st := api.DirEntry{Name: "a.bin", Type: "file", Size: int64(len(data)), Mtime: 1}
	dst := filepath.Join(dir, "a.bin")
	var c folder.Copies
	j := c.Start(t.Context(), src, "/far/a.bin", st, to, dst)
	<-j.Done()
	if _, err := j.Result(); err == nil {
		t.Fatal("a source failing: copied")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("a file cut off at the place")
	}
	parts, _ := filepath.Glob(filepath.Join(dir, ".a.bin.*.part"))
	if len(parts) != 1 {
		t.Fatalf("parts: %v", parts)
	}
	if p, _ := os.Stat(parts[0]); p == nil || p.Size() != 300_000 {
		t.Fatalf("the part: %v", p)
	}
	src.failAt, src.from = -1, -1
	j = c.Start(t.Context(), src, "/far/a.bin", st, to, dst)
	<-j.Done()
	res, err := j.Result()
	sum := sha256.Sum256(data)
	if err != nil || res.Sha256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("taken up: %+v %v", res, err)
	}
	if src.from != 300_000 {
		t.Errorf("read again from %d", src.from)
	}
	if b, _ := os.ReadFile(dst); !bytes.Equal(b, data) {
		t.Error("taken up: not the same")
	}
	if p, _ := filepath.Glob(filepath.Join(dir, ".a.bin.*.part")); len(p) != 0 {
		t.Errorf("parts left: %v", p)
	}
}

// flaky is a place whose one file is data, its reads failing past failAt (-1: never); from, the
// least offset read (-1: none yet).
type flaky struct {
	folder.Folder
	mu           sync.Mutex
	data         []byte
	failAt, from int64
}

func (f *flaky) App() string { return "far" }

func (f *flaky) Open(context.Context, string) (folder.File, error) {
	return flakyFile{io.NewSectionReader(f, 0, int64(len(f.data)))}, nil
}

func (f *flaky) ReadAt(p []byte, off int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.from < 0 || off < f.from {
		f.from = off
	}
	if f.failAt >= 0 && off+int64(len(p)) > f.failAt {
		n := copy(p, f.data[off:max(off, f.failAt)])
		return n, errors.New("cut off")
	}
	n := copy(p, f.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

type flakyFile struct{ *io.SectionReader }

func (flakyFile) Close() error               { return nil }
func (flakyFile) Stat() (fs.FileInfo, error) { return nil, errors.New("no info") }
