package office

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
)

type word struct {
	*file
	rels   map[string]relation
	styles map[string]style
	levels map[string][]level // by numId
	counts map[string][]int   // by numId, the last number of each level
	parts  parts
}

type style struct {
	based   string
	heading int // 1 to 6; 0 none
	num     string
	lvl     int
}

type level struct {
	format, text string
	start        int
}

func (f *file) word(main string) (api.Document, error) {
	d := api.Document{Kind: api.DocumentKindText}
	t, err := f.tree(main)
	if err != nil {
		return d, err
	}
	w := &word{file: f, rels: f.rels(main), styles: map[string]style{}, levels: map[string][]level{}, counts: map[string][]int{}}
	w.readStyles()
	w.readNumbers()
	w.blocks(t.at("document", "body"))
	w.parts.flush()
	d.Parts = w.parts.out
	return d, nil
}

func (w *word) readStyles() {
	t, err := w.tree(related(w.rels, "styles"))
	if err != nil {
		return
	}
	for _, s := range t.all("style") {
		p := s.at("pPr")
		st := style{based: s.at("basedOn").get("val")}
		st.num, st.lvl = numOf(p)
		name := strings.ToLower(s.at("name").get("val"))
		if n, ok := strings.CutPrefix(name, "heading "); ok {
			st.heading, _ = strconv.Atoi(n)
		} else if name == "title" {
			st.heading = 1
		} else {
			st.heading = outline(p)
		}
		st.heading = min(st.heading, 6)
		w.styles[s.get("styleId")] = st
	}
}

func numOf(p *node) (string, int) {
	n := p.at("numPr")
	lvl, _ := strconv.Atoi(n.at("ilvl").get("val"))
	return n.at("numId").get("val"), min(max(lvl, 0), 8)
}

func outline(p *node) int {
	if v, err := strconv.Atoi(p.at("outlineLvl").get("val")); err == nil && v >= 0 && v < 9 {
		return v + 1
	}
	return 0
}

// styled is what style id gives, what it is based on filling in the rest.
func (w *word) styled(id string) (heading int, num string, lvl int) {
	for range 20 {
		s, ok := w.styles[id]
		if !ok {
			break
		}
		heading = cmp.Or(heading, s.heading)
		if num == "" {
			num = s.num
			lvl = max(lvl, s.lvl)
		}
		id = s.based
	}
	return
}

func (w *word) readNumbers() {
	t, err := w.tree(related(w.rels, "numbering"))
	if err != nil {
		return
	}
	read := func(n *node, to []level) {
		for _, l := range n.all("lvl") {
			i, err := strconv.Atoi(l.get("ilvl"))
			if err != nil || i < 0 || i > 8 {
				continue
			}
			start, err := strconv.Atoi(l.at("start").get("val"))
			if err != nil {
				start = 1
			}
			to[i] = level{l.at("numFmt").get("val"), l.at("lvlText").get("val"), start}
		}
	}
	abstract := map[string][]level{}
	for _, a := range t.all("abstractNum") {
		ls := make([]level, 9)
		read(a, ls)
		abstract[a.get("abstractNumId")] = ls
	}
	for _, n := range t.all("num") {
		ls := make([]level, 9)
		copy(ls, abstract[n.at("abstractNumId").get("val")])
		read(n, ls)
		w.levels[n.get("numId")] = ls
	}
}

// label counts the next paragraph of list num at lvl: its number as shown; "•" for a bullet.
func (w *word) label(num string, lvl int) string {
	ls := w.levels[num]
	if ls == nil {
		return ""
	}
	if ls[lvl].format == "bullet" {
		return "•"
	}
	c := w.counts[num]
	if c == nil {
		c = make([]int, 9)
		for i := range c {
			c[i] = ls[i].start - 1
		}
		w.counts[num] = c
	}
	c[lvl]++
	for i := lvl + 1; i < 9; i++ {
		c[i] = ls[i].start - 1
	}
	out := ls[lvl].text
	for i := range lvl + 1 {
		// A level above not counted yet shows its first number.
		out = strings.ReplaceAll(out, "%"+strconv.Itoa(i+1), number(max(c[i], ls[i].start), ls[i].format))
	}
	return out
}

func number(n int, format string) string {
	switch format {
	case "none":
		return ""
	case "upperLetter", "lowerLetter":
		if n < 1 {
			break
		}
		s := strings.Repeat(string(rune('A'+(n-1)%26)), min((n-1)/26+1, 5))
		if format == "lowerLetter" {
			s = strings.ToLower(s)
		}
		return s
	case "upperRoman", "lowerRoman":
		if n < 1 || n > 3999 {
			break
		}
		s := ""
		for _, r := range []struct {
			n int
			s string
		}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
			for ; n >= r.n; n -= r.n {
				s += r.s
			}
		}
		if format == "lowerRoman" {
			s = strings.ToLower(s)
		}
		return s
	case "chineseCounting", "chineseCountingThousand", "ideographDigital", "japaneseCounting", "taiwaneseCountingThousand":
		if n < 1 || n > 99 {
			break
		}
		d := []string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
		switch {
		case n < 10:
			return d[n]
		case n < 20:
			return "十" + d[n-10]
		}
		return d[n/10] + "十" + d[n%10]
	}
	return strconv.Itoa(n)
}

// blocks adds the paragraphs and tables of n (the body, a text box, a content control).
func (w *word) blocks(n *node) {
	if n == nil {
		return
	}
	for _, k := range n.kids {
		switch k.name {
		case "p":
			w.paragraph(k)
		case "tbl":
			w.table(k)
		case "sdt", "sdtContent", "ins", "moveTo", "customXml", "smartTag":
			w.blocks(k)
		}
	}
}

// inline is what one paragraph holds beside its words.
type inline struct {
	text   strings.Builder
	images []string
	boxes  []*node // text boxes anchored in it

	run        string // words of one look not written yet
	bold, ital bool
}

func (p *inline) add(s string, bold, ital bool) {
	if bold != p.bold || ital != p.ital {
		p.end()
		p.bold, p.ital = bold, ital
	}
	p.run += s
}

func (p *inline) end() {
	words := strings.TrimSpace(p.run)
	mark := ""
	if p.bold {
		mark = "**"
	}
	if p.ital {
		mark += "*"
	}
	if words == "" || mark == "" {
		p.text.WriteString(p.run)
	} else {
		at := strings.Index(p.run, words)
		p.text.WriteString(p.run[:at] + mark + words + mark + p.run[at+len(words):])
	}
	p.run = ""
}

func (w *word) paragraph(n *node) {
	pr := n.at("pPr")
	heading, num, lvl := w.styled(pr.at("pStyle").get("val"))
	if id, l := numOf(pr); id != "" {
		num, lvl = id, l
	}
	if o := outline(pr); o > 0 {
		heading = min(o, 6)
	}
	in := &inline{}
	w.inline(n, in, heading == 0)
	in.end()
	text := strings.TrimSpace(in.text.String())
	if text != "" {
		label := ""
		if num != "" && num != "0" {
			label = w.label(num, lvl)
		}
		switch {
		case heading > 0:
			if label == "•" {
				label = ""
			}
			text = strings.ReplaceAll(text, "\n", " ")
			w.parts.add(strings.Repeat("#", heading)+" "+strings.TrimSpace(escape(label)+" "+text), false)
		case label == "•":
			w.parts.add(item("- ", lvl, text), true)
		case isNumbered(label):
			w.parts.add(item(label+" ", lvl, text), true)
		case label != "":
			w.parts.add(line(escape(label)+" "+text), false)
		default:
			w.parts.add(line(text), false)
		}
	}
	for _, i := range in.images {
		w.parts.image(i)
	}
	for _, b := range in.boxes {
		w.blocks(b)
	}
}

// isNumbered: label is one Markdown lists have ("3.").
func isNumbered(label string) bool {
	n, ok := strings.CutSuffix(label, ".")
	_, err := strconv.Atoi(n)
	return ok && err == nil
}

func item(mark string, lvl int, text string) string {
	pad := strings.Repeat("    ", lvl)
	return pad + mark + strings.ReplaceAll(text, "\n", "\n"+pad+"    ")
}

func (w *word) inline(n *node, p *inline, look bool) {
	for _, k := range n.kids {
		switch k.name {
		case "r":
			rp := k.at("rPr")
			if rp.at("vanish").on() {
				continue
			}
			w.run(k, p, look && rp.at("b").on(), look && rp.at("i").on())
		case "hyperlink":
			to := w.rels[k.rel("id")].target
			if !strings.HasPrefix(to, "http://") && !strings.HasPrefix(to, "https://") && !strings.HasPrefix(to, "mailto:") {
				w.inline(k, p, look)
				continue
			}
			in := &inline{}
			w.inline(k, in, false)
			in.end()
			p.end()
			if s := strings.TrimSpace(in.text.String()); s != "" {
				p.text.WriteString("[" + s + "](<" + strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "").Replace(to) + ">)")
			}
			p.images = append(p.images, in.images...)
		case "oMath", "oMathPara":
			for _, t := range k.all("t") {
				p.add(escape(t.text), false, false)
			}
		case "ins", "moveTo", "smartTag", "sdt", "sdtContent", "customXml", "fldSimple", "dir", "bdo":
			w.inline(k, p, look)
		}
	}
}

func (w *word) run(n *node, p *inline, bold, ital bool) {
	for _, k := range n.kids {
		switch k.name {
		case "t":
			p.add(escape(k.text), bold, ital)
		case "tab":
			p.add(" ", bold, ital)
		case "br", "cr":
			if k.get("type") == "" || k.get("type") == "textWrapping" {
				p.end()
				p.text.WriteString("\n")
			}
		case "noBreakHyphen":
			p.add("-", bold, ital)
		case "AlternateContent":
			// The same drawing twice: for Word now, and for one that does not know it.
			if c := k.at("Choice"); c != nil {
				w.run(c, p, bold, ital)
			} else if c := k.at("Fallback"); c != nil {
				w.run(c, p, bold, ital)
			}
		case "drawing", "pict", "object":
			for _, b := range k.all("blip") {
				p.images = append(p.images, w.picture(w.rels[b.rel("embed")].target))
			}
			for _, b := range k.all("imagedata") {
				p.images = append(p.images, w.picture(w.rels[b.rel("id")].target))
			}
			p.boxes = append(p.boxes, k.all("txbxContent")...)
		}
	}
}

func (w *word) table(n *node) {
	var rows [][]string
	var images []string
	for _, tr := range direct(n, "tr") {
		var row []string
		for _, tc := range direct(tr, "tc") {
			pr := tc.at("tcPr")
			text := ""
			if m := pr.at("vMerge"); m == nil || m.get("val") == "restart" {
				var words []string
				for _, q := range tc.all("p") {
					in := &inline{}
					w.inline(q, in, false)
					in.end()
					words = append(words, in.text.String())
					images = append(images, in.images...)
				}
				text = strings.Join(words, " ")
			}
			row = append(row, text)
			span, _ := strconv.Atoi(pr.at("gridSpan").get("val"))
			for range min(span, maxCols) - 1 {
				row = append(row, "")
			}
		}
		rows = append(rows, row)
	}
	w.parts.add(table(rows), false)
	for _, i := range images {
		w.parts.image(i)
	}
}

// direct are n's own rows or cells, through what may wrap them.
func direct(n *node, name string) []*node {
	var out []*node
	for _, k := range n.kids {
		switch k.name {
		case name:
			out = append(out, k)
		case "sdt", "sdtContent", "ins", "customXml":
			out = append(out, direct(k, name)...)
		}
	}
	return out
}
