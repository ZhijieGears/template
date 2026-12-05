package describe

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/ZhijieGears/template/ops"
)

type pkg struct {
	files map[string][]byte
	names []string
}

func open(data []byte) (*pkg, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	p := &pkg{files: map[string][]byte{}}
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, "/") {
			// A folder entry, which some ZIP tools write, is not a part (ISO/IEC 29500-2 6.2.2 part names end in a
			// segment).
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			return nil, err
		}
		p.files["/"+f.Name] = b
		p.names = append(p.names, "/"+f.Name)
	}
	slices.Sort(p.names)
	return p, nil
}

func (p *pkg) xml(name string) (*ops.Node, error) {
	b, ok := p.files[name]
	if !ok {
		return nil, fmt.Errorf("no part %s", name)
	}
	doc, err := ops.ParseXML(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return doc.Root(), nil
}

type rel struct{ id, kind, part string }

func (p *pkg) rels(source string) ([]rel, error) {
	dir, base := path.Split(source)
	name := dir + "_rels/" + base + ".rels"
	if source == "/" {
		name = "/_rels/.rels"
	}
	if _, ok := p.files[name]; !ok {
		return nil, nil
	}
	root, err := p.xml(name)
	if err != nil {
		return nil, err
	}
	var out []rel
	for _, r := range root.Elems() {
		t := r.Attr("", "Type")
		target := r.Attr("", "Target")
		part := target
		if !strings.HasPrefix(target, "/") {
			part = path.Join(path.Dir(source), target)
		}
		if strings.EqualFold(r.Attr("", "TargetMode"), "External") {
			part = ""
		}
		out = append(out, rel{r.Attr("", "Id"), t[strings.LastIndexByte(t, '/')+1:], part})
	}
	return out, nil
}

func (p *pkg) main() (string, error) {
	rels, err := p.rels("/")
	if err != nil {
		return "", err
	}
	for _, r := range rels {
		if r.kind == "officeDocument" {
			return r.part, nil
		}
	}
	return "", fmt.Errorf("no main part")
}

const (
	nsW   = ops.NsW
	nsA   = ops.NsA
	nsP   = ops.NsP
	nsS   = ops.NsS
	nsR   = ops.NsR
	nsWP  = ops.NsWP
	nsXDR = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"
)

func File(data []byte) (map[string]any, error) {
	p, err := open(data)
	if err != nil {
		return nil, err
	}
	main, err := p.main()
	if err != nil {
		return nil, err
	}
	var out map[string]any
	switch {
	case strings.HasPrefix(main, "/word/"):
		out, err = p.docx(main)
	case strings.HasPrefix(main, "/xl/"):
		out, err = p.xlsx(main)
	default:
		out, err = p.pptx(main)
	}
	if err != nil {
		return nil, err
	}
	parts := make([]any, len(p.names))
	for i, n := range p.names {
		parts[i] = n
	}
	out["parts"] = parts
	return out, nil
}

type story struct {
	p      *pkg
	part   string
	rels   []rel
	ids    *[]any
	fields *int
}

func (p *pkg) docx(main string) (map[string]any, error) {
	ids, fields := []any{}, 0
	body, err := p.xml(main)
	if err != nil {
		return nil, err
	}
	s, err := p.story(main, &ids, &fields)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"body": s.blocks(body.Child(nsW, "body"))}
	rels, err := p.rels(main)
	if err != nil {
		return nil, err
	}
	stories := map[string]any{}
	for _, r := range rels {
		if r.part == "" || !slices.Contains([]string{"header", "footer", "footnotes", "endnotes", "comments"}, r.kind) {
			continue
		}
		root, err := p.xml(r.part)
		if err != nil {
			return nil, err
		}
		s, err := p.story(r.part, &ids, &fields)
		if err != nil {
			return nil, err
		}
		if r.kind == "header" || r.kind == "footer" {
			stories[r.part] = s.blocks(root)
			continue
		}
		var notes []any
		for _, n := range root.Elems() {
			if id, _ := strconv.Atoi(n.Attr(nsW, "id")); id > 0 || n.Local == "comment" {
				notes = append(notes, s.blocks(n))
			}
		}
		stories[r.part] = notes
	}
	out["stories"] = stories
	out["drawing_ids"] = ids
	out["fields"] = fields
	return out, nil
}

func (p *pkg) story(part string, ids *[]any, fields *int) (*story, error) {
	rels, err := p.rels(part)
	if err != nil {
		return nil, err
	}
	return &story{p: p, part: part, rels: rels, ids: ids, fields: fields}, nil
}

func (s *story) partOf(id string) string {
	for _, r := range s.rels {
		if r.id == id {
			return r.part
		}
	}
	return "?" + id
}

func (s *story) blocks(n *ops.Node) []any {
	out := []any{}
	for _, c := range n.Elems() {
		switch {
		case c.Is(nsW, "p"):
			out = append(out, s.para(c))
		case c.Is(nsW, "tbl"):
			out = append(out, map[string]any{"table": s.table(c)})
		case c.Is(nsW, "sdt"):
			out = append(out, s.blocks(c.Child(nsW, "sdtContent"))...)
		}
	}
	return out
}

func (s *story) table(t *ops.Node) []any {
	rows := []any{}
	for _, tr := range t.Elems() {
		if !tr.Is(nsW, "tr") {
			continue
		}
		cells := []any{}
		for _, tc := range tr.Elems() {
			if !tc.Is(nsW, "tc") {
				continue
			}
			var lines []string
			for _, b := range s.blocks(tc) {
				if str, ok := b.(string); ok {
					lines = append(lines, str)
				} else {
					lines = append(lines, fmt.Sprint(b))
				}
			}
			cells = append(cells, strings.Join(lines, "\n"))
		}
		rows = append(rows, cells)
	}
	return rows
}

func (s *story) para(p *ops.Node) string {
	var b strings.Builder
	bold := false
	var walk func(n *ops.Node)
	walk = func(n *ops.Node) {
		for _, c := range n.Elems() {
			switch {
			case c.Is(nsW, "p"):
			case c.Is(nsW, "r"):
				rb := on(c.Path(nsW, "rPr").Child(nsW, "b"), nsW)
				if rb != bold {
					if rb {
						b.WriteString("<b>")
					} else {
						b.WriteString("</b>")
					}
					bold = rb
				}
				s.run(c, &b)
			case c.Is(nsW, "fldSimple"):
				*s.fields++
				walk(c)
			default:
				walk(c)
			}
		}
	}
	walk(p)
	if bold {
		b.WriteString("</b>")
	}
	return b.String()
}

func on(n *ops.Node, ns string) bool {
	if n == nil {
		return false
	}
	v := n.Attr(ns, "val")
	return v == "" || v == "1" || v == "true" || v == "on"
}

func (s *story) run(r *ops.Node, b *strings.Builder) {
	for _, c := range r.Elems() {
		switch {
		case c.Is(nsW, "t"):
			b.WriteString(c.AllText())
		case c.Is(nsW, "tab"):
			b.WriteByte('\t')
		case c.Is(nsW, "br"), c.Is(nsW, "cr"):
			b.WriteByte('\n')
		case c.Is(nsW, "instrText"):
			*s.fields++
		case c.Is(nsW, "drawing"):
			c.Walk(func(n *ops.Node) bool {
				if n.Is(nsWP, "docPr") {
					*s.ids = append(*s.ids, n.Attr("", "id"))
				}
				return true
			})
			ext := c.Find(nsWP, "extent")
			blip := c.Find(nsA, "blip")
			if len(ext) > 0 && len(blip) > 0 {
				fmt.Fprintf(b, "[image %s %sx%s]", s.partOf(blip[0].Attr(nsR, "embed")), px(ext[0].Attr("", "cx")), px(ext[0].Attr("", "cy")))
			}
		}
	}
}

func px(emu string) string {
	n, err := strconv.ParseInt(emu, 10, 64)
	if err != nil {
		return emu
	}
	if n%9525 != 0 {
		return emu + "emu"
	}
	return strconv.FormatInt(n/9525, 10)
}

func (p *pkg) xlsx(main string) (map[string]any, error) {
	wb, err := p.xml(main)
	if err != nil {
		return nil, err
	}
	rels, err := p.rels(main)
	if err != nil {
		return nil, err
	}
	var sst []string
	for _, r := range rels {
		if r.kind == "sharedStrings" && r.part != "" {
			root, err := p.xml(r.part)
			if err != nil {
				return nil, err
			}
			for _, si := range root.Elems() {
				sst = append(sst, richText(si))
			}
		}
	}
	out := map[string]any{"calc": wb.Path(nsS, "calcPr").Attr("", "fullCalcOnLoad")}
	names := map[string]any{}
	for _, dn := range wb.Path(nsS, "definedNames").Elems() {
		names[dn.Attr("", "name")] = dn.AllText()
	}
	out["names"] = names
	sheets := []any{}
	tables := map[string]any{}
	for _, s := range wb.Path(nsS, "sheets").Elems() {
		part := ""
		for _, r := range rels {
			if r.id == s.Attr(nsR, "id") {
				part = r.part
			}
		}
		root, err := p.xml(part)
		if err != nil {
			return nil, err
		}
		sh := map[string]any{"name": s.Attr("", "name"), "dimension": root.Path(nsS, "dimension").Attr("", "ref")}
		cells := map[string]any{}
		last := 0
		for _, row := range root.Path(nsS, "sheetData").Elems() {
			n, _ := strconv.Atoi(row.Attr("", "r"))
			if n <= last {
				return nil, fmt.Errorf("%s: row %d after %d", part, n, last)
			}
			last = n
			for _, c := range row.Elems() {
				ref := c.Attr("", "r")
				if !strings.HasSuffix(ref, strconv.Itoa(n)) || strings.TrimRight(ref, "0123456789") == "" {
					return nil, fmt.Errorf("%s: cell %s in row %d", part, ref, n)
				}
				if v := cellValue(c, sst); v != "" {
					cells[ref] = v
				}
			}
		}
		sh["cells"] = cells
		sh["merged"] = refs(root.Path(nsS, "mergeCells"), "ref")
		sh["hyperlinks"] = refs(root.Path(nsS, "hyperlinks"), "ref")
		cf := []any{}
		for _, c := range root.Elems() {
			if c.Is(nsS, "conditionalFormatting") {
				var fs []string
				for _, f := range c.Find(nsS, "formula") {
					fs = append(fs, f.AllText())
				}
				cf = append(cf, c.Attr("", "sqref")+"|"+strings.Join(fs, ";"))
			}
		}
		sh["cf"] = cf
		dv := []any{}
		for _, d := range root.Path(nsS, "dataValidations").Elems() {
			dv = append(dv, d.Attr("", "sqref"))
		}
		sh["dv"] = dv
		sheets = append(sheets, sh)
		srels, err := p.rels(part)
		if err != nil {
			return nil, err
		}
		for _, r := range srels {
			switch r.kind {
			case "table":
				t, err := p.xml(r.part)
				if err != nil {
					return nil, err
				}
				tables[r.part] = t.Attr("", "ref")
			case "drawing":
				d, err := p.xml(r.part)
				if err != nil {
					return nil, err
				}
				var anchors []any
				for _, a := range d.Find(nsXDR, "from") {
					anchors = append(anchors, a.Child(nsXDR, "row").AllText())
				}
				tables[r.part] = anchors
			}
		}
	}
	out["sheets"] = sheets
	out["tables"] = tables
	return out, nil
}

func refs(n *ops.Node, attr string) []any {
	out := []any{}
	for _, c := range n.Elems() {
		out = append(out, c.Attr("", attr))
	}
	return out
}

func richText(si *ops.Node) string {
	var b strings.Builder
	for _, c := range si.Elems() {
		switch {
		case c.Is(nsS, "t"):
			b.WriteString(c.AllText())
		case c.Is(nsS, "r"):
			bold := c.Path(nsS, "rPr").Child(nsS, "b") != nil
			if bold {
				b.WriteString("<b>")
			}
			b.WriteString(c.Path(nsS, "t").AllText())
			if bold {
				b.WriteString("</b>")
			}
		}
	}
	return b.String()
}

func cellValue(c *ops.Node, sst []string) string {
	if f := c.Child(nsS, "f"); f != nil {
		return "f:" + f.AllText()
	}
	v := c.Child(nsS, "v")
	switch c.Attr("", "t") {
	case "s":
		i, err := strconv.Atoi(v.AllText())
		if err != nil || i < 0 || i >= len(sst) {
			return "s:?"
		}
		return "s:" + sst[i]
	case "inlineStr":
		return "s:" + richText(c.Child(nsS, "is"))
	case "b":
		return "b:" + v.AllText()
	case "str":
		return "str:" + v.AllText()
	case "e":
		return "e:" + v.AllText()
	}
	if v == nil {
		return ""
	}
	return "n:" + v.AllText()
}

func (p *pkg) pptx(main string) (map[string]any, error) {
	rels, err := p.rels(main)
	if err != nil {
		return nil, err
	}
	pres, err := p.xml(main)
	if err != nil {
		return nil, err
	}
	slides := []any{}
	for _, id := range pres.Path(nsP, "sldIdLst").Elems() {
		part := ""
		for _, r := range rels {
			if r.id == id.Attr(nsR, "id") {
				part = r.part
			}
		}
		root, err := p.xml(part)
		if err != nil {
			return nil, err
		}
		s, err := p.story(part, nil, nil)
		if err != nil {
			return nil, err
		}
		ids := []any{}
		root.Walk(func(n *ops.Node) bool {
			if n.Is(nsP, "cNvPr") {
				ids = append(ids, n.Attr("", "id"))
			}
			return true
		})
		slide := map[string]any{"shapes": s.shapes(root.Path(nsP, "cSld", "spTree")), "ids": ids}
		for _, r := range s.rels {
			if r.kind == "notesSlide" {
				nroot, err := p.xml(r.part)
				if err != nil {
					return nil, err
				}
				var notes []any
				for _, sh := range s.shapes(nroot.Path(nsP, "cSld", "spTree")) {
					if m, ok := sh.(map[string]any); ok {
						if t, ok := m["text"].([]any); ok {
							notes = append(notes, t...)
						}
					}
				}
				slide["notes"] = notes
			}
		}
		slides = append(slides, slide)
	}
	return map[string]any{"slides": slides}, nil
}

func (s *story) shapes(tree *ops.Node) []any {
	out := []any{}
	for _, c := range tree.Elems() {
		switch {
		case c.Is(nsP, "sp"):
			var paras []any
			if tb := c.Child(nsP, "txBody"); tb != nil {
				for _, p := range tb.Elems() {
					if p.Is(nsA, "p") {
						paras = append(paras, dmlPara(p))
					}
				}
			}
			out = append(out, map[string]any{"text": paras})
		case c.Is(nsP, "pic"):
			img := s.partOf(c.Find(nsA, "blip")[0].Attr(nsR, "embed"))
			x := c.Path(nsP, "spPr").Child(nsA, "xfrm")
			if x == nil {
				ph := c.Path(nsP, "nvPicPr", "nvPr").Child(nsP, "ph")
				out = append(out, map[string]any{"picture": fmt.Sprintf("%s placeholder %s %s", img, ph.Attr("", "type"), ph.Attr("", "idx"))})
				break
			}
			out = append(out, map[string]any{"picture": fmt.Sprintf("%s %s,%s %sx%s", img,
				x.Child(nsA, "off").Attr("", "x"), x.Child(nsA, "off").Attr("", "y"),
				x.Child(nsA, "ext").Attr("", "cx"), x.Child(nsA, "ext").Attr("", "cy"))})
		case c.Is(nsP, "grpSp"):
			out = append(out, map[string]any{"group": s.shapes(c)})
		case c.Is(nsP, "graphicFrame"):
			for _, t := range c.Find(nsA, "tbl") {
				rows := []any{}
				for _, tr := range t.Elems() {
					if !tr.Is(nsA, "tr") {
						continue
					}
					cells := []any{}
					for _, tc := range tr.Elems() {
						if !tc.Is(nsA, "tc") {
							continue
						}
						var lines []string
						for _, p := range tc.Find(nsA, "p") {
							lines = append(lines, dmlPara(p))
						}
						cells = append(cells, strings.Join(lines, "\n"))
					}
					rows = append(rows, cells)
				}
				out = append(out, map[string]any{"table": rows})
			}
		}
	}
	return out
}

func dmlPara(p *ops.Node) string {
	var b strings.Builder
	bold := false
	for _, c := range p.Elems() {
		switch {
		case c.Is(nsA, "r"):
			rp := c.Child(nsA, "rPr")
			rb := rp != nil && (rp.Attr("", "b") == "1" || rp.Attr("", "b") == "true")
			if rb != bold {
				if rb {
					b.WriteString("<b>")
				} else {
					b.WriteString("</b>")
				}
				bold = rb
			}
			b.WriteString(c.Child(nsA, "t").AllText())
		case c.Is(nsA, "br"):
			b.WriteByte('\n')
		case c.Is(nsA, "fld"):
			b.WriteString(c.Child(nsA, "t").AllText())
		}
	}
	if bold {
		b.WriteString("</b>")
	}
	return b.String()
}
