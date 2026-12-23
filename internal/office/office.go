// Package office reads what an Office Open XML file (.docx, .xlsx, .pptx) says: its words, tables
// and pictures, not its layout. The older binary formats are not read.
package office

import (
	"archive/zip"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
)

const (
	MaxFile = 64 << 20 // the largest file read
	MaxRows = 5000     // of one sheet

	maxPart     = 64 << 20 // one part of the file, unpacked
	maxUnpacked = 256 << 20
	maxDepth    = 200 // elements within elements
	maxNodes    = 2_000_000
	maxCols     = 256
	maxCells    = 300_000
	maxPictures = 100
	maxPicBytes = 16 << 20 // every picture together
)

var (
	// ErrFormat: not a file this package reads (another format, broken, or under a password).
	ErrFormat = fault.New(fault.NotDocument, "not a readable .docx, .xlsx or .pptx file")
	errLarge  = fault.New(fault.TooLarge, "office file unpacks too large")
)

// Fit makes a picture's bytes fit to show and to give an agent; false: not a picture it reads.
type Fit func(data []byte) (mime string, out []byte, ok bool)

// Is reports whether name is a file Read takes.
func Is(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".docx", ".docm", ".dotx", ".dotm", ".xlsx", ".xlsm", ".xltx", ".xltm", ".pptx", ".pptm", ".ppsx", ".ppsm", ".potx", ".potm":
		return true
	}
	return false
}

// Read reads the file src of size bytes.
func Read(src io.ReaderAt, size int64, fit Fit) (api.Document, error) {
	if size > MaxFile {
		return api.Document{}, errLarge
	}
	z, err := zip.NewReader(src, size)
	if err != nil {
		return api.Document{}, ErrFormat
	}
	f := &file{parts: map[string]*zip.File{}, left: maxUnpacked, fit: fit, seen: map[string]string{}}
	for _, p := range z.File {
		f.parts[strings.TrimPrefix(p.Name, "/")] = p
	}
	main := ""
	for _, r := range f.rels("") {
		if strings.HasSuffix(r.kind, "/officeDocument") {
			main = r.target
		}
	}
	var d api.Document
	switch {
	case strings.HasPrefix(main, "word/"):
		d, err = f.word(main)
	case strings.HasPrefix(main, "xl/"):
		d, err = f.excel(main)
	case strings.HasPrefix(main, "ppt/"):
		d, err = f.slides(main)
	default:
		return d, ErrFormat
	}
	d.Cut = d.Cut || f.cut
	return d, err
}

type file struct {
	parts map[string]*zip.File
	left  int64 // bytes that may still be unpacked
	fit   Fit
	seen  map[string]string // pictures read, by part: their data: URL, "" for none
	pics  int
	bytes int
	cut   bool
}

// open reads part name, counted against what the whole file may unpack to.
func (f *file) open(name string) (io.ReadCloser, error) {
	p := f.parts[name]
	if p == nil {
		return nil, ErrFormat
	}
	r, err := p.Open()
	if err != nil {
		return nil, ErrFormat
	}
	return &counted{ReadCloser: r, f: f, left: maxPart}, nil
}

type counted struct {
	io.ReadCloser
	f    *file
	left int64
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.ReadCloser.Read(b)
	c.left -= int64(n)
	c.f.left -= int64(n)
	if c.left < 0 || c.f.left < 0 {
		return 0, errLarge
	}
	return n, err
}

// node is one XML element. Names are local ones: the strict and the transitional format differ
// only in their namespaces.
type node struct {
	name string
	attr []xml.Attr
	kids []*node
	text string
}

func (f *file) tree(name string) (*node, error) {
	r, err := f.open(name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	root := &node{}
	stack := []*node{root}
	count := 0
	for {
		t, err := d.Token()
		if err == io.EOF {
			return root, nil
		}
		if err != nil {
			if errors.Is(err, errLarge) {
				return nil, errLarge
			}
			return nil, ErrFormat
		}
		top := stack[len(stack)-1]
		switch t := t.(type) {
		case xml.StartElement:
			if count++; count > maxNodes || len(stack) > maxDepth {
				return nil, errLarge
			}
			n := &node{name: t.Name.Local, attr: t.Attr}
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.text += string(t)
		}
	}
}

// at follows names down from n, the first of each; nil when one is not there.
func (n *node) at(names ...string) *node {
	for _, name := range names {
		if n == nil {
			return nil
		}
		var next *node
		for _, k := range n.kids {
			if k.name == name {
				next = k
				break
			}
		}
		n = next
	}
	return n
}

// all are the elements called name anywhere within n, not within one another.
func (n *node) all(name string) []*node {
	if n == nil {
		return nil
	}
	var out []*node
	for _, k := range n.kids {
		if k.name == name {
			out = append(out, k)
		} else {
			out = append(out, k.all(name)...)
		}
	}
	return out
}

func (n *node) get(name string) string {
	if n != nil {
		for _, a := range n.attr {
			if a.Name.Local == name && !relSpace(a.Name.Space) {
				return a.Value
			}
		}
	}
	return ""
}

// rel is n's attribute name that names a relationship (r:id, r:embed).
func (n *node) rel(name string) string {
	if n != nil {
		for _, a := range n.attr {
			if a.Name.Local == name && relSpace(a.Name.Space) {
				return a.Value
			}
		}
	}
	return ""
}

func relSpace(s string) bool { return s == "r" || strings.HasSuffix(s, "/relationships") }

// on reads a switch (<w:b/>, <w:b w:val="0"/>).
func (n *node) on() bool {
	if n == nil {
		return false
	}
	switch n.get("val") {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

type relation struct{ kind, target string }

// rels are the relationships of part name ("" the file's own), by ID; a target within the file is
// its part's name.
func (f *file) rels(name string) map[string]relation {
	dir, base := path.Split(name)
	out := map[string]relation{}
	t, err := f.tree(dir + "_rels/" + base + ".rels")
	if err != nil {
		return out
	}
	for _, r := range t.all("Relationship") {
		to := r.get("Target")
		if r.get("TargetMode") != "External" {
			if !strings.HasPrefix(to, "/") {
				to = "/" + dir + to
			}
			to = strings.TrimPrefix(path.Clean(to), "/")
		}
		out[r.get("Id")] = relation{r.get("Type"), to}
	}
	return out
}

// related is the part of relationship kind (its last word) among rels; "" none.
func related(rels map[string]relation, kind string) string {
	for _, r := range rels {
		if strings.HasSuffix(r.kind, "/"+kind) {
			return r.target
		}
	}
	return ""
}

// picture is the picture in part name as a data: URL; "" when it is none that shows.
func (f *file) picture(name string) string {
	if url, ok := f.seen[name]; ok {
		return url
	}
	if f.parts[name] == nil || f.fit == nil {
		return ""
	}
	if f.pics >= maxPictures || f.bytes >= maxPicBytes {
		f.cut = true
		return ""
	}
	f.seen[name] = ""
	r, err := f.open(name)
	if err != nil {
		return ""
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		return ""
	}
	mime, out, ok := f.fit(data)
	if !ok {
		return ""
	}
	f.pics++
	f.bytes += len(out)
	url := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(out)
	f.seen[name] = url
	return url
}

// parts puts blocks of Markdown and pictures together in order.
type parts struct {
	out  []api.DocPart
	text strings.Builder
	list bool // the last block is a list item
}

func (p *parts) add(block string, item bool) {
	if strings.TrimSpace(block) == "" {
		return
	}
	if p.text.Len() > 0 {
		p.text.WriteString("\n")
		if !item || !p.list {
			p.text.WriteString("\n")
		}
	}
	p.text.WriteString(block)
	p.list = item
}

func (p *parts) image(url string) {
	if url == "" {
		return
	}
	p.flush()
	p.out = append(p.out, api.DocPart{Image: url})
}

func (p *parts) flush() {
	if p.text.Len() > 0 {
		p.out = append(p.out, api.DocPart{Text: p.text.String()})
		p.text.Reset()
	}
	p.list = false
}

var marks = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`, "~", `\~`, "|", `\|`, "$", `\$`)

func escape(s string) string { return marks.Replace(s) }

// line is a paragraph's Markdown (its words escaped already), its start kept from being a mark.
func line(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if strings.ContainsRune("#+-=", rune(s[0])) {
		return `\` + s
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i < len(s) && (s[i] == '.' || s[i] == ')') {
		return s[:i] + `\` + s[i:]
	}
	return s
}

// table is rows (cells escaped already) as a Markdown table.
func table(rows [][]string) string {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	var b strings.Builder
	for i, r := range rows {
		b.WriteString("|")
		for c := range cols {
			v := ""
			if c < len(r) {
				v = strings.Join(strings.Fields(r[c]), " ")
			}
			b.WriteString(" " + v + " |")
		}
		b.WriteString("\n")
		if i == 0 {
			b.WriteString(strings.Repeat("| --- ", cols) + "|\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
