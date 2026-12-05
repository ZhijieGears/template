package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// binst is a block as one render laid it out: where its rows start and how often it repeats. A block without
// blocks inside repeats rows of one height; one with blocks inside keeps each repetition.
type binst struct {
	start, n, height, total int
	iters                   []*iinst
}

// iinst is one repetition of a block (or the sheet itself): where it starts and its blocks' layouts.
type iinst struct {
	start int
	kids  []*binst
}

type pathElem struct {
	b *block
	i int
}

const (
	pickOne = iota
	pickFirst
	pickLast
)

func items(b *block, st stack) ([]any, bool) {
	return sectionItems(b.tag, st.lookup(b.tag.Name))
}

func push(st stack, it any, ok bool) stack {
	if !ok {
		return st
	}
	return append(st[:len(st):len(st)], it)
}

// layout counts the rows each block of b gives with the data: the first of the render's two passes, so that
// every reference, also one pointing further down, knows where its row went before any row is written.
func layout(b *block, st stack, start int, bud *Budget) (*iinst, int, error) {
	ii := &iinst{start: start}
	pos, prev := start, b.r1
	for _, c := range b.children {
		pos += c.r1 - prev
		in := &binst{start: pos, height: c.r2 - c.r1 + 1}
		its, ok := items(c, st)
		if len(its) > 0 {
			if err := bud.Enter(c.tag.Text); err != nil {
				return nil, 0, err
			}
		}
		for _, it := range its {
			if err := bud.Iterate(c.tag.Text); err != nil {
				return nil, 0, err
			}
			if len(c.children) == 0 {
				in.total += in.height
			} else {
				sub, h, err := layout(c, push(st, it, ok), pos+in.total, bud)
				if err != nil {
					return nil, 0, err
				}
				in.iters = append(in.iters, sub)
				in.total += h
			}
			if pos+in.total-1 > maxRows {
				return nil, 0, &RenderError{Code: ProblemOutput, Tag: c.tag.Text}
			}
		}
		if len(its) > 0 {
			bud.Leave()
		}
		in.n = len(its)
		ii.kids = append(ii.kids, in)
		pos += in.total
		prev = c.r2 + 1
	}
	return ii, pos + b.r2 - prev + 1 - start, nil
}

func (in *binst) iter(c *block, i int) *iinst {
	if len(c.children) == 0 {
		return &iinst{start: in.start + i*in.height}
	}
	return in.iters[i]
}

// mapRow gives the row template row t went to, inside repetition ii of b. A block on path keeps to that
// repetition; another block gives its first repetition (pickOne, pickFirst) or its last (pickLast). A block
// repeated zero times gives nothing for pickOne, the row after it for pickFirst and the row before it for pickLast.
func mapRow(ii *iinst, b *block, t, pick int, path []pathElem) (int, bool) {
	pos, prev := ii.start, b.r1
	for k, c := range b.children {
		if t < c.r1 {
			break
		}
		pos += c.r1 - prev
		in := ii.kids[k]
		if t <= c.r2 {
			i := 0
			rest := path
			switch {
			case len(path) > 0 && path[0].b == c:
				i, rest = path[0].i, path[1:]
			case in.n == 0:
				switch pick {
				case pickFirst:
					return pos, true
				case pickLast:
					return pos - 1, true
				}
				return 0, false
			case pick == pickLast:
				i = in.n - 1
			}
			if len(c.children) == 0 {
				return in.start + i*in.height + t - c.r1, true
			}
			return mapRow(in.iters[i], c, t, pick, rest)
		}
		pos += in.total
		prev = c.r2 + 1
	}
	return pos + t - prev, true
}

type xrender struct {
	t       *xlsxTemplate
	layouts map[*xsheet]*iinst
	b       *Budget
}

// rows maps the rows of r from the sheet cur on path; ok is false for a reference that points nowhere now.
func (x *xrender) rows(r *fref, cur *xsheet, path []pathElem) (*fref, bool) {
	sh := cur
	if r.name != "" {
		sh = x.t.byName[strings.ToLower(r.name)]
	}
	if sh == nil || !sh.blocks {
		return r, true
	}
	if sh != cur {
		path = nil
	}
	ii := x.layouts[sh]
	out := *r
	if !r.rng {
		row, ok := mapRow(ii, sh.root, r.r1, pickOne, path)
		if !ok || row > maxRows {
			return nil, false
		}
		out.r1, out.r2 = row, row
		return &out, true
	}
	a, ok1 := mapRow(ii, sh.root, r.r1, pickFirst, path)
	z, ok2 := mapRow(ii, sh.root, r.r2, pickLast, path)
	if !ok1 || !ok2 || a > z || a < 1 || z > maxRows {
		return nil, false
	}
	out.r1, out.r2 = a, z
	return &out, true
}

func (x *xrender) formula(ps []fpiece, cur *xsheet, path []pathElem) string {
	var b strings.Builder
	for _, p := range ps {
		if p.ref == nil {
			b.WriteString(p.lit)
			continue
		}
		r, ok := x.rows(p.ref, cur, path)
		if !ok {
			b.WriteString(p.ref.sheet + "#REF!")
			continue
		}
		r.write(&b)
	}
	return b.String()
}

func (x *xrender) formulaText(f string, cur *xsheet) string {
	return x.formula(parseFormula(f), cur, nil)
}

// area maps a sqref or ref range on sheet sh from outside every block; "" when it points nowhere now.
func (x *xrender) area(s string, sh *xsheet) string {
	r, ok := parseArea(s)
	if !ok {
		return s
	}
	m, ok := x.rows(r, sh, nil)
	if !ok {
		return ""
	}
	var b strings.Builder
	m.write(&b)
	return b.String()
}

// copies maps a range that repeats with its rows (merged cells, hyperlinks): once for every repetition of the
// innermost block holding all its rows, or once from outside when no block holds them.
func (x *xrender) copies(s string, sh *xsheet) []string {
	r, ok := parseArea(s)
	if !ok || !sh.blocks {
		return []string{s}
	}
	var chain []*block
	for b := sh.root; ; {
		i := slices.IndexFunc(b.children, func(c *block) bool { return c.r1 <= r.r1 && r.r2 <= c.r2 })
		if i < 0 {
			break
		}
		b = b.children[i]
		chain = append(chain, b)
	}
	if len(chain) == 0 {
		if a := x.area(s, sh); a != "" {
			return []string{a}
		}
		return nil
	}
	var out []string
	var walk func(ii *iinst, b *block, depth int, path []pathElem)
	walk = func(ii *iinst, b *block, depth int, path []pathElem) {
		c := chain[depth]
		in := ii.kids[slices.Index(b.children, c)]
		for i := 0; i < in.n; i++ {
			p := append(path[:len(path):len(path)], pathElem{c, i})
			if depth+1 < len(chain) {
				walk(in.iter(c, i), c, depth+1, p)
				continue
			}
			m, ok := x.rows(r, sh, p)
			if !ok {
				continue
			}
			var b strings.Builder
			m.write(&b)
			out = append(out, b.String())
		}
	}
	walk(x.layouts[sh], sh.root, 0, nil)
	return out
}

func (t *xlsxTemplate) render(ctx context.Context, data map[string]any, l Limits) ([]byte, error) {
	x := &xrender{t: t, layouts: map[*xsheet]*iinst{}, b: NewBudget(ctx, l)}
	st := stack{data}
	moved := false
	for _, sh := range t.sheets {
		ii, _, err := layout(sh.root, st, 1, x.b)
		if err != nil {
			return nil, inPart(err, sh.part)
		}
		x.layouts[sh] = ii
		moved = moved || sh.blocks
	}
	o := newOutput(t.pkg, x.b, nil, false)
	for _, sh := range t.sheets {
		b, err := x.sheet(sh, st)
		if err != nil {
			return nil, inPart(err, sh.part)
		}
		o.write(sh.part, b)
	}
	if err := x.workbook(o, moved); err != nil {
		return nil, err
	}
	if moved {
		for _, p := range t.others {
			if p.sheet != nil && !p.sheet.blocks && p.kind != "chart" {
				continue
			}
			b, err := x.other(p)
			if err != nil {
				return nil, err
			}
			o.write(p.name, b)
		}
	}
	return o.save()
}

func (x *xrender) sheet(sh *xsheet, st stack) ([]byte, error) {
	var out bytes.Buffer
	for _, n := range sh.doc.Children {
		if n.Kind != ElemNode {
			n.write(&out)
			continue
		}
		n.writeOpen(&out, false)
		for _, c := range n.Children {
			if err := x.sheetChild(&out, c, sh, st); err != nil {
				return nil, err
			}
		}
		n.writeClose(&out)
	}
	return out.Bytes(), nil
}

func (x *xrender) sheetChild(out *bytes.Buffer, c *Node, sh *xsheet, st stack) error {
	if c.Kind != ElemNode || c.Space != NsS || !sh.blocks && c.Local != "sheetData" {
		c.write(out)
		return nil
	}
	switch c.Local {
	case "sheetData":
		c.writeOpen(out, false)
		e := &emitter{x: x, sh: sh, out: out}
		if err := e.emit(sh.root, x.layouts[sh], st, nil); err != nil {
			return err
		}
		c.writeClose(out)
		return nil
	case "dimension", "autoFilter":
		k := c.Clone()
		if a := x.area(k.Attr("", "ref"), sh); a != "" {
			k.SetAttr("", "ref", "", a)
		}
		x.formulasIn(k, sh)
		k.write(out)
		return nil
	case "mergeCells", "hyperlinks":
		k := c.Clone()
		var kids []*Node
		for _, m := range k.Children {
			if m.Kind != ElemNode || m.Attr("", "ref") == "" {
				kids = append(kids, m)
				continue
			}
			for _, a := range x.copies(m.Attr("", "ref"), sh) {
				cp := m.Clone()
				cp.SetAttr("", "ref", "", a)
				cp.Parent = k
				kids = append(kids, cp)
			}
		}
		k.Children = kids
		if k.HasAttr("", "count") {
			k.SetAttr("", "count", "", strconv.Itoa(len(k.Elems())))
		}
		if len(k.Elems()) > 0 {
			k.write(out)
		}
		return nil
	case "conditionalFormatting", "dataValidations":
		k := c.Clone()
		var drop []*Node
		k.Walk(func(n *Node) bool {
			if n.HasAttr("", "sqref") {
				var keep []string
				for _, s := range strings.Fields(n.Attr("", "sqref")) {
					if a := x.area(s, sh); a != "" {
						keep = append(keep, a)
					}
				}
				if len(keep) == 0 {
					drop = append(drop, n)
				}
				n.SetAttr("", "sqref", "", strings.Join(keep, " "))
			}
			return true
		})
		for _, n := range drop {
			n.Remove()
		}
		x.formulasIn(k, sh)
		if k.Local == "dataValidations" && k.HasAttr("", "count") {
			k.SetAttr("", "count", "", strconv.Itoa(len(k.Elems())))
		}
		if k.HasAttr("", "sqref") || len(k.Elems()) > 0 {
			k.write(out)
		}
		return nil
	}
	c.write(out)
	return nil
}

// formulasIn maps the formulas of conditional formats and data validations (formula, formula1, formula2).
func (x *xrender) formulasIn(n *Node, sh *xsheet) {
	n.Walk(func(k *Node) bool {
		if k.Space == NsS && (k.Local == "formula" || k.Local == "formula1" || k.Local == "formula2") {
			setText(k, x.formulaText(k.AllText(), sh), sheetML)
			k.RemoveAttrs(func(a Attr) bool { return a.Local == "space" })
		}
		return true
	})
}

type emitter struct {
	x       *xrender
	sh      *xsheet
	out     *bytes.Buffer
	counted int
}

func (e *emitter) emit(b *block, ii *iinst, st stack, path []pathElem) error {
	pos, prev := ii.start, b.r1
	for k, c := range b.children {
		if err := e.rows(prev, c.r1-1, pos, st, path); err != nil {
			return err
		}
		pos += c.r1 - prev
		in := ii.kids[k]
		its, ok := items(c, st)
		for i, it := range its {
			if err := e.emit(c, in.iter(c, i), push(st, it, ok), append(path[:len(path):len(path)], pathElem{c, i})); err != nil {
				return err
			}
		}
		pos += in.total
		prev = c.r2 + 1
	}
	return e.rows(prev, b.r2, pos, st, path)
}

// rows writes template rows from to to, the first at output row at.
func (e *emitter) rows(from, to, at int, st stack, path []pathElem) error {
	i, _ := slices.BinarySearch(e.sh.order, from)
	for ; i < len(e.sh.order) && e.sh.order[i] <= to; i++ {
		n := e.sh.order[i]
		if err := e.row(e.sh.rows[n], at+n-from, st, path); err != nil {
			return err
		}
	}
	return nil
}

func (e *emitter) row(r *xrow, at int, st stack, path []pathElem) error {
	if at > maxRows {
		return &RenderError{Code: ProblemOutput}
	}
	if err := e.x.b.Tick(); err != nil {
		return err
	}
	o := e.out
	n := strconv.Itoa(at)
	o.WriteString(r.open)
	o.WriteString(` r="` + n + `">`)
	for _, c := range r.cells {
		if err := e.cell(c, n, st, path); err != nil {
			return err
		}
	}
	o.WriteString(r.shut)
	d := o.Len() - e.counted
	e.counted = o.Len()
	return e.x.b.Wrote(d)
}

func (e *emitter) cell(c *xcell, n string, st stack, path []pathElem) error {
	o := e.out
	o.WriteString(c.head)
	o.WriteString(n)
	o.WriteByte('"')
	shut := "</" + c.node.qname() + ">"
	switch {
	case c.text != nil:
		return e.filled(c, st, shut)
	case c.formula != nil:
		f := c.formula
		o.WriteString(c.attrs + ">" + f.open)
		if f.ref != nil {
			if r, ok := e.x.rows(f.ref, e.sh, path); ok {
				var b strings.Builder
				r.write(&b)
				o.WriteString(` ref="` + b.String() + `"`)
			}
		}
		o.WriteByte('>')
		o.WriteString(escapeText(e.x.formula(f.pieces, e.sh, path)))
		o.WriteString(f.shut)
		o.Write(f.rest.Bytes())
		o.WriteString(shut)
	case len(c.inner) == 0:
		o.WriteString(c.attrs + "/>")
	default:
		o.WriteString(c.attrs + ">")
		o.Write(c.inner)
		o.WriteString(shut)
	}
	return nil
}

// filled writes a cell whose string held tags: typed by the value when one placeholder is its whole text.
func (e *emitter) filled(c *xcell, st stack, shut string) error {
	o := e.out
	pre := ""
	if c.prefix != "" {
		pre = c.prefix + ":"
	}
	if c.single != nil {
		switch v := st.lookup(c.single.Name).(type) {
		case json.Number:
			o.WriteString(c.attrs + "><" + pre + "v>" + string(v) + "</" + pre + "v>" + shut)
			return nil
		case bool:
			b := "0"
			if v {
				b = "1"
			}
			o.WriteString(c.attrs + ` t="b"><` + pre + "v>" + b + "</" + pre + "v>" + shut)
			return nil
		case nil:
			o.WriteString(c.attrs + "/>")
			return nil
		}
	}
	r := &treeRender{d: sheetML, b: e.x.b, out: &bytes.Buffer{}}
	if err := r.nodes(c.text.Children, st); err != nil {
		return err
	}
	if c.single == nil && r.out.Len() == 0 {
		o.WriteString(c.attrs + "/>")
		return nil
	}
	o.WriteString(c.attrs + ` t="inlineStr"><` + pre + "is>")
	o.Write(r.out.Bytes())
	o.WriteString("</" + pre + "is>" + shut)
	return nil
}

// workbook writes workbook.xml with defined names following moved rows and full recalculation on load
// (ISO/IEC 29500-1 18.2.2 calcPr fullCalcOnLoad), and drops the calculation chain, which no longer matches.
func (x *xrender) workbook(o *output, moved bool) error {
	doc := x.t.wbDoc.Clone()
	root := doc.Root()
	if moved {
		for _, dn := range root.Path(NsS, "definedNames").Elems() {
			setText(dn, x.formulaText(dn.AllText(), nil), sheetML)
			dn.RemoveAttrs(func(a Attr) bool { return a.Local == "space" })
		}
	}
	calc := root.Child(NsS, "calcPr")
	if calc == nil {
		calc = NewElem(root.Prefix, "calcPr", NsS)
		at := len(root.Children)
		for i, c := range root.Children {
			if c.Kind == ElemNode && slices.Contains([]string{"oleSize", "customWorkbookViews", "pivotCaches", "smartTagPr", "smartTagTypes", "webPublishing", "fileRecoveryPr", "webPublishObjects", "extLst"}, c.Local) {
				at = i
				break
			}
		}
		root.Insert(at, calc)
	}
	calc.SetAttr("", "fullCalcOnLoad", "", "1")
	o.write(x.t.workbook, doc.Bytes())
	if x.t.calc != "" {
		o.remove(x.t.calc)
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
		b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
		for _, r := range x.t.rels[x.t.workbook] {
			if r.Part == x.t.calc && !r.External {
				continue
			}
			b.WriteString(`<Relationship Id="` + escapeAttr(r.ID) + `" Type="` + escapeAttr(r.Type) + `" Target="` + escapeAttr(r.Target) + `"`)
			if r.External {
				b.WriteString(` TargetMode="External"`)
			}
			b.WriteString(`/>`)
		}
		b.WriteString(`</Relationships>`)
		o.write(relsName(x.t.workbook), []byte(b.String()))
	}
	return nil
}

const nsXDR = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"
const nsChart = "http://schemas.openxmlformats.org/drawingml/2006/chart"

// zeroRow maps a 0-based row index (drawing anchors, VML client data) from outside every block.
func (x *xrender) zeroRow(s string, sh *xsheet) string {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || sh == nil || !sh.blocks {
		return s
	}
	row, ok := mapRow(x.layouts[sh], sh.root, n+1, pickOne, nil)
	if !ok {
		return s
	}
	return strconv.Itoa(row - 1)
}

func (x *xrender) other(p xpart) ([]byte, error) {
	if p.kind == "vml" {
		var b bytes.Buffer
		rest := p.raw
		for {
			i := bytes.Index(rest, []byte("<x:Row>"))
			if i < 0 {
				break
			}
			j := bytes.Index(rest[i:], []byte("</x:Row>"))
			if j < 0 {
				break
			}
			b.Write(rest[:i+7])
			b.WriteString(x.zeroRow(string(rest[i+7:i+j]), p.sheet))
			rest = rest[i+j:]
		}
		b.Write(rest)
		return b.Bytes(), nil
	}
	doc := p.doc.Clone()
	root := doc.Root()
	switch p.kind {
	case "table":
		root.Walk(func(n *Node) bool {
			if n.HasAttr("", "ref") && (n == root || n.Local == "autoFilter" || n.Local == "sortState") {
				if a := x.area(n.Attr("", "ref"), p.sheet); a != "" {
					n.SetAttr("", "ref", "", a)
				}
			}
			return true
		})
	case "comments":
		root.Walk(func(n *Node) bool {
			if n.Local == "comment" {
				if a := x.area(n.Attr("", "ref"), p.sheet); a != "" {
					n.SetAttr("", "ref", "", a)
				}
			}
			return true
		})
	case "chart":
		root.Walk(func(n *Node) bool {
			if n.Is(nsChart, "f") {
				setText(n, x.formulaText(n.AllText(), nil), sheetML)
				n.RemoveAttrs(func(a Attr) bool { return a.Local == "space" })
			}
			return true
		})
	case "drawing":
		root.Walk(func(n *Node) bool {
			if n.Is(nsXDR, "row") && n.Parent != nil && (n.Parent.Local == "from" || n.Parent.Local == "to") {
				setText(n, x.zeroRow(n.AllText(), p.sheet), sheetML)
				n.RemoveAttrs(func(a Attr) bool { return a.Local == "space" })
			}
			return true
		})
	case "pivot":
		root.Walk(func(n *Node) bool {
			if n.Local == "worksheetSource" && n.HasAttr("", "sheet") {
				if sh := x.t.byName[strings.ToLower(n.Attr("", "sheet"))]; sh != nil && sh.blocks {
					if a := x.area(n.Attr("", "ref"), sh); a != "" {
						n.SetAttr("", "ref", "", a)
					}
				}
			}
			return true
		})
		root.SetAttr("", "refreshOnLoad", "", "1")
	}
	return doc.Bytes(), nil
}
