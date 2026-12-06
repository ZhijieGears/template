package main

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Namespaces and content types of ECMA-376 5th edition (ISO/IEC 29500), Part 1 and Part 2.
const (
	nsW   = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsR   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsA   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsP   = "http://schemas.openxmlformats.org/presentationml/2006/main"
	nsS   = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsWP  = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	nsMC  = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	nsWPS = "http://schemas.microsoft.com/office/word/2010/wordprocessingShape"
	relT  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	ox    = "application/vnd.openxmlformats-officedocument."
	decl  = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func esc(s string) string { return escaper.Replace(s) }

// png is a grey RGB PNG of the given size (the chunk layout of the PNG specification, W3C 2003, section 5).
func png(width, height int) []byte {
	chunk := func(typ string, data []byte) []byte {
		c := append([]byte(typ), data...)
		out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
		out = append(out, c...)
		return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(c))
	}
	var raw bytes.Buffer
	z, _ := zlib.NewWriterLevel(&raw, zlib.BestCompression)
	row := append([]byte{0}, bytes.Repeat([]byte{0x80, 0x80, 0x80}, width)...)
	for range height {
		_, _ = z.Write(row)
	}
	_ = z.Close()
	ihdr := binary.BigEndian.AppendUint32(nil, uint32(width))
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(height))
	ihdr = append(ihdr, 8, 2, 0, 0, 0)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, chunk("IHDR", ihdr)...)
	out = append(out, chunk("IDAT", raw.Bytes())...)
	return append(out, chunk("IEND", nil)...)
}

type part struct {
	name string
	data []byte
}

func textPart(name, data string) part { return part{name, []byte(data)} }

// pack is a ZIP of the parts in the order given, deflated, with a fixed date so the same generator gives the same
// bytes.
func pack(parts []part) []byte {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, p := range parts {
		f, err := w.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			panic(err)
		}
		if _, err := f.Write(p.data); err != nil {
			panic(err)
		}
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

type rel struct{ id, typ, target string }

func rels(items []rel) string {
	var b strings.Builder
	b.WriteString(decl + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, r := range items {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s%s" Target="%s"/>`, r.id, relT, r.typ, r.target)
	}
	b.WriteString("</Relationships>")
	return b.String()
}

type override struct{ name, contentType string }

func types(overrides []override) string {
	var b strings.Builder
	b.WriteString(decl + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>`)
	for _, o := range overrides {
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, o.name, o.contentType)
	}
	b.WriteString("</Types>")
	return b.String()
}

var wordNS = fmt.Sprintf(`xmlns:w="%s" xmlns:r="%s" xmlns:wp="%s" xmlns:a="%s" xmlns:mc="%s" xmlns:wps="%s"`, nsW, nsR, nsWP, nsA, nsMC, nsWPS)

// bold is the text of a bold run.
type bold string

func run(text string, b bool) string {
	rpr := ""
	if b {
		rpr = "<w:rPr><w:b/></w:rPr>"
	}
	return fmt.Sprintf(`<w:r>%s<w:t xml:space="preserve">%s</w:t></w:r>`, rpr, esc(text))
}

// para is a paragraph of runs: a string is one plain run, unless it starts with "<" and is markup put in as it is;
// a bold is a bold run.
func para(runs ...any) string {
	var b strings.Builder
	b.WriteString("<w:p>")
	for _, r := range runs {
		switch r := r.(type) {
		case bold:
			b.WriteString(run(string(r), true))
		case string:
			if strings.HasPrefix(r, "<") {
				b.WriteString(r)
			} else {
				b.WriteString(run(r, false))
			}
		}
	}
	b.WriteString("</w:p>")
	return b.String()
}

// table is a table whose cells hold one paragraph of text each.
func table(rows [][]string) string {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	var b strings.Builder
	b.WriteString("<w:tbl><w:tblPr/><w:tblGrid>" + strings.Repeat("<w:gridCol/>", cols) + "</w:tblGrid>")
	for _, r := range rows {
		b.WriteString("<w:tr>")
		for _, c := range r {
			b.WriteString("<w:tc>" + para(c) + "</w:tc>")
		}
		b.WriteString("</w:tr>")
	}
	b.WriteString("</w:tbl>")
	return b.String()
}

// story is a header or footer of a Word document: kind is header or footer, inner the markup inside its root.
type story struct{ kind, name, inner string }

type docOpts struct {
	stories     []story
	extra       []part
	declaration string
}

// docx is a Word document whose w:body holds body.
func docx(body string, o docOpts) []byte {
	overrides := []override{{"/word/document.xml", ox + "wordprocessingml.document.main+xml"}}
	var docRels []rel
	var parts []part
	for i, s := range o.stories {
		root := map[string]string{"header": "hdr", "footer": "ftr"}[s.kind]
		overrides = append(overrides, override{"/word/" + s.name, ox + "wordprocessingml." + s.kind + "+xml"})
		docRels = append(docRels, rel{"rId" + strconv.Itoa(i+1), s.kind, s.name})
		parts = append(parts, textPart("word/"+s.name, fmt.Sprintf("%s<w:%s %s>%s</w:%s>", decl, root, wordNS, s.inner, root)))
	}
	out := []part{
		textPart("[Content_Types].xml", types(overrides)),
		textPart("_rels/.rels", rels([]rel{{"rId1", "officeDocument", "word/document.xml"}})),
		textPart("word/document.xml", fmt.Sprintf("%s%s<w:document %s><w:body>%s<w:sectPr/></w:body></w:document>", decl, o.declaration, wordNS, body)),
	}
	if len(docRels) > 0 {
		out = append(out, textPart("word/_rels/document.xml.rels", rels(docRels)))
	}
	return pack(slices.Concat(out, parts, o.extra))
}

// Cell values: a string is an inline string, an int a number.
type (
	formula string
	shared  int
	// sharedFormula is a shared formula: the master cell has the text and the range, the others neither.
	sharedFormula struct {
		si        int
		text, ref string
	}
)

type cellSpec struct {
	ref   string
	value any
	style string
}

func c(ref string, value any) cellSpec { return cellSpec{ref, value, ""} }

func cell(x cellSpec) string {
	s := ""
	if x.style != "" {
		s = fmt.Sprintf(` s="%s"`, x.style)
	}
	switch v := x.value.(type) {
	case string:
		return fmt.Sprintf(`<c r="%s"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, x.ref, s, esc(v))
	case formula:
		return fmt.Sprintf(`<c r="%s"%s><f>%s</f><v>0</v></c>`, x.ref, s, esc(string(v)))
	case shared:
		return fmt.Sprintf(`<c r="%s"%s t="s"><v>%d</v></c>`, x.ref, s, v)
	case sharedFormula:
		r := ""
		if v.ref != "" {
			r = fmt.Sprintf(` ref="%s"`, v.ref)
		}
		return fmt.Sprintf(`<c r="%s"%s><f t="shared" si="%d"%s>%s</f><v>0</v></c>`, x.ref, s, v.si, r, esc(v.text))
	case int:
		return fmt.Sprintf(`<c r="%s"%s><v>%d</v></c>`, x.ref, s, v)
	}
	panic(fmt.Sprintf("cell value %#v", x.value))
}

// sheet is a worksheet: rows maps a row number to its cells; after is the markup that follows sheetData
// (mergeCells, conditionalFormatting, dataValidations, tableParts...).
func sheet(rows map[int][]cellSpec, after, dimension string) string {
	dim := ""
	if dimension != "" {
		dim = fmt.Sprintf(`<dimension ref="%s"/>`, dimension)
	}
	var b strings.Builder
	for _, n := range slices.Sorted(maps.Keys(rows)) {
		fmt.Fprintf(&b, `<row r="%d">`, n)
		for _, x := range rows[n] {
			b.WriteString(cell(x))
		}
		b.WriteString("</row>")
	}
	return fmt.Sprintf(`%s<worksheet xmlns="%s" xmlns:r="%s">%s<sheetData>%s</sheetData>%s</worksheet>`, decl, nsS, nsR, dim, b.String(), after)
}

type namedSheet struct{ name, xml string }

type extraPart struct{ name, contentType, data string }

// sheetRels are a sheet's relationships and the parts they lead to.
type sheetRels struct {
	rels  []rel
	parts []extraPart
}

type bookOpts struct {
	sst       []string
	names     string
	calcChain bool
	sheetRels map[int]sheetRels
}

// xlsx is a workbook of the sheets in order; sst holds the shared strings as rich-string markup inside si, names
// the definedNames markup.
func xlsx(sheets []namedSheet, o bookOpts) []byte {
	overrides := []override{{"/xl/workbook.xml", ox + "spreadsheetml.sheet.main+xml"}}
	var wbRels []rel
	var parts []part
	var entries strings.Builder
	for i, s := range sheets {
		n := strconv.Itoa(i + 1)
		overrides = append(overrides, override{"/xl/worksheets/sheet" + n + ".xml", ox + "spreadsheetml.worksheet+xml"})
		wbRels = append(wbRels, rel{"rId" + n, "worksheet", "worksheets/sheet" + n + ".xml"})
		fmt.Fprintf(&entries, `<sheet name="%s" sheetId="%s" r:id="rId%s"/>`, esc(s.name), n, n)
		parts = append(parts, textPart("xl/worksheets/sheet"+n+".xml", s.xml))
		if sr, ok := o.sheetRels[i]; ok {
			parts = append(parts, textPart("xl/worksheets/_rels/sheet"+n+".xml.rels", rels(sr.rels)))
			for _, p := range sr.parts {
				overrides = append(overrides, override{"/" + p.name, p.contentType})
				parts = append(parts, textPart(p.name, p.data))
			}
		}
	}
	if len(o.sst) > 0 {
		overrides = append(overrides, override{"/xl/sharedStrings.xml", ox + "spreadsheetml.sharedStrings+xml"})
		wbRels = append(wbRels, rel{"rIdS", "sharedStrings", "sharedStrings.xml"})
		parts = append(parts, textPart("xl/sharedStrings.xml", fmt.Sprintf(`%s<sst xmlns="%s" count="%d" uniqueCount="%d"><si>%s</si></sst>`,
			decl, nsS, len(o.sst), len(o.sst), strings.Join(o.sst, "</si><si>"))))
	}
	if o.calcChain {
		overrides = append(overrides, override{"/xl/calcChain.xml", ox + "spreadsheetml.calcChain+xml"})
		wbRels = append(wbRels, rel{"rIdC", "calcChain", "calcChain.xml"})
		parts = append(parts, textPart("xl/calcChain.xml", fmt.Sprintf(`%s<calcChain xmlns="%s"><c r="D3" i="1"/></calcChain>`, decl, nsS)))
	}
	dn := ""
	if o.names != "" {
		dn = "<definedNames>" + o.names + "</definedNames>"
	}
	wb := fmt.Sprintf(`%s<workbook xmlns="%s" xmlns:r="%s"><sheets>%s</sheets>%s<calcPr calcId="191029"/></workbook>`, decl, nsS, nsR, entries.String(), dn)
	return pack(slices.Concat([]part{
		textPart("[Content_Types].xml", types(overrides)),
		textPart("_rels/.rels", rels([]rel{{"rId1", "officeDocument", "xl/workbook.xml"}})),
		textPart("xl/workbook.xml", wb),
		textPart("xl/_rels/workbook.xml.rels", rels(wbRels)),
	}, parts))
}

var pptNS = fmt.Sprintf(`xmlns:a="%s" xmlns:r="%s" xmlns:p="%s"`, nsA, nsR, nsP)

// dpara is a DrawingML paragraph of runs: a string is a plain run, a bold a bold run.
func dpara(runs ...any) string {
	var b strings.Builder
	b.WriteString("<a:p>")
	for _, r := range runs {
		text, bo := "", ""
		switch r := r.(type) {
		case string:
			text = r
		case bold:
			text, bo = string(r), ` b="1"`
		}
		fmt.Fprintf(&b, `<a:r><a:rPr lang="en-US"%s/><a:t>%s</a:t></a:r>`, bo, esc(text))
	}
	b.WriteString("</a:p>")
	return b.String()
}

type xfrm struct{ x, y, cx, cy int }

var square = &xfrm{0, 0, 100, 100}

// shape is a text shape of paragraphs, each the runs of a dpara; a nil position leaves it to the layout, as a
// placeholder (ph, the attributes of p:ph in order) does.
func shape(id int, paras [][]any, pos *xfrm, ph ...[2]string) string {
	var body strings.Builder
	for _, p := range paras {
		body.WriteString(dpara(p...))
	}
	nv := "<p:nvPr/>"
	if len(ph) > 0 {
		attrs := make([]string, len(ph))
		for i, a := range ph {
			attrs[i] = fmt.Sprintf(`%s="%s"`, a[0], a[1])
		}
		nv = "<p:nvPr><p:ph " + strings.Join(attrs, " ") + "/></p:nvPr>"
	}
	sp := "<p:spPr/>"
	if pos != nil {
		sp = fmt.Sprintf(`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr>`, pos.x, pos.y, pos.cx, pos.cy)
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Shape %d"/><p:cNvSpPr/>%s</p:nvSpPr>%s<p:txBody><a:bodyPr/><a:lstStyle/>%s</p:txBody></p:sp>`,
		id, id, nv, sp, body.String())
}

func ptable(id int, rows [][]string) string {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="%d" name="Table %d"/><p:cNvGraphicFramePr/><p:nvPr/>`+
		`</p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="100" cy="100"/></p:xfrm><a:graphic>`+
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblGrid>`, id, id)
	b.WriteString(strings.Repeat(`<a:gridCol w="50"/>`, cols) + "</a:tblGrid>")
	for _, r := range rows {
		b.WriteString(`<a:tr h="10">`)
		for _, x := range r {
			b.WriteString("<a:tc><a:txBody><a:bodyPr/>" + dpara(x) + "</a:txBody></a:tc>")
		}
		b.WriteString("</a:tr>")
	}
	b.WriteString("</a:tbl></a:graphicData></a:graphic></p:graphicFrame>")
	return b.String()
}

func slideXML(root string, shapes []string) string {
	return fmt.Sprintf(`%s<p:%s %s><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/>`+
		`</p:nvGrpSpPr><p:grpSpPr/>%s</p:spTree></p:cSld></p:%s>`, decl, root, pptNS, strings.Join(shapes, ""), root)
}

// slide is a slide's shapes and its notes page's shapes, nil for no notes page.
type slide struct{ shapes, notes []string }

func pptx(slides []slide) []byte {
	overrides := []override{{"/ppt/presentation.xml", ox + "presentationml.presentation.main+xml"}}
	var presRels []rel
	var parts []part
	var ids strings.Builder
	for i, s := range slides {
		n := strconv.Itoa(i + 1)
		overrides = append(overrides, override{"/ppt/slides/slide" + n + ".xml", ox + "presentationml.slide+xml"})
		presRels = append(presRels, rel{"rId" + n, "slide", "slides/slide" + n + ".xml"})
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId%s"/>`, 256+i, n)
		parts = append(parts, textPart("ppt/slides/slide"+n+".xml", slideXML("sld", s.shapes)))
		if s.notes != nil {
			overrides = append(overrides, override{"/ppt/notesSlides/notesSlide" + n + ".xml", ox + "presentationml.notesSlide+xml"})
			parts = append(parts,
				textPart("ppt/slides/_rels/slide"+n+".xml.rels", rels([]rel{{"rId1", "notesSlide", "../notesSlides/notesSlide" + n + ".xml"}})),
				textPart("ppt/notesSlides/notesSlide"+n+".xml", slideXML("notes", s.notes)))
		}
	}
	pres := fmt.Sprintf(`%s<p:presentation %s><p:sldIdLst>%s</p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`, decl, pptNS, ids.String())
	return pack(slices.Concat([]part{
		textPart("[Content_Types].xml", types(overrides)),
		textPart("_rels/.rels", rels([]rel{{"rId1", "officeDocument", "ppt/presentation.xml"}})),
		textPart("ppt/presentation.xml", pres),
		textPart("ppt/_rels/presentation.xml.rels", rels(presRels)),
	}, parts))
}
