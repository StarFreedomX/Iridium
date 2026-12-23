package office

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func fit(b []byte) (string, []byte, bool) { return "image/png", []byte("x"), true }

const pic = "data:image/png;base64,eA=="

// The files are python-docx's, openpyxl's and python-pptx's.
func readFile(t *testing.T, name string) api.Document {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Read(bytes.NewReader(b), int64(len(b)), fit)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRead(t *testing.T) {
	if got, want := readFile(t, "t.docx"), (api.Document{Kind: api.DocumentKindText, Parts: []api.DocPart{
		{Text: "# 季度报告 \\*Q3\\*\n\n# 一、概况\n\n本季度收入 **增长 12%**，成本\\_下降\\_。\n\n- 甲\n- 乙\n1. 先做\n2. 后做"},
		{Image: pic},
		{Text: "| 项目 | A\\|B | 数量 |\n| --- | --- | --- |\n| 合并 |  | 7 |\n\n1\\. 手写编号"},
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("docx: %+v", got)
	}
	if got, want := readFile(t, "t.xlsx"), (api.Document{Kind: api.DocumentKindSheets, Sheets: []api.DocSheet{
		{Name: "销售", Rows: [][]string{
			{"日期", "金额", "占比", "时刻", "文本号"},
			{"2026-12-22", "0.3", "15.6%", "2026-12-22 09:30", "00123"},
			{}, {}, {"", "", "", "", "", "", "远处"}, {"", "=SUM(B2:B2)"},
		}},
		{Name: "空表", Rows: [][]string{}},
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("xlsx: %+v", got)
	}
	if got, want := readFile(t, "t.pptx"), (api.Document{Kind: api.DocumentKindSlides, Slides: []api.DocSlide{
		{Parts: []api.DocPart{{Text: "## 路线图\n\n- 第一点\n    - 子项"}}, Notes: "讲慢一点"},
		{Parts: []api.DocPart{{Text: "## 图与表"}, {Image: pic}, {Text: "| 头 |  |\n| --- | --- |\n|  | 值 |"}}},
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("pptx: %+v", got)
	}
}

func docx(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	parts["_rels/.rels"] = `<Relationships><Relationship Id="r" Type="x/officeDocument" Target="word/document.xml"/></Relationships>`
	for name, s := range parts {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Numbers Word works out itself, a text box given twice, and words struck out by a tracked change.
func TestWordNumbersBoxesChanges(t *testing.T) {
	p := func(lvl, text string) string {
		return `<p><pPr><numPr><ilvl val="` + lvl + `"/><numId val="1"/></numPr></pPr><r><t>` + text + `</t></r></p>`
	}
	box := func(s string) string { return `<txbxContent><p><r><t>` + s + `</t></r></p></txbxContent>` }
	b := docx(t, map[string]string{
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="n" Type="x/numbering" Target="numbering.xml"/></Relationships>`,
		"word/numbering.xml": `<numbering><abstractNum abstractNumId="0"><lvl ilvl="0"><start val="1"/><numFmt val="chineseCounting"/><lvlText val="第%1章"/></lvl>` +
			`<lvl ilvl="1"><start val="1"/><numFmt val="decimal"/><lvlText val="%2)"/></lvl></abstractNum><num numId="1"><abstractNumId val="0"/></num></numbering>`,
		"word/document.xml": `<document><body>` + p("0", "甲") + p("1", "a") + p("1", "b") + p("0", "乙") + p("1", "c") +
			`<p><r><AlternateContent><Choice><drawing>` + box("盒") + `</drawing></Choice><Fallback><pict>` + box("盒") + `</pict></Fallback></AlternateContent></r></p>` +
			`<p><r><t>留</t></r><del><r><delText>删</delText></r></del><moveFrom><r><t>移走</t></r></moveFrom><ins><r><t>加</t></r></ins></p></body></document>`,
	})
	d, err := Read(bytes.NewReader(b), int64(len(b)), fit)
	if err != nil {
		t.Fatal(err)
	}
	want := "第一章 甲\n\n1\\) a\n\n2\\) b\n\n第二章 乙\n\n1\\) c\n\n盒\n\n留加"
	if len(d.Parts) != 1 || d.Parts[0].Text != want {
		t.Errorf("got %+v", d.Parts)
	}
}

// A file made to exhaust memory or the stack is refused.
func TestHostile(t *testing.T) {
	read := func(b []byte) error {
		_, err := Read(bytes.NewReader(b), int64(len(b)), fit)
		return err
	}
	if err := read(docx(t, map[string]string{"word/document.xml": strings.Repeat("<p>", 100_000)})); !errors.Is(err, errLarge) {
		t.Errorf("deep: %v", err)
	}
	if err := read(docx(t, map[string]string{"word/document.xml": "<document>" + strings.Repeat(" ", maxPart) + "</document>"})); !errors.Is(err, errLarge) {
		t.Errorf("bomb: %v", err)
	}
	if err := read([]byte("\xd0\xcf\x11\xe0 an old .doc")); !errors.Is(err, ErrFormat) {
		t.Errorf("old: %v", err)
	}
}

func TestLooks(t *testing.T) {
	x := &excel{looks: []look{lookOf("0", `yyyy"年"m"月"`), lookOf("0", `[h]:mm`), lookOf("0", `[Red]#,##0 "days"`), lookOf("14", "")}}
	for _, c := range [][3]string{{"46378", "0", "2026-12-22"}, {"1.5", "1", "36:00:00"}, {"1200", "2", "1200"}, {"59", "3", "1900-02-28"}, {"0.25", "3", "06:00"}} {
		if got := x.shown(c[0], "", c[1]); got != c[2] {
			t.Errorf("%s as %s: %s, want %s", c[0], c[1], got, c[2])
		}
	}
}
