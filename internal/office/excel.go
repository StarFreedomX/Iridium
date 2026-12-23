package office

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

type excel struct {
	*file
	shared []string
	looks  []look // by cell style
	d1904  bool
	cells  int
}

// look is how a number format shows a number, as far as it changes what is read.
type look int

const (
	plain look = iota
	percent
	date
	elapsed // [h]:mm, past a day
)

func (f *file) excel(main string) (api.Document, error) {
	d := api.Document{Kind: api.DocumentKindSheets}
	t, err := f.tree(main)
	if err != nil {
		return d, err
	}
	x := &excel{file: f}
	rels := f.rels(main)
	if v := t.at("workbook", "workbookPr").get("date1904"); v == "1" || v == "true" {
		x.d1904 = true
	}
	if name := related(rels, "sharedStrings"); name != "" {
		s, err := f.tree(name)
		if err != nil {
			return d, err
		}
		for _, si := range s.at("sst").all("si") {
			x.shared = append(x.shared, rich(si))
		}
	}
	x.readLooks(related(rels, "styles"))
	for _, s := range t.at("workbook", "sheets").all("sheet") {
		r := rels[s.rel("id")]
		if !strings.HasSuffix(r.kind, "/worksheet") {
			continue // a chart alone
		}
		sheet, err := x.sheet(r.target)
		if err != nil {
			return d, err
		}
		sheet.Name = s.get("name")
		d.Sheets = append(d.Sheets, sheet)
	}
	return d, nil
}

// rich is a string's words, whole or in runs, without its reading aids (rPh).
func rich(n *node) string {
	out := n.at("t").words()
	for _, r := range n.kids {
		if r.name == "r" {
			out += r.at("t").words()
		}
	}
	return out
}

func (x *excel) readLooks(name string) {
	t, err := x.tree(name)
	if err != nil {
		return
	}
	codes := map[string]string{}
	for _, n := range t.at("styleSheet", "numFmts").all("numFmt") {
		codes[n.get("numFmtId")] = n.get("formatCode")
	}
	for _, xf := range t.at("styleSheet", "cellXfs").all("xf") {
		id := xf.get("numFmtId")
		x.looks = append(x.looks, lookOf(id, codes[id]))
	}
}

func lookOf(id, code string) look {
	if code == "" {
		n, _ := strconv.Atoi(id)
		switch {
		case n == 9 || n == 10:
			return percent
		case n == 46:
			return elapsed
		case n >= 14 && n <= 22, n >= 27 && n <= 36, n == 45, n == 47, n >= 50 && n <= 58:
			return date
		}
		return plain
	}
	// The first section is a positive number's; words in quotes and [colours] are not the format.
	var bare strings.Builder
	for i := 0; i < len(code) && code[i] != ';'; i++ {
		switch code[i] {
		case '\\', '_', '*':
			i++
		case '"':
			for i++; i < len(code) && code[i] != '"'; i++ {
			}
		case '[':
			from := i
			for i < len(code) && code[i] != ']' {
				i++
			}
			if in := strings.ToLower(code[from+1 : min(i, len(code))]); in != "" && strings.Trim(in, "h") == "" || in != "" && strings.Trim(in, "m") == "" || in != "" && strings.Trim(in, "s") == "" {
				return elapsed
			}
		default:
			bare.WriteByte(code[i])
		}
	}
	s := strings.ToLower(bare.String())
	switch {
	case strings.Contains(s, "general"):
		return plain
	case strings.Contains(s, "%"):
		return percent
	case strings.ContainsAny(s, "ymdhs"):
		return date
	}
	return plain
}

func (x *excel) sheet(name string) (api.DocSheet, error) {
	out := api.DocSheet{Rows: [][]string{}}
	r, err := x.open(name)
	if err != nil {
		return out, err
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	at, col := 0, 0 // the row and cell being read, from 1
	var row []string
	var kind, style string
	var text, formula strings.Builder
	keep, inFormula, phonetic := false, false, 0
	for {
		t, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			if errors.Is(err, errLarge) {
				return out, errLarge
			}
			return out, ErrFormat
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				at++
				if n, err := strconv.Atoi(attr(t, "r")); err == nil && n > 0 {
					at = n
				}
				row, col = nil, 0
			case "c":
				col++
				if n := column(attr(t, "r")); n > 0 {
					col = n
				}
				kind, style = attr(t, "t"), attr(t, "s")
				text.Reset()
				formula.Reset()
			case "f":
				inFormula = true
			case "v", "t":
				keep = phonetic == 0
			case "rPh":
				phonetic++
			}
		case xml.CharData:
			if keep {
				text.Write(t)
			} else if inFormula {
				formula.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "t":
				keep = false
			case "f":
				inFormula = false
			case "rPh":
				phonetic--
			case "c":
				v := x.shown(text.String(), kind, style)
				if v == "" && formula.Len() > 0 {
					v = "=" + formula.String() // written by a program that worked nothing out
				}
				if v == "" {
					break
				}
				if col > maxCols || x.cells >= maxCells {
					out.Cut = true
					break
				}
				for len(row) < col-1 {
					row = append(row, "")
				}
				if len(row) < col {
					row = append(row, v)
					x.cells++
				}
			case "row":
				if len(row) == 0 {
					break
				}
				if at > MaxRows || x.cells >= maxCells {
					out.Cut = true
					return out, nil
				}
				for len(out.Rows) < at-1 {
					out.Rows = append(out.Rows, []string{})
				}
				if len(out.Rows) < at {
					out.Rows = append(out.Rows, row)
				}
			case "sheetData":
				return out, nil
			}
		}
	}
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name && a.Name.Space == "" {
			return a.Value
		}
	}
	return ""
}

// column is the column of a cell's name (B7: 2); 0 none.
func column(ref string) int {
	n := 0
	for i := 0; i < len(ref) && i < 3 && ref[i] >= 'A' && ref[i] <= 'Z'; i++ {
		n = n*26 + int(ref[i]-'A') + 1
	}
	return n
}

// shown is a cell's value as its sheet shows it: a date as one, a percentage as one.
func (x *excel) shown(v, kind, style string) string {
	switch kind {
	case "s":
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(x.shared) {
			return x.shared[i]
		}
		return ""
	case "b":
		if v == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "", "n":
	default:
		return v
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
		return v
	}
	l := plain
	if i, err := strconv.Atoi(style); err == nil && i >= 0 && i < len(x.looks) {
		l = x.looks[i]
	}
	switch {
	case l == percent:
		return digits(n*100) + "%"
	case l == elapsed && n >= 0 && n < 1e6:
		s := int64(math.Round(n * 86400))
		return strconv.FormatInt(s/3600, 10) + time.Unix(s%3600, 0).UTC().Format(":04:05")
	case l == date && n >= 0 && n < 2958466:
		return x.date(n)
	}
	return digits(n)
}

func (x *excel) date(n float64) string {
	day, part := math.Modf(n)
	s := int64(math.Round(part * 86400))
	clock := time.Unix(s, 0).UTC()
	hm := "15:04"
	if s%60 != 0 {
		hm = "15:04:05"
	}
	if day == 0 && !x.d1904 {
		return clock.Format(hm)
	}
	from := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	switch {
	case x.d1904:
		from = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	case day < 60:
		// Excel has a 29 February 1900 there never was.
		from = from.AddDate(0, 0, 1)
	}
	at := from.AddDate(0, 0, int(day)).Add(time.Duration(s) * time.Second)
	if s == 0 {
		return at.Format("2006-01-02")
	}
	return at.Format("2006-01-02 " + hm)
}

// digits is n at the 15 digits Excel keeps.
func digits(n float64) string {
	n, _ = strconv.ParseFloat(strconv.FormatFloat(n, 'g', 15, 64), 64)
	if a := math.Abs(n); a != 0 && (a < 1e-6 || a >= 1e21) {
		return strconv.FormatFloat(n, 'g', -1, 64)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}
