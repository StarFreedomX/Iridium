package sessions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/folder"
)

// A file of a session another Iridium runs, either way, in pieces over the connection as the
// files of a shared folder are (FolderRead, folder.Pieced): as large as a file there or here may
// be (kumo, 2026-12-09: 远端和本地一样). An Iridium from before FileRead and UploadPart: the
// file whole in one call, at most MaxFile.

// ErrOlderTooLarge: a file past MaxFile, to or from an Iridium from before FileRead and
// UploadPart (ErrOlder), which takes or gives one whole.
var ErrOlderTooLarge = fmt.Errorf("%w: %w: at most %d MB", files.ErrTooLarge, ErrOlder, MaxFile>>20)

// ReadFile is file ref of session id's record wherever it runs: what it is, and its bytes, each
// piece asked there as it is read (FileRead, its calls under ctx).
func ReadFile(ctx context.Context, s Sessions, id, ref string) (api.FileRef, *io.SectionReader, error) {
	f, _, err := s.FileRead(ctx, id, ref, 0, 0)
	if errors.Is(err, ErrOlder) {
		f, b, err := s.File(ctx, id, ref)
		if err != nil {
			return api.FileRef{}, nil, err
		}
		return f, io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b))), nil
	}
	if err != nil {
		return api.FileRef{}, nil, err
	}
	read := folder.NewPieced(func(offset, length int64) ([]byte, error) {
		_, b, err := s.FileRead(ctx, id, ref, offset, length)
		return b, err
	})
	return f, io.NewSectionReader(read, 0, f.Size), nil
}

// PutFile puts the next size bytes of r, a file named name, into session id's uploads where it
// runs (UploadPart, a piece a call): what it is there.
func PutFile(ctx context.Context, s Sessions, id, name string, r io.Reader, size int64) (api.FileRef, error) {
	buf := make([]byte, max(0, min(size, MaxFolderRead)))
	h := sha256.New()
	var upload string
	for offset := int64(0); ; {
		n, err := io.ReadFull(r, buf[:min(int64(len(buf)), size-offset)])
		if err != nil {
			return api.FileRef{}, err
		}
		h.Write(buf[:n])
		var sum string
		if offset+int64(n) == size {
			sum = hex.EncodeToString(h.Sum(nil))
		}
		u, err := s.UploadPart(ctx, id, upload, name, size, offset, buf[:n], sum)
		if errors.Is(err, ErrOlder) && upload == "" {
			return putWhole(ctx, s, id, name, io.MultiReader(bytes.NewReader(buf[:n]), r), size)
		}
		if err != nil {
			return api.FileRef{}, err
		}
		upload, offset = u.ID, offset+int64(n)
		if sum != "" {
			if u.File == nil {
				return api.FileRef{}, fmt.Errorf("upload %s: no file", u.ID)
			}
			return *u.File, nil
		}
	}
}

// putWhole is PutFile to an Iridium from before UploadPart: the file whole, at most MaxFile.
func putWhole(ctx context.Context, s Sessions, id, name string, r io.Reader, size int64) (api.FileRef, error) {
	if size > MaxFile {
		return api.FileRef{}, ErrOlderTooLarge
	}
	b, err := io.ReadAll(io.LimitReader(r, size))
	if err != nil {
		return api.FileRef{}, err
	}
	// 32 MB in one call takes a while, past a call's own time.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	return s.Upload(ctx, id, name, b)
}
