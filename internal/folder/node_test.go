package folder

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/pathsafe"
)

// far shares /g, holding big (farPiece and a bit more of 'x').
type far struct{ reads int }

const bigSize = farPiece + 3

func (f *far) FolderList(ctx context.Context, path string) (api.DirListing, error) {
	return api.DirListing{Path: path, Open: true}, nil
}
func (f *far) FolderStat(ctx context.Context, path string) (api.DirEntry, error) {
	if path != "/g/big" {
		return api.DirEntry{}, files.ErrNoRef // as it crosses (sessions' no_file)
	}
	return api.DirEntry{Name: "big", Type: "file", Size: bigSize}, nil
}
func (f *far) FolderRead(ctx context.Context, path string, offset, length int64) ([]byte, error) {
	f.reads++
	return []byte(strings.Repeat("x", int(min(length, bigSize-offset)))), nil
}

// Another Iridium's folder: read in its pieces, never written, nothing there as here.
func TestNode(t *testing.T) {
	ctx := context.Background()
	f := &far{}
	n := Node("app", f, []string{"/g"})
	if n.App() != "app" || n.Native("") != "/g" || !n.IsAbs("/g/x") || !n.IsAbs(`C:\x`) || n.IsAbs("x") || n.Join("/g/", "a") != "/g/a" {
		t.Fatal("paths")
	}
	for p, up := range map[string]string{"/g/a/": "/g", "/g": "/", "/": "", "C:/x": "C:/", `C:\x\y`: `C:\x`, "C:/": "", "~/a": "~", "~": ""} {
		if got := n.Dir(p); got != up {
			t.Errorf("Dir(%q): %q, want %q", p, got, up)
		}
	}
	l, err := n.List(ctx, "/g")
	if err != nil || !l.ReadOnly || l.Entries == nil {
		t.Fatalf("list: %+v %v", l, err)
	}
	file, err := n.Open(ctx, "/g/big")
	if err != nil {
		t.Fatal(err)
	}
	// In its pieces (as the server copies it, piecesWriter): a call each.
	var got strings.Builder
	n2, err := io.CopyBuffer(struct{ io.Writer }{&got}, file, make([]byte, Pieces(file)))
	if err != nil || n2 != bigSize || f.reads != 2 || Pieces(file) != farPiece {
		t.Fatalf("read: %d %v, %d calls", n2, err, f.reads)
	}
	if _, err := n.Stat(ctx, "/g/none"); !IsNotExist(err) {
		t.Fatalf("none: %v", err)
	}
	if err := n.Mkdir(ctx, "/g/x"); !errors.Is(err, pathsafe.ErrDenied) {
		t.Fatalf("mkdir: %v", err)
	}
	if err := n.Write(ctx, "/g/x", strings.NewReader(""), 0); !errors.Is(err, pathsafe.ErrDenied) {
		t.Fatalf("write: %v", err)
	}
	if _, err := n.Browser("/g/sub").Stat(ctx, "/g/big"); !errors.Is(err, pathsafe.ErrOutside) {
		t.Fatalf("out of scope: %v", err)
	}
}
