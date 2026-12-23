package cli

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func TestReadDocumentPagesText(t *testing.T) {
	const at = "/@ir/host@far/tmp/t.docx"
	far := func(r passthrough.FileRequest) (passthrough.FileReply, error) {
		b, err := os.ReadFile("../office/testdata/t.docx")
		return passthrough.FileReply{Data: b}, err
	}
	got, err := readDocument(context.Background(), passthrough.Request{Path: at}, far)
	if err != nil {
		t.Fatal(err)
	}
	text := *got.Content[0].Text
	if !strings.Contains(text, "# 季度报告 *Q3*") || !strings.Contains(text, "[picture 1]\n| 项目 | A|B |") || len(got.Content) != 2 || got.Content[1].Type != "image" {
		t.Fatalf("whole: %d blocks: %s", len(got.Content), text)
	}
	got, err = readDocument(context.Background(), passthrough.Request{Path: at, Offset: 3, Limit: 1}, far)
	if err != nil {
		t.Fatal(err)
	}
	if text := *got.Content[0].Text; !strings.HasPrefix(text, "# 一、概况\n") || !strings.Contains(text, "continue with offset 4]") || len(got.Content) != 1 {
		t.Fatalf("part: %s", text)
	}
}

func TestPageRange(t *testing.T) {
	for _, c := range []struct {
		s        string
		from, to int
		bad      bool
	}{{"", 1, 5, false}, {"3", 3, 3, false}, {"6-40", 6, 15, false}, {"18-40", 18, 20, false}, {"21", 0, 0, true}, {"5-2", 0, 0, true}, {"x", 0, 0, true}} {
		from, to, err := pageRange(c.s, 20)
		if from != c.from || to != c.to || (err != nil) != c.bad {
			t.Errorf("%q: %d-%d %v", c.s, from, to, err)
		}
	}
}

func TestReadPDFWithoutPoppler(t *testing.T) {
	if _, err := exec.LookPath("pdfinfo"); err == nil {
		t.Setenv("PATH", t.TempDir())
	}
	p := t.TempDir() + "/a.pdf"
	if err := os.WriteFile(p, []byte("%PDF-1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readDocument(context.Background(), passthrough.Request{Path: p}, nil); err == nil || !strings.Contains(err.Error(), "needs poppler") {
		t.Fatalf("got %v", err)
	}
}
