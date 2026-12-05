package ops

import (
	"bytes"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/ZhijieGears/template/gen"
)

// block is a row section of a sheet: template rows r1 to r2 repeat or show as one.
type block struct {
	tag      *tag
	r1, r2   int
	children []*block
}

// xcell is a cell of a template row, split so the row number can be put in: head + row + tail, or for a filled
// cell head + row + the filled content.
type xcell struct {
	col     int
	node    *Node
	head    string // `<c r="B`
	attrs   string // the other attributes, without t when the cell is filled
	inner   []byte // static content
	formula *xformula
	text    *Node // compiled string of a filled cell, its root holding the runs
	single  *tag  // the one value tag when it is the cell's whole text
	prefix  string
}

type xformula struct {
	open   string // the start tag of f up to its ">", without t, si and ref of an expanded shared formula
	pieces []fpiece
	ref    *fref // the range of an array formula
	rest   bytes.Buffer
	shut   string
}

type xrow struct {
	n     int
	open  string // `<row` + attributes other than r
	cells []*xcell
	shut  string
}

type xsheet struct {
	name   string
	part   string
	doc    *Node
	data   *Node // sheetData
	rows   map[int]*xrow
	order  []int
	root   *block
	blocks bool
}

type xlsxTemplate struct {
	pkg      *Package
	workbook string
	wbDoc    *Node
	sheets   []*xsheet
	byName   map[string]*xsheet
	rels     map[string][]Rel
	others   []xpart // parts whose references follow moved rows
	calc     string  // the calculation chain part, removed from every result
}

type xpart struct {
	name  string
	kind  string // table, chart, drawing, comments, vml, pivot
	doc   *Node
	sheet *xsheet
	raw   []byte
}

func compileXlsx(file []byte, l Limits) (*xlsxTemplate, error) {
	pkg, main, err := OpenKind(file, l, KindExcel)
	if err != nil {
		return nil, err
	}
	t := &xlsxTemplate{pkg: pkg, workbook: main, byName: map[string]*xsheet{}, rels: map[string][]Rel{}}
	b, err := pkg.Read(main)
	if err != nil {
		return nil, err
	}
	if t.wbDoc, err = ParseXML(b); err != nil {
		return nil, err
	}
	wbRels, err := pkg.Rels(main)
	if err != nil {
		return nil, err
	}
	t.rels[main] = wbRels
	var sst []*Node
	for _, r := range wbRels {
		switch {
		case r.External || !pkg.Has(r.Part):
		case r.Kind == "sharedStrings":
			b, err := pkg.Read(r.Part)
			if err != nil {
				return nil, err
			}
			doc, err := ParseXML(b)
			if err != nil {
				return nil, err
			}
			for _, si := range doc.Root().Elems() {
				if si.Local == "si" {
					sst = append(sst, si)
				}
			}
		case r.Kind == "calcChain":
			t.calc = r.Part
		}
	}
	for _, s := range t.wbDoc.Root().Path(NsS, "sheets").Elems() {
		rid := s.Attr(NsR, "id")
		for _, r := range wbRels {
			if r.ID == rid && r.Kind == "worksheet" && !r.External && pkg.Has(r.Part) {
				sh, err := compileSheet(pkg, r.Part, s.Attr("", "name"), sst)
				if err != nil {
					return nil, inPart(err, r.Part)
				}
				t.sheets = append(t.sheets, sh)
				t.byName[strings.ToLower(sh.name)] = sh
			}
		}
	}
	if err := t.findOthers(); err != nil {
		return nil, err
	}
	return t, nil
}

func compileSheet(pkg *Package, part, name string, sst []*Node) (*xsheet, error) {
	b, err := pkg.Read(part)
	if err != nil {
		return nil, err
	}
	doc, err := ParseXML(b)
	if err != nil {
		return nil, err
	}
	sh := &xsheet{name: name, part: part, doc: doc, rows: map[int]*xrow{}, root: &block{r1: 1, r2: maxRows}}
	sh.data = doc.Root().Child(NsS, "sheetData")
	if sh.data == nil {
		return sh, nil
	}
	type tok struct {
		run  *Node
		cell *xcell
		row  int
	}
	var toks []tok
	shared := map[string]struct {
		pieces   []fpiece
		row, col int
	}{}
	prev := 0
	for _, rn := range sh.data.Elems() {
		if !rn.Is(NsS, "row") {
			continue
		}
		n := prev + 1
		if v, err := strconv.Atoi(rn.Attr("", "r")); err == nil {
			n = v
		}
		if n <= prev || n > maxRows {
			return nil, fileErr(ProblemMalformed, "row %d out of order", n)
		}
		prev = n
		row := &xrow{n: n, shut: "</" + rn.qname() + ">"}
		row.open = "<" + rn.qname() + attrsExcept(rn, "r")
		col := 0
		for _, cn := range rn.Elems() {
			if !cn.Is(NsS, "c") {
				continue
			}
			c := &xcell{node: cn, prefix: cn.Prefix}
			col++
			if ref := cn.Attr("", "r"); ref != "" {
				cc, _, ok := parseCellRef(ref)
				if !ok {
					return nil, fileErr(ProblemMalformed, "cell %q", ref)
				}
				col = cc
			}
			c.col = col
			c.head = "<" + cn.qname() + ` r="` + colName(col)
			if err := c.compile(sst, shared, n); err != nil {
				return nil, err
			}
			if c.text != nil {
				c.text.Walk(func(x *Node) bool {
					if x.Kind == ElemNode && x.Tpl != nil {
						toks = append(toks, tok{x, c, n})
					}
					return true
				})
			}
			row.cells = append(row.cells, c)
		}
		sh.rows[n] = row
		sh.order = append(sh.order, n)
	}
	var stack []tok
	for _, k := range toks {
		switch k.run.Tpl.Kind {
		case tagSection, tagInverted:
			stack = append(stack, k)
		case tagClose:
			if len(stack) == 0 || stack[len(stack)-1].run.Tpl.Name != k.run.Tpl.Name {
				return nil, &RenderError{Code: ProblemSection, Tag: k.run.Tpl.Text}
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if o.cell == k.cell {
				continue
			}
			parent := sh.root
			nb := &block{tag: o.run.Tpl, r1: o.row, r2: k.row}
			// Blocks close innermost first; the ones already closed inside this one become its children.
			var kids, rest []*block
			for _, c := range parent.children {
				if c.r1 >= nb.r1 && c.r2 <= nb.r2 {
					kids = append(kids, c)
				} else {
					if c.r2 >= nb.r1 {
						return nil, &RenderError{Code: ProblemSection, Tag: o.run.Tpl.Text}
					}
					rest = append(rest, c)
				}
			}
			nb.children = kids
			parent.children = append(rest, nb)
			o.run.Remove()
			k.run.Remove()
			sh.blocks = true
		case tagImage, tagPartial, tagDelims:
			return nil, &RenderError{Code: ProblemTag, Tag: k.run.Tpl.Text}
		}
	}
	if len(stack) > 0 {
		return nil, &RenderError{Code: ProblemSection, Tag: stack[len(stack)-1].run.Tpl.Text}
	}
	for _, n := range sh.order {
		for _, c := range sh.rows[n].cells {
			if c.text == nil {
				continue
			}
			if err := compile(c.text.Parent, sheetML); err != nil {
				return nil, err
			}
			c.single = singleValue(c.text)
		}
	}
	return sh, nil
}

func attrsExcept(n *Node, drop ...string) string {
	var b strings.Builder
	for _, a := range n.Attrs {
		if a.Prefix == "" && slices.Contains(drop, a.Local) {
			continue
		}
		b.WriteByte(' ')
		if a.Prefix != "" {
			b.WriteString(a.Prefix + ":")
		}
		b.WriteString(a.Local + `="` + escapeAttr(a.Value) + `"`)
	}
	return b.String()
}

// compile splits a template cell: a string holding a tag becomes a compiled rich string; a formula is parsed so
// its references can follow moved rows (a shared formula is expanded to the cell's own formula).
func (c *xcell) compile(sst []*Node, shared map[string]struct {
	pieces   []fpiece
	row, col int
}, row int) error {
	cn := c.node
	var str *Node
	switch cn.Attr("", "t") {
	case "s":
		if v := cn.Child(NsS, "v"); v != nil {
			i, err := strconv.Atoi(strings.TrimSpace(v.AllText()))
			if err != nil || i < 0 || i >= len(sst) {
				return fileErr(ProblemMalformed, "shared string %q", v.AllText())
			}
			str = sst[i]
		}
	case "inlineStr":
		str = cn.Child(NsS, "is")
	}
	if str != nil && strings.Contains(str.AllText(), "{{") {
		s := str.Clone()
		for _, k := range s.Elems() {
			if k.Is(NsS, "t") {
				r := NewElem(k.Prefix, "r", NsS)
				i := k.Index()
				k.Remove()
				r.Append(k)
				s.Insert(i, r)
			}
		}
		doc := &Node{Kind: OtherNode}
		doc.Append(s)
		if err := isolatePara(s, sheetML); err != nil {
			return err
		}
		c.text = s
		c.attrs = attrsExcept(cn, "r", "t")
		return nil
	}
	c.attrs = attrsExcept(cn, "r")
	var inner bytes.Buffer
	for _, k := range cn.Children {
		if k.Is(NsS, "f") {
			c.formula = &xformula{}
			f := c.formula
			text := k.AllText()
			switch k.Attr("", "t") {
			case "shared":
				si := k.Attr("", "si")
				if strings.TrimSpace(text) != "" {
					shared[si] = struct {
						pieces   []fpiece
						row, col int
					}{parseFormula(text), row, c.col}
				}
				m, ok := shared[si]
				if !ok {
					return fileErr(ProblemMalformed, "shared formula %s without its master", si)
				}
				f.pieces = shiftFormula(m.pieces, row-m.row, c.col-m.col)
				f.open = "<" + k.qname() + attrsExcept(k, "t", "si", "ref")
			case "array", "dataTable":
				f.pieces = parseFormula(text)
				f.open = "<" + k.qname() + attrsExcept(k, "ref")
				if ref, ok := parseArea(k.Attr("", "ref")); ok {
					f.ref = ref
				}
			default:
				f.pieces = parseFormula(text)
				f.open = "<" + k.qname() + attrsExcept(k)
			}
			f.shut = "</" + k.qname() + ">"
			continue
		}
		if c.formula != nil && k.Is(NsS, "v") {
			continue
		}
		if c.formula != nil {
			k.write(&c.formula.rest)
			continue
		}
		k.write(&inner)
	}
	c.inner = inner.Bytes()
	return nil
}

// singleValue gives the value tag that is the whole text of a compiled string, or nil.
func singleValue(s *Node) *tag {
	var found *tag
	ok := true
	s.Walk(func(n *Node) bool {
		switch {
		case n.Kind == TplNode:
			ok = false
		case n.Kind == ElemNode && n.Tpl != nil:
			if found != nil {
				ok = false
			}
			found = n.Tpl
			return false
		case n.Is(NsS, "t") && n.AllText() != "":
			ok = false
		}
		return true
	})
	if !ok {
		return nil
	}
	return found
}

// findOthers collects the parts whose references point at rows of the sheets: tables, drawings with their
// charts, comments and their VML, pivot cache definitions.
func (t *xlsxTemplate) findOthers() error {
	seen := map[string]bool{}
	add := func(part, kind string, sh *xsheet) error {
		if seen[part] || !t.pkg.Has(part) {
			return nil
		}
		seen[part] = true
		b, err := t.pkg.Read(part)
		if err != nil {
			return err
		}
		x := xpart{name: part, kind: kind, sheet: sh, raw: b}
		if kind != "vml" {
			if x.doc, err = ParseXML(b); err != nil {
				return err
			}
		}
		t.others = append(t.others, x)
		return nil
	}
	for _, sh := range t.sheets {
		rels, err := t.pkg.Rels(sh.part)
		if err != nil {
			return err
		}
		for _, r := range rels {
			if r.External {
				continue
			}
			switch r.Kind {
			case "table", "comments":
				err = add(r.Part, r.Kind, sh)
			case "vmlDrawing":
				err = add(r.Part, "vml", sh)
			case "drawing":
				if err = add(r.Part, "drawing", sh); err == nil {
					var drels []Rel
					if drels, err = t.pkg.Rels(r.Part); err == nil {
						for _, d := range drels {
							if d.Kind == "chart" && !d.External && err == nil {
								err = add(d.Part, "chart", sh)
							}
						}
					}
				}
			}
			if err != nil {
				return err
			}
		}
	}
	for _, r := range t.rels[t.workbook] {
		if r.Kind == "pivotCacheDefinition" && !r.External {
			if err := add(r.Part, "pivot", nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func FillXlsx(ctx context.Context, req *gen.FillRequest, l Limits) ([]gen.FileResult, error) {
	t, err := templateOf(req.Template, l, compileXlsx)
	var render func(context.Context, map[string]any) ([]byte, error)
	if err == nil {
		render = func(ctx context.Context, d map[string]any) ([]byte, error) { return t.render(ctx, d, l) }
	}
	return fillResults(ctx, req.Data, err, render)
}
