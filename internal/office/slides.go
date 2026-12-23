package office

import (
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
)

func (f *file) slides(main string) (api.Document, error) {
	d := api.Document{Kind: api.DocumentKindSlides}
	t, err := f.tree(main)
	if err != nil {
		return d, err
	}
	rels := f.rels(main)
	for _, id := range t.at("presentation", "sldIdLst").all("sldId") {
		name := rels[id.rel("id")].target
		s, err := f.tree(name)
		if err != nil {
			return d, err
		}
		own := f.rels(name)
		p := &parts{}
		f.shapes(s.at("sld", "cSld", "spTree"), own, p)
		p.flush()
		slide := api.DocSlide{Parts: p.out}
		if slide.Parts == nil {
			slide.Parts = []api.DocPart{}
		}
		if notes := related(own, "notesSlide"); notes != "" {
			if n, err := f.tree(notes); err == nil {
				slide.Notes = f.notes(n)
			}
		}
		d.Slides = append(d.Slides, slide)
	}
	return d, nil
}

func (f *file) notes(n *node) string {
	p := &parts{}
	for _, sp := range n.all("sp") {
		if sp.at("nvSpPr", "nvPr", "ph").get("type") == "body" {
			for _, q := range sp.at("txBody").all("p") {
				p.add(line(drawn(q)), false)
			}
		}
	}
	return p.text.String()
}

func (f *file) shapes(n *node, rels map[string]relation, p *parts) {
	if n == nil {
		return
	}
	for _, k := range n.kids {
		switch k.name {
		case "sp":
			f.shape(k, p)
		case "pic":
			p.image(f.picture(rels[k.at("blipFill", "blip").rel("embed")].target))
		case "grpSp":
			f.shapes(k, rels, p)
		case "AlternateContent":
			if c := k.at("Choice"); c != nil {
				f.shapes(c, rels, p)
			}
		case "graphicFrame":
			for _, t := range k.all("tbl") {
				var rows [][]string
				for _, tr := range t.all("tr") {
					var row []string
					for _, tc := range tr.all("tc") {
						var words []string
						for _, q := range tc.all("p") {
							words = append(words, drawn(q))
						}
						row = append(row, strings.Join(words, " "))
					}
					rows = append(rows, row)
				}
				p.add(table(rows), false)
			}
			// SmartArt keeps its words in a part of its own.
			for _, g := range k.all("relIds") {
				if t, err := f.tree(rels[g.rel("dm")].target); err == nil {
					for _, q := range t.all("p") {
						if s := drawn(q); strings.TrimSpace(s) != "" {
							p.add(item("- ", 0, strings.TrimSpace(s)), true)
						}
					}
				}
			}
		}
	}
}

func (f *file) shape(n *node, p *parts) {
	ph := n.at("nvSpPr", "nvPr", "ph")
	switch ph.get("type") {
	case "sldNum", "ftr", "dt", "hdr":
		return
	case "title", "ctrTitle":
		var words []string
		for _, q := range n.at("txBody").all("p") {
			words = append(words, strings.Fields(drawn(q))...)
		}
		if len(words) > 0 {
			p.add("## "+strings.Join(words, " "), false)
		}
		return
	}
	kind := ph.get("type")
	body := ph != nil && (kind == "" || kind == "body" || kind == "obj")
	for _, q := range n.at("txBody").all("p") {
		text := strings.TrimSpace(drawn(q))
		if text == "" {
			continue
		}
		pr := q.at("pPr")
		lvl, _ := strconv.Atoi(pr.get("lvl"))
		if pr.at("buChar") != nil || pr.at("buAutoNum") != nil || body && pr.at("buNone") == nil {
			p.add(item("- ", min(max(lvl, 0), 8), text), true)
		} else {
			p.add(line(text), false)
		}
	}
}

// drawn is a DrawingML paragraph's words, escaped.
func drawn(p *node) string {
	var b strings.Builder
	for _, k := range p.kids {
		switch k.name {
		case "r", "fld":
			b.WriteString(escape(k.at("t").words()))
		case "br":
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (n *node) words() string {
	if n == nil {
		return ""
	}
	return n.text
}
