package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/office"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

const (
	documentText   = 50_000 // bytes of text a call
	documentImages = 8      // pictures a call, of an Office file
	pdfPages       = 10     // pages a call
	pdfFirst       = 5
	maxPDF         = 256 << 20
)

// readDocument is the read_document tool: an Office file through internal/office, a PDF through
// this computer's poppler.
func readDocument(ctx context.Context, req passthrough.Request, exchange func(passthrough.FileRequest) (passthrough.FileReply, error)) (passthrough.Result, error) {
	var out passthrough.Result
	pdf := strings.EqualFold(filepath.Ext(req.Path), ".pdf")
	if !pdf && !office.Is(req.Path) {
		return out, errors.New("expected a .docx, .xlsx, .pptx or .pdf file")
	}
	p := req.Path
	if passthrough.IsVirtual(p) {
		if _, err := passthrough.Place(p); err != nil {
			return out, err
		}
		got, err := exchange(passthrough.FileRequest{Path: p})
		if err != nil {
			return out, err
		}
		if got.Missing {
			return out, fmt.Errorf("%s: file not found", p)
		}
		if !pdf {
			return officeResult(got.Data, req)
		}
		dir, err := os.MkdirTemp("", "ir-document-")
		if err != nil {
			return out, err
		}
		defer os.RemoveAll(dir)
		p = filepath.Join(dir, "document.pdf")
		if err := os.WriteFile(p, got.Data, 0o600); err != nil {
			return out, err
		}
		return pdfResult(ctx, p, req.Pages)
	}
	p, err := filepath.Abs(p)
	if err != nil {
		return out, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return out, err
	}
	most := int64(office.MaxFile)
	if pdf {
		most = maxPDF
	}
	if !st.Mode().IsRegular() || st.Size() > most {
		return out, fmt.Errorf("expected a regular file of at most %d MB", most>>20)
	}
	if pdf {
		return pdfResult(ctx, p, req.Pages)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return out, err
	}
	return officeResult(data, req)
}

func officeResult(data []byte, req passthrough.Request) (passthrough.Result, error) {
	if req.Offset < 0 || req.Limit < 0 {
		return passthrough.Result{}, errors.New("offset is 1-based; limit cannot be negative")
	}
	d, err := office.Read(bytes.NewReader(data), int64(len(data)), files.FitImage)
	if err != nil {
		return passthrough.Result{}, err
	}
	lines := documentLines(d)
	from := min(max(req.Offset-1, 0), len(lines))
	var text strings.Builder
	var images []passthrough.Block
	to := from
	for ; to < len(lines) && (req.Limit == 0 || to-from < req.Limit); to++ {
		l := lines[to]
		if to > from && text.Len()+len(l.text) > documentText {
			break
		}
		if l.image != "" {
			if len(images) == documentImages {
				break
			}
			mime, b64, _ := strings.Cut(strings.TrimPrefix(l.image, "data:"), ";base64,")
			images = append(images, passthrough.Block{Type: "image", MIME: mime, Data: b64})
			l.text = fmt.Sprintf("[picture %d]", len(images))
		}
		if len(l.text) > documentText {
			l.text = strings.ToValidUTF8(l.text[:documentText], "") + " [line cut]"
		}
		text.WriteString(l.text + "\n")
	}
	if from > 0 || to < len(lines) {
		fmt.Fprintf(&text, "\n[lines %d-%d of %d", from+1, to, len(lines))
		if to < len(lines) {
			fmt.Fprintf(&text, "; continue with offset %d", to+1)
		}
		text.WriteString("]\n")
	}
	if d.Cut || slices.ContainsFunc(d.Sheets, func(s api.DocSheet) bool { return s.Cut }) {
		text.WriteString("\n[the file has more rows, columns or pictures than this tool reads]\n")
	}
	return passthrough.Result{Content: append([]passthrough.Block{passthrough.TextBlock(text.String())}, images...)}, nil
}

type documentLine struct{ text, image string }

// marked is a character escaped for Markdown, which an agent reads as it is.
var marked = regexp.MustCompile("\\\\([\\\\`*_\\[\\]<>~|$#+\\-=.)])")

func documentLines(d api.Document) []documentLine {
	var out []documentLine
	text := func(s string) {
		for l := range strings.SplitSeq(marked.ReplaceAllString(s, "$1"), "\n") {
			out = append(out, documentLine{text: l})
		}
	}
	parts := func(ps []api.DocPart) {
		for _, p := range ps {
			if p.Image != "" {
				out = append(out, documentLine{image: p.Image})
			} else {
				text(p.Text)
			}
		}
	}
	parts(d.Parts)
	flat := strings.NewReplacer("\t", " ", "\r", "", "\n", " ")
	for _, s := range d.Sheets {
		out = append(out, documentLine{text: "=== sheet: " + s.Name + " (tab-separated) ==="})
		for _, r := range s.Rows {
			cells := make([]string, len(r))
			for i, c := range r {
				cells[i] = flat.Replace(c)
			}
			out = append(out, documentLine{text: strings.Join(cells, "\t")})
		}
	}
	for i, s := range d.Slides {
		out = append(out, documentLine{text: fmt.Sprintf("=== slide %d ===", i+1)})
		parts(s.Parts)
		if s.Notes != "" {
			text("Notes: " + s.Notes)
		}
	}
	return out
}

var pdfCount = regexp.MustCompile(`(?m)^Pages:\s+(\d+)`)

func pdfResult(ctx context.Context, p, pages string) (passthrough.Result, error) {
	var out passthrough.Result
	for _, tool := range []string{"pdfinfo", "pdftotext", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			return out, fmt.Errorf("reading a PDF needs poppler on this computer (%s is not installed)", tool)
		}
	}
	info, err := poppler(ctx, "pdfinfo", p)
	if err != nil {
		return out, err
	}
	m := pdfCount.FindSubmatch(info)
	if m == nil {
		return out, errors.New("pdfinfo gave no page count")
	}
	count, _ := strconv.Atoi(string(m[1]))
	from, to, err := pageRange(pages, count)
	if err != nil {
		return out, err
	}
	dir, err := os.MkdirTemp("", "ir-document-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(dir)
	f, l := strconv.Itoa(from), strconv.Itoa(to)
	words, err := poppler(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "-f", f, "-l", l, p, "-")
	if err != nil {
		return out, err
	}
	if _, err := poppler(ctx, "pdftoppm", "-jpeg", "-scale-to", "1568", "-f", f, "-l", l, p, filepath.Join(dir, "page")); err != nil {
		return out, err
	}
	shots, err := filepath.Glob(filepath.Join(dir, "page*.jpg"))
	if err != nil {
		return out, err
	}
	slices.Sort(shots) // numbered with as many digits each
	text := fmt.Sprintf("[pages %d-%d of %d; an image of each follows]\n", from, to, count)
	for i, w := range strings.Split(strings.TrimSuffix(string(words), "\f"), "\f") {
		text += fmt.Sprintf("=== page %d ===\n%s\n", from+i, strings.TrimSpace(w))
	}
	if len(text) > documentText {
		text = strings.ToValidUTF8(text[:documentText], "") + "\n[text cut; ask for fewer pages]"
	}
	out.Content = []passthrough.Block{passthrough.TextBlock(text)}
	for _, s := range shots {
		b, err := os.ReadFile(s)
		if err != nil {
			return out, err
		}
		out.Content = append(out.Content, passthrough.Block{Type: "image", MIME: "image/jpeg", Data: base64.StdEncoding.EncodeToString(b)})
	}
	return out, nil
}

func poppler(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return b, nil
}

// pageRange reads "3" or "6-10" within count pages; "" is the first few.
func pageRange(s string, count int) (from, to int, err error) {
	if s == "" {
		return 1, min(pdfFirst, count), nil
	}
	a, b, ranged := strings.Cut(s, "-")
	from, err = strconv.Atoi(strings.TrimSpace(a))
	to = from
	if err == nil && ranged {
		to, err = strconv.Atoi(strings.TrimSpace(b))
	}
	if err != nil || from < 1 || to < from {
		return 0, 0, fmt.Errorf("pages %q: expected one page or a range such as 6-10", s)
	}
	if from > count {
		return 0, 0, fmt.Errorf("the PDF has %d pages", count)
	}
	return from, min(to, count, from+pdfPages-1), nil
}
