package sessions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
)

// mem is a session's files kept in memory, as a far Iridium has them; older, one from before
// FileRead and UploadPart.
type mem struct {
	Sessions
	older  bool
	file   []byte
	calls  int
	got    []byte
	upload string
}

func (m *mem) FileRead(ctx context.Context, id, ref string, offset, length int64) (api.FileRef, []byte, error) {
	if m.older {
		return api.FileRef{}, nil, ErrOlder
	}
	m.calls++
	end := min(offset+min(length, MaxFolderRead), int64(len(m.file)))
	return api.FileRef{Name: "f", Size: int64(len(m.file))}, m.file[min(offset, end):end], nil
}

func (m *mem) UploadPart(ctx context.Context, id, upload, name string, size, offset int64, data []byte, sum string) (api.Upload, error) {
	if m.older {
		return api.Upload{}, ErrOlder
	}
	if len(data) > MaxFolderRead || offset != int64(len(m.got)) || (upload == "") != (offset == 0) || upload != "" && upload != m.upload {
		return api.Upload{}, errors.New("out of order")
	}
	m.calls++
	m.upload = "u1"
	m.got = append(m.got, data...)
	u := api.Upload{ID: m.upload, Size: size}
	if sum != "" {
		h := sha256.Sum256(m.got)
		if hex.EncodeToString(h[:]) != sum || int64(len(m.got)) != size {
			return api.Upload{}, files.ErrChecksum
		}
		u.File = &api.FileRef{Path: "/up/" + name, Size: size}
	}
	return u, nil
}

// A file of a far session crosses in pieces, each way, past the 32 MB one call carried before;
// an Iridium from before answers ErrOlder.
func TestFilePieces(t *testing.T) {
	ctx := context.Background()
	big := make([]byte, 32<<20+3*MaxFolderRead/2)
	for i := range big {
		big[i] = byte(i / 4096)
	}

	m := &mem{file: big}
	f, src, err := ReadFile(ctx, m, "s1", "r")
	if err != nil || f.Size != int64(len(big)) {
		t.Fatalf("read: %+v %v", f, err)
	}
	if got, err := io.ReadAll(src); err != nil || !bytes.Equal(got, big) {
		t.Fatalf("read: %d bytes, %v", len(got), err)
	}
	if want := 1 + (len(big)+MaxFolderRead-1)/MaxFolderRead; m.calls != want {
		t.Fatalf("read in %d calls, want %d", m.calls, want)
	}
	// Anywhere in it, as a page's Range asks.
	piece := make([]byte, 100)
	if _, err := src.ReadAt(piece, MaxFolderRead-50); err != nil || !bytes.Equal(piece, big[MaxFolderRead-50:MaxFolderRead+50]) {
		t.Fatalf("a piece across two: %v", err)
	}

	m = &mem{}
	got, err := PutFile(ctx, m, "s1", "big.bin", bytes.NewReader(big), int64(len(big)))
	if err != nil || got.Path != "/up/big.bin" || !bytes.Equal(m.got, big) {
		t.Fatalf("put: %+v %v (%d bytes there)", got, err, len(m.got))
	}
	m = &mem{}
	if got, err := PutFile(ctx, m, "s1", "empty", bytes.NewReader(nil), 0); err != nil || got.Path != "/up/empty" || m.calls != 1 {
		t.Fatalf("an empty file: %+v %v", got, err)
	}
	if _, err := PutFile(ctx, &mem{}, "s1", "short", bytes.NewReader(big[:10]), 20); err == nil {
		t.Fatal("a file shorter than it said put")
	}

	old := &mem{older: true, file: big[:1000]}
	if _, _, err := ReadFile(ctx, old, "s1", "r"); !errors.Is(err, ErrOlder) {
		t.Fatalf("read from one from before: %v", err)
	}
	if _, err := PutFile(ctx, old, "s1", "small", bytes.NewReader(big[:1000]), 1000); !errors.Is(err, ErrOlder) {
		t.Fatalf("put to one from before: %v", err)
	}
}
