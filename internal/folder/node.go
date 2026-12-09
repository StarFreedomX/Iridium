package folder

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/pathsafe"
)

// Far is what another Iridium linked here gives of its files (sessions.Remote, over the
// sessions connection): those in the folders of the groups it shares with this one, read
// only; it holds them to those itself (sessions.PeerFolders).
type Far interface {
	FolderList(ctx context.Context, path string) (api.DirListing, error)
	FolderStat(ctx context.Context, path string) (api.DirEntry, error)
	FolderRead(ctx context.Context, path string, offset, length int64) ([]byte, error)
}

// FarWriter is a Far that takes files and folders too: a computer at the Iridium that called an
// agent's turn, as that one serves it to the agent (server's callerFolder).
type FarWriter interface {
	FolderWrite(ctx context.Context, path string, r io.Reader, size int64) error
	FolderMkdir(ctx context.Context, path string) error
}

// farPiece is the most one FolderRead is asked for (sessions.MaxFolderRead).
const farPiece = 4 << 20

// errFarReadOnly: another Iridium's folders are asked to take a file or a folder.
var errFarReadOnly = fmt.Errorf("%w: another Iridium's folders are read only", pathsafe.ErrDenied)

// Node is the files another Iridium (app, its app's ID here) shares with this one, through f;
// roots, its shared folders as it said them. Every one of its paths is whole as it writes them
// ('/'-separated, or a drive's); it resolves ~ itself. Read only (the file browser's rules
// there, whatever is asked), unless f is a FarWriter: then it writes too, its Browser not.
func Node(app string, f Far, roots []string) Folder { return &node{app: app, f: f, roots: roots} }

type node struct {
	app   string
	f     Far
	roots []string
	scope []string
	ro    bool // a Browser's: writes nothing whatever f takes
}

// writer is f as it writes, if it does and n may.
func (n *node) writer() (FarWriter, bool) {
	fw, ok := n.f.(FarWriter)
	return fw, ok && !n.ro
}

func (n *node) App() string { return n.app }

func (n *node) Native(p string) string {
	if p == "" && len(n.roots) > 0 {
		return n.roots[0]
	}
	return p
}

func (n *node) IsAbs(p string) bool {
	return strings.HasPrefix(p, "/") || p == "~" || strings.HasPrefix(p, "~/") || drive(p) || strings.HasPrefix(p, `\\`)
}

func (n *node) Join(dir, name string) string {
	if dir == "" {
		return name
	}
	return strings.TrimRight(dir, `/\`) + "/" + name
}

func (n *node) Roots() []string      { return n.roots }
func (n *node) Page(p string) string { return p }

// Dir is p's parent as the other writes it, "" at a root (/, a drive's, ~).
func (n *node) Dir(p string) string {
	t := strings.TrimRight(p, `/\`)
	i := strings.LastIndexAny(t, `/\`)
	switch {
	case i < 0 || t == "" || len(t) == 2 && drive(t):
		return ""
	case i == 0:
		return p[:1]
	case i == 2 && drive(t):
		return t[:3]
	}
	return t[:i]
}

func (n *node) Browser(scope ...string) Folder {
	return &node{app: n.app, f: n.f, roots: n.roots, scope: scope, ro: true}
}

func (n *node) Within(scope ...string) Folder {
	return &node{app: n.app, f: n.f, roots: n.roots, scope: scope, ro: n.ro}
}

func (n *node) WriteMax() int64 { return 0 }

func (n *node) Write(ctx context.Context, path string, r io.Reader, size int64) error {
	fw, ok := n.writer()
	if !ok {
		return errFarReadOnly
	}
	return farErr(fw.FolderWrite(ctx, path, r, size))
}

func (n *node) Mkdir(ctx context.Context, path string) error {
	fw, ok := n.writer()
	if !ok {
		return errFarReadOnly
	}
	return farErr(fw.FolderMkdir(ctx, path))
}

// in: path is within the scope asked here (none: what the other allows).
func (n *node) in(path string) error {
	if len(n.scope) == 0 {
		return nil
	}
	for _, s := range n.scope {
		if pathsafe.Within(path, s) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s", pathsafe.ErrOutside, path)
}

// farErr is err as this one's are: nothing there is fs.ErrNotExist.
func farErr(err error) error {
	if errors.Is(err, files.ErrNoRef) && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	return err
}

func (n *node) Stat(ctx context.Context, path string) (api.DirEntry, error) {
	if err := n.in(path); err != nil {
		return api.DirEntry{}, err
	}
	e, err := n.f.FolderStat(ctx, path)
	return e, farErr(err)
}

func (n *node) List(ctx context.Context, path string) (api.DirListing, error) {
	if err := n.in(path); err != nil {
		return api.DirListing{}, err
	}
	l, err := n.f.FolderList(ctx, path)
	if err != nil {
		return api.DirListing{}, farErr(err)
	}
	if l.Entries == nil {
		l.Entries = []api.DirEntry{}
	}
	_, w := n.writer()
	l.ReadOnly = !w
	return l, nil
}

func (n *node) Open(ctx context.Context, path string) (File, error) {
	st, err := n.Stat(ctx, path)
	if err != nil {
		return nil, err
	}
	if st.Type != "file" || st.Size < 0 {
		return nil, files.ErrNotFile
	}
	at := farReader{ctx: ctx, n: n, path: path}
	return &farFile{SectionReader: io.NewSectionReader(at, 0, st.Size), info: remoteInfo{st.Name, st.Size, time.UnixMilli(st.Mtime)}}, nil
}

// farReader reads a file there at any offset, in farPiece calls.
type farReader struct {
	ctx  context.Context
	n    *node
	path string
}

func (f farReader) ReadAt(dst []byte, offset int64) (int, error) {
	total := 0
	for total < len(dst) {
		want := min(len(dst)-total, farPiece)
		b, err := f.n.f.FolderRead(f.ctx, f.path, offset+int64(total), int64(want))
		if err != nil {
			return total, farErr(err)
		}
		n := copy(dst[total:total+want], b)
		total += n
		if n < want {
			return total, io.EOF
		}
	}
	return total, nil
}

type farFile struct {
	*io.SectionReader
	info remoteInfo
}

func (f *farFile) Close() error               { return nil }
func (f *farFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *farFile) Pieces() int                { return farPiece }

// drive: p begins with a Windows drive (C:, C:\x, C:/x).
func drive(p string) bool {
	return len(p) >= 2 && p[1] == ':' && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') && (len(p) == 2 || p[2] == '/' || p[2] == '\\')
}
