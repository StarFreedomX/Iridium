package sessions

import (
	"context"

	"github.com/kumoSleeping/iridium/internal/api"
)

// PeerFolders are the files another Iridium (B) reads of this one (A) over the connection
// (docs/node.md "目标"): those in the folders of the groups A shares with it, by the file
// browser's rules, nothing written. A answers each by its link as it is now (one check there);
// a path outside them is refused, and with no group shared there is nothing.
type PeerFolders interface {
	// Folders are the folders shared: the shared groups' own, whole paths as A writes them.
	Folders(ctx context.Context) ([]string, error)
	// FolderList is one level of the directory at path (its path '/'-separated).
	FolderList(ctx context.Context, path string) (api.DirListing, error)
	// FolderStat is what is at path: whether there is anything, and what.
	FolderStat(ctx context.Context, path string) (api.DirEntry, error)
	// FolderRead is at most length bytes (MaxFolderRead) of the file at path from offset; fewer
	// at its end.
	FolderRead(ctx context.Context, path string, offset, length int64) ([]byte, error)
}

// MaxFolderRead is the most one FolderRead gives.
const MaxFolderRead = 4 << 20

// The calls of PeerFolders, each made there.

func (r *Remote) Folders(ctx context.Context) (out []string, err error) {
	err = r.call(ctx, "Folders", []any{&out})
	return
}

func (r *Remote) FolderList(ctx context.Context, path string) (l api.DirListing, err error) {
	err = r.call(ctx, "FolderList", []any{&l}, path)
	return
}

func (r *Remote) FolderStat(ctx context.Context, path string) (e api.DirEntry, err error) {
	err = r.call(ctx, "FolderStat", []any{&e}, path)
	return
}

func (r *Remote) FolderRead(ctx context.Context, path string, offset, length int64) (b []byte, err error) {
	err = r.call(ctx, "FolderRead", []any{&b}, path, offset, length)
	return
}

var _ PeerFolders = (*Remote)(nil)
