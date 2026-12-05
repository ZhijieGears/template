package ops

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
)

// dialect names the elements of one markup that hold text: paragraphs of runs of text (WordprocessingML w:p,
// w:r, w:t; DrawingML a:p, a:r, a:t; SpreadsheetML rich strings r, t).
type dialect struct {
	ns       string
	para     string
	run      string
	text     string
	props    string
	preserve bool
	images   bool
	// blocks are the elements whose children a section that spans paragraphs may repeat.
	blocks []string
	// idElem and idAttr name the element whose ID must stay distinct when content repeats.
	idSpace, idElem string
}

var (
	wordML = dialect{
		ns: NsW, para: "p", run: "r", text: "t", props: "rPr", preserve: true, images: true,
		blocks:  []string{"body", "tc", "tbl", "txbxContent", "sdtContent", "hdr", "ftr", "footnote", "endnote", "comment", "customXml"},
		idSpace: NsWP, idElem: "docPr",
	}
	drawingML = dialect{
		ns: NsA, para: "p", run: "r", text: "t", props: "rPr", images: true,
		blocks:  []string{"txBody", "tbl", "spTree", "grpSp"},
		idSpace: NsP, idElem: "cNvPr",
	}
	sheetML = dialect{ns: NsS, run: "r", text: "t", props: "rPr", preserve: true}
)

const nsXML = "http://www.w3.org/XML/1998/namespace"

// isolate finds the tags in every paragraph under root and gives each tag a run of its own, holding only the tag
// and carrying the formatting of the tag's first character: a tag Word split over several runs is joined first.
func isolate(root *Node, d dialect) error {
	var paras []*Node
	root.Walk(func(n *Node) bool {
		if n.Is(d.ns, d.para) {
			paras = append(paras, n)
		}
		return true
	})
	for _, p := range paras {
		if err := isolatePara(p, d); err != nil {
			return err
		}
	}
	return nil
}

// textElems lists the text elements of the runs of paragraph p, not those of paragraphs nested in it (text
// boxes).
func textElems(p *Node, d dialect) []*Node {
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			if c.Kind != ElemNode || c.Is(d.ns, d.para) {
				continue
			}
			if c.Is(d.ns, d.text) && c.Parent.Is(d.ns, d.run) {
				out = append(out, c)
				continue
			}
			walk(c)
		}
	}
	walk(p)
	return out
}

func isolatePara(p *Node, d dialect) error {
	segs := textElems(p, d)
	texts := make([]string, len(segs))
	var all strings.Builder
	for i, s := range segs {
		texts[i] = s.AllText()
		all.WriteString(texts[i])
	}
	src := all.String()
	if !strings.Contains(src, "{{") {
		return nil
	}
	var tags []tag
	for pos := 0; ; {
		t, ok, err := nextTag(src, pos, "{{", "}}")
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		tags = append(tags, t)
		pos = t.End
	}
	if len(tags) == 0 {
		return nil
	}
	starts := make([]int, len(segs)+1)
	for i, t := range texts {
		starts[i+1] = starts[i] + len(t)
	}
	segOf := func(off int) int {
		i, _ := slices.BinarySearch(starts, off+1)
		return i - 1
	}
	owner := make([]int, len(src))
	for i := range segs {
		for o := starts[i]; o < starts[i+1]; o++ {
			owner[o] = i
		}
	}
	for _, t := range tags {
		s := segOf(t.Start)
		for o := t.Start; o < t.End; o++ {
			owner[o] = s
		}
	}
	news := make([]strings.Builder, len(segs))
	for o := range src {
		news[owner[o]].WriteByte(src[o])
	}
	for i := range segs {
		texts[i] = news[i].String()
	}
	for i := range segs {
		starts[i+1] = starts[i] + len(texts[i])
	}
	for i := len(segs) - 1; i >= 0; i-- {
		var mine []tag
		for _, t := range tags {
			if t.Start >= starts[i] && t.Start < starts[i+1] {
				t.Start -= starts[i]
				t.End -= starts[i]
				mine = append(mine, t)
			}
		}
		if len(mine) == 0 {
			if texts[i] != segs[i].AllText() {
				setText(segs[i], texts[i], d)
			}
			continue
		}
		splitRun(segs[i], texts[i], mine, d)
	}
	return nil
}

func setText(t *Node, s string, d dialect) {
	for _, c := range t.Children {
		c.Parent = nil
	}
	t.Children = nil
	if s != "" {
		t.Append(NewText(s))
	}
	if d.preserve {
		t.SetAttr("xml", "space", nsXML, "preserve")
	}
	t.dirty = true
}

// splitRun replaces the run of text element t, whose text becomes s, with one run per piece of s: the text
// between the tags and each tag.
func splitRun(t *Node, s string, tags []tag, d dialect) {
	run := t.Parent
	var props *Node
	var before, after []*Node
	seen := false
	for _, c := range run.Children {
		switch {
		case c == t:
			seen = true
		case c.Is(d.ns, d.props):
			props = c
		case seen:
			after = append(after, c)
		default:
			before = append(before, c)
		}
	}
	type piece struct {
		text string
		tag  *tag
	}
	var pieces []piece
	pos := 0
	for i := range tags {
		if tags[i].Start > pos {
			pieces = append(pieces, piece{text: s[pos:tags[i].Start]})
		}
		pieces = append(pieces, piece{text: tags[i].Text, tag: &tags[i]})
		pos = tags[i].End
	}
	if pos < len(s) {
		pieces = append(pieces, piece{text: s[pos:]})
	}
	var runs []*Node
	for k, pc := range pieces {
		r := NewElem(run.Prefix, run.Local, run.Space, slices.Clone(run.Attrs)...)
		if props != nil {
			r.Append(props.Clone())
		}
		if k == 0 {
			r.Append(before...)
		}
		te := NewElem(t.Prefix, t.Local, t.Space, slices.Clone(t.Attrs)...)
		setText(te, pc.text, d)
		r.Append(te)
		if k == len(pieces)-1 {
			r.Append(after...)
		}
		if pc.tag != nil {
			tg := *pc.tag
			r.Tpl = &tg
		}
		runs = append(runs, r)
	}
	i := run.Index()
	parent := run.Parent
	run.Remove()
	parent.Insert(i, runs...)
}

// compile turns the tag runs under root into the template: each section becomes a TplNode over what it repeats.
// Value and image tag runs stay, carrying their tag; comments go.
func compile(root *Node, d dialect) error {
	var runs []*Node
	root.Walk(func(n *Node) bool {
		if n.Kind == ElemNode && n.Tpl != nil {
			runs = append(runs, n)
		}
		return true
	})
	var stack []*Node
	type section struct{ open, shut *Node }
	var sections []section
	for _, r := range runs {
		switch r.Tpl.Kind {
		case tagRaw:
			r.Tpl.Kind = tagValue
		case tagPartial, tagDelims:
			return &RenderError{Code: ProblemTag, Tag: r.Tpl.Text}
		case tagImage:
			if !d.images {
				return &RenderError{Code: ProblemTag, Tag: r.Tpl.Text}
			}
		case tagComment:
			r.Remove()
		case tagSection, tagInverted:
			stack = append(stack, r)
		case tagClose:
			if len(stack) == 0 || stack[len(stack)-1].Tpl.Name != r.Tpl.Name {
				return &RenderError{Code: ProblemSection, Tag: r.Tpl.Text}
			}
			sections = append(sections, section{stack[len(stack)-1], r})
			stack = stack[:len(stack)-1]
		case tagValue:
		}
	}
	if len(stack) > 0 {
		return &RenderError{Code: ProblemSection, Tag: stack[len(stack)-1].Tpl.Text}
	}
	for _, s := range sections {
		if err := wrap(s.open, s.shut, d); err != nil {
			return err
		}
	}
	return nil
}

func ancestors(n *Node) []*Node {
	var out []*Node
	for ; n != nil; n = n.Parent {
		out = append(out, n)
	}
	slices.Reverse(out)
	return out
}

// paraOf gives the paragraph n is in (n itself when it is one), or nil.
func paraOf(n *Node, d dialect) *Node {
	for ; n != nil; n = n.Parent {
		if n.Is(d.ns, d.para) || d.para == "" && n.Parent != nil && n.Parent.Kind == OtherNode {
			return n
		}
	}
	return nil
}

func wrap(open, shut *Node, d dialect) error {
	a, b := ancestors(open), ancestors(shut)
	k := 0
	for k < len(a) && k < len(b) && a[k] == b[k] {
		k++
	}
	lca := a[k-1]
	ci, cj := a[k], b[k]
	inline := paraOf(lca, d) != nil
	if !inline {
		if lca.Local == "tr" && lca.Parent != nil {
			ci, cj = lca, lca
			lca = lca.Parent
		}
		if lca.Kind == TplNode {
			lca = nil
		}
		if lca == nil || !slices.Contains(d.blocks, lca.Local) {
			return &RenderError{Code: ProblemSection, Tag: open.Tpl.Text}
		}
	}
	i, j := ci.Index(), cj.Index()
	w := &Node{Kind: TplNode, Tpl: open.Tpl, Parent: lca}
	w.Children = slices.Clone(lca.Children[i : j+1])
	for _, c := range w.Children {
		c.Parent = w
	}
	lca.Children = slices.Concat(lca.Children[:i], []*Node{w}, lca.Children[j+1:])
	po, ps := paraOf(open, d), paraOf(shut, d)
	open.Remove()
	shut.Remove()
	if inline {
		return nil
	}
	for _, p := range []*Node{po, ps} {
		if p == nil || p.Parent == nil || !emptyPara(p, d) {
			continue
		}
		if p.Parent == w || otherPara(p, d) {
			p.Remove()
		}
	}
	return nil
}

var paraOnly = []string{"pPr", "bookmarkStart", "bookmarkEnd", "proofErr", "endParaRPr", "permStart", "permEnd"}

func emptyPara(p *Node, d dialect) bool {
	for _, c := range p.Elems() {
		if !slices.Contains(paraOnly, c.Local) {
			return false
		}
	}
	return true
}

func otherPara(p *Node, d dialect) bool {
	for _, c := range p.Parent.Children {
		if c != p && c.Is(d.ns, d.para) {
			return true
		}
	}
	return false
}

// maxID gives the largest numeric ID of the dialect's ID elements under root.
func maxID(root *Node, d dialect) int {
	m := 0
	if d.idElem == "" {
		return 0
	}
	root.Walk(func(n *Node) bool {
		if n.Is(d.idSpace, d.idElem) {
			if v, err := strconv.Atoi(n.Attr("", "id")); err == nil && v > m {
				m = v
			}
		}
		return true
	})
	return m
}

// treeRender writes a compiled tree for one data set.
type treeRender struct {
	d       dialect
	b       *Budget
	out     *bytes.Buffer
	counted int
	ids     *ids
	// image writes the picture of an image tag; node is the tag run or (pptx) the shape.
	image func(r *treeRender, node *Node, v any) error
}

// ids keeps drawing or shape IDs distinct: the first use of an ID keeps it, later copies get new ones.
type ids struct {
	used map[string]bool
	next int
}

func newIDs(max int) *ids { return &ids{used: map[string]bool{}, next: max + 1} }

func (ids *ids) take() int {
	n := ids.next
	ids.next++
	ids.used[strconv.Itoa(n)] = true
	return n
}

func (r *treeRender) account() error {
	n := r.out.Len() - r.counted
	r.counted = r.out.Len()
	return r.b.Wrote(n)
}

func (r *treeRender) nodes(ns []*Node, st stack) error {
	for _, c := range ns {
		if err := r.node(c, st); err != nil {
			return err
		}
	}
	return nil
}

func (r *treeRender) node(n *Node, st stack) error {
	switch n.Kind {
	case TextNode:
		n.write(r.out)
		return r.account()
	case OtherNode:
		r.out.Write(n.raw)
		return r.nodes(n.Children, st)
	case TplNode:
		return r.section(n, st)
	case ElemNode:
	}
	if err := r.b.Tick(); err != nil {
		return err
	}
	if n.Tpl != nil {
		if n.Tpl.Kind == tagImage {
			return r.image(r, n, st.lookup(n.Tpl.Name))
		}
		if err := r.value(n, st); err != nil {
			return err
		}
		return r.account()
	}
	if r.ids != nil && n.Is(r.d.idSpace, r.d.idElem) {
		id := n.Attr("", "id")
		if r.ids.used[id] {
			c := *n
			c.Attrs = slices.Clone(n.Attrs)
			c.SetAttr("", "id", "", strconv.Itoa(r.ids.take()))
			n = &c
		} else {
			r.ids.used[id] = true
		}
	}
	if len(n.Children) == 0 {
		n.write(r.out)
		return r.account()
	}
	n.writeOpen(r.out, false)
	if err := r.nodes(n.Children, st); err != nil {
		return err
	}
	n.writeClose(r.out)
	return r.account()
}

func (r *treeRender) section(n *Node, st stack) error {
	items, push := sectionItems(n.Tpl, st.lookup(n.Tpl.Name))
	if len(items) == 0 {
		return nil
	}
	if err := r.b.Enter(n.Tpl.Text); err != nil {
		return err
	}
	for _, it := range items {
		if err := r.b.Iterate(n.Tpl.Text); err != nil {
			return err
		}
		inner := st
		if push {
			inner = append(st[:len(st):len(st)], it)
		}
		if err := r.nodes(n.Children, inner); err != nil {
			return err
		}
	}
	r.b.Leave()
	return nil
}

// valueText gives the text a value tag puts in.
func valueText(t *tag, st stack) (string, error) {
	s, ok := text(st.lookup(t.Name))
	if !ok {
		return "", &RenderError{Code: ProblemValue, Tag: t.Text}
	}
	if !validXMLChars(s) {
		return "", &RenderError{Code: ProblemChar, Tag: t.Text}
	}
	return s, nil
}

// value writes the run of a value tag with the value in place of the tag: WordprocessingML takes line breaks and
// tabs as w:br and w:tab inside the run; DrawingML line breaks are a:br between runs (ISO/IEC 29500-1 21.1.2.2.1).
func (r *treeRender) value(run *Node, st stack) error {
	s, err := valueText(run.Tpl, st)
	if err != nil {
		return err
	}
	props := run.Child(r.d.ns, r.d.props)
	te := run.Child(r.d.ns, r.d.text)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	writeRun := func(text string) {
		run.writeOpen(r.out, false)
		if props != nil {
			props.write(r.out)
		}
		if r.d.ns == NsW {
			for i, line := range strings.Split(text, "\n") {
				if i > 0 {
					r.out.WriteString("<" + run.Prefix + ":br/>")
				}
				for j, cell := range strings.Split(line, "\t") {
					if j > 0 {
						r.out.WriteString("<" + run.Prefix + ":tab/>")
					}
					writeText(r.out, te, cell)
				}
			}
		} else {
			writeText(r.out, te, text)
		}
		run.writeClose(r.out)
	}
	if r.d.ns != NsA {
		writeRun(s)
		return nil
	}
	for i, line := range strings.Split(strings.ReplaceAll(s, "\r", "\n"), "\n") {
		if i > 0 {
			br := NewElem(run.Prefix, "br", run.Space)
			if props != nil {
				br.writeOpen(r.out, false)
				props.write(r.out)
				br.writeClose(r.out)
			} else {
				br.writeOpen(r.out, true)
			}
		}
		writeRun(line)
	}
	return nil
}

func writeText(b *bytes.Buffer, te *Node, s string) {
	te.writeOpen(b, false)
	b.WriteString(escapeText(s))
	te.writeClose(b)
}
