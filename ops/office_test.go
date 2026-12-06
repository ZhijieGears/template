package ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"
)

const wNS = `xmlns:w="` + NsW + `" xmlns:r="` + NsR + `" xmlns:wp="` + NsWP + `" xmlns:a="` + NsA + `" xmlns:mc="` + NsMC + `"`

type renderer interface {
	render(ctx context.Context, data map[string]any, l Limits) ([]byte, error)
}

// unzipped gives every part of a package by its part name.
func unzipped(t *testing.T, b []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		d, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		out["/"+f.Name] = string(d)
	}
	return out
}

func filled[T renderer](t *testing.T, compile func([]byte, Limits) (T, error), file []byte, data map[string]any) map[string]string {
	t.Helper()
	tpl, err := compile(file, DefaultLimits())
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	b, err := tpl.render(context.Background(), data, DefaultLimits())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return unzipped(t, b)
}

// wordFile is a Word package whose document body is body; stories are header parts by name, with their markup
// inside w:hdr.
func wordFile(t *testing.T, relType, body string, headers ...string) []byte {
	t.Helper()
	ct := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="` + ox + `wordprocessingml.document.main+xml"/></Types>`
	parts := []zpart{
		{name: "[Content_Types].xml", data: []byte(ct)},
		{name: "_rels/.rels", data: relsXML(`<Relationship Id="rId1" Type="` + relType + `officeDocument" Target="word/document.xml"/>`)},
		{name: "word/document.xml", data: []byte(`<w:document ` + wNS + `><w:body>` + body + `</w:body></w:document>`)},
	}
	var rels []string
	for i, h := range headers {
		name := "header" + string(rune('1'+i)) + ".xml"
		rels = append(rels, `<Relationship Id="rH`+string(rune('1'+i))+`" Type="`+relType+`header" Target="`+name+`"/>`)
		parts = append(parts, zpart{name: "word/" + name, data: []byte(`<w:hdr ` + wNS + `>` + h + `</w:hdr>`)})
	}
	if len(rels) > 0 {
		parts = append(parts, zpart{name: "word/_rels/document.xml.rels", data: relsXML(rels...)})
	}
	return zipOf(t, parts...)
}

const transitional = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"

func p(runs ...string) string { return "<w:p>" + strings.Join(runs, "") + "</w:p>" }

func r(text string) string { return `<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r>` }

func pngData(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.Gray{Y: 1})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestPicturesInStoriesShareOneIDSequence(t *testing.T) {
	pic := map[string]any{"data": pngData(t, 2, 1)}
	file := wordFile(t, transitional, p(r("{{%a}}"))+p(`<w:r><w:drawing><wp:inline><wp:docPr id="5" name="x"/><wp:docPr id="n" name="y"/></wp:inline></w:drawing></w:r>`), p(r("{{%a}}")))
	parts := filled(t, compileDocx, file, map[string]any{"a": pic})
	if doc := parts["/word/document.xml"]; !strings.Contains(doc, `<wp:docPr id="6"`) {
		t.Errorf("body: %s", doc)
	}
	if h := parts["/word/header1.xml"]; !strings.Contains(h, `<wp:docPr id="7"`) {
		t.Errorf("header: %s", h)
	}
	if rels := parts["/word/_rels/document.xml.rels"]; !strings.Contains(rels, `Type="`+transitional+`image"`) {
		t.Errorf("relationships: %s", rels)
	}
}

// ISO/IEC 29500-1 strict packages use the relationship types under http://purl.oclc.org/ooxml/.
func TestStrictWordPackagesGetStrictImageRelationships(t *testing.T) {
	const strict = "http://purl.oclc.org/ooxml/officeDocument/relationships/"
	file := wordFile(t, strict, p(r("{{%a}}")))
	parts := filled(t, compileDocx, file, map[string]any{"a": map[string]any{"data": pngData(t, 2, 1)}})
	if rels := parts["/word/_rels/document.xml.rels"]; !strings.Contains(rels, `Type="`+strict+`image"`) {
		t.Errorf("relationships: %s", rels)
	}
}

func TestSplitRunKeepsItsOtherChildrenOnce(t *testing.T) {
	file := wordFile(t, transitional, p(`<w:r><w:rPr><w:i/></w:rPr><w:tab/><w:t>A{{x}}B</w:t><w:br/></w:r>`))
	doc := filled(t, compileDocx, file, map[string]any{"x": "1\t2\n3"})["/word/document.xml"]
	want := `<w:p><w:r><w:rPr><w:i/></w:rPr><w:tab/><w:t xml:space="preserve">A</w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t xml:space="preserve">1</w:t>` +
		`<w:tab/><w:t xml:space="preserve">2</w:t><w:br/><w:t xml:space="preserve">3</w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t xml:space="preserve">B</w:t><w:br/></w:r></w:p>`
	if !strings.Contains(doc, want) {
		t.Errorf("got  %s\nwant %s", doc, want)
	}
}

// A text box holds paragraphs of its own (ISO/IEC 29500-1 17.17.1 txbxContent): their text is not part of the
// paragraph that holds the drawing.
func TestTextBoxParagraphsAreTheirOwn(t *testing.T) {
	box := `<w:r><w:drawing><wp:inline><a:graphic><a:graphicData><w:txbxContent>` + p(r("{{"), r("b}}")) + `</w:txbxContent></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`
	file := wordFile(t, transitional, p(r("{{a"), box, r("}}")))
	doc := filled(t, compileDocx, file, map[string]any{"a": "A", "b": "B"})["/word/document.xml"]
	if !strings.Contains(doc, `<w:txbxContent><w:p><w:r><w:t xml:space="preserve">B</w:t></w:r>`) || !strings.Contains(doc, `<w:t xml:space="preserve">A</w:t>`) {
		t.Errorf("got %s", doc)
	}
}

func TestSectionParagraphsWithOtherTextStay(t *testing.T) {
	file := wordFile(t, transitional, p(r("Intro {{#a}}"))+p(r("Body"))+p(r("{{/a}} outro")))
	doc := filled(t, compileDocx, file, map[string]any{"a": true})["/word/document.xml"]
	if strings.Count(doc, "<w:p>") != 3 || !strings.Contains(doc, "Intro ") || !strings.Contains(doc, " outro") {
		t.Errorf("shown: %s", doc)
	}
	doc = filled(t, compileDocx, file, map[string]any{"a": false})["/word/document.xml"]
	if strings.Contains(doc, "<w:p>") {
		t.Errorf("hidden: %s", doc)
	}
}

func TestRepeatedRowKeepsAParagraphInEveryCell(t *testing.T) {
	row := `<w:tr><w:tc>` + p(r("{{#rows}}")) + `</w:tc><w:tc>` + p(r("{{.}}{{/rows}}")) + `</w:tc></w:tr>`
	file := wordFile(t, transitional, `<w:tbl>`+row+`</w:tbl>`)
	doc := filled(t, compileDocx, file, map[string]any{"rows": []any{"x", "y"}})["/word/document.xml"]
	if n := strings.Count(doc, "<w:tc><w:p>"); n != 4 {
		t.Errorf("%d cells with a paragraph: %s", n, doc)
	}
}

func TestSectionAcrossFootnotesIsAProblem(t *testing.T) {
	ct := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="` + ox + `wordprocessingml.document.main+xml"/></Types>`
	notes := `<w:footnotes ` + wNS + `><w:footnote w:id="1">` + p(r("{{#a}}")) + `</w:footnote><w:footnote w:id="2">` + p(r("{{/a}}")) + `</w:footnote></w:footnotes>`
	file := zipOf(t, zpart{name: "[Content_Types].xml", data: []byte(ct)},
		zpart{name: "_rels/.rels", data: relsXML(`<Relationship Id="rId1" Type="` + transitional + `officeDocument" Target="word/document.xml"/>`)},
		zpart{name: "word/document.xml", data: []byte(`<w:document ` + wNS + `><w:body>` + p(r("x")) + `</w:body></w:document>`)},
		zpart{name: "word/_rels/document.xml.rels", data: relsXML(`<Relationship Id="rId1" Type="` + transitional + `footnotes" Target="footnotes.xml"/>`)},
		zpart{name: "word/footnotes.xml", data: []byte(notes)})
	_, err := compileDocx(file, DefaultLimits())
	var re *RenderError
	if !errors.As(err, &re) || re.Code != ProblemSection || re.Part != "/word/footnotes.xml" || re.Tag != "{{#a}}" {
		t.Errorf("got %v", err)
	}
}

func TestStoriesOnlyFromInternalRelationshipsToPartsThatExist(t *testing.T) {
	file := zipOf(t, ctPart(), zpart{name: "w/_rels/d.xml.rels", data: relsXML(
		`<Relationship Id="r1" Type="http://x/header" Target="h1.xml"/>`,
		`<Relationship Id="r2" Type="http://x/header" Target="missing.xml"/>`,
		`<Relationship Id="r3" Type="http://x/header" Target="https://example.com/h.xml" TargetMode="External"/>`,
		`<Relationship Id="r4" Type="http://x/image" Target="h1.xml"/>`,
	)}, zpart{name: "w/h1.xml"})
	pkg, err := OpenPackage(file, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	names, err := storyNames(pkg, "/w/d.xml", "header", "footer")
	if err != nil || strings.Join(names, " ") != "/w/d.xml /w/h1.xml" {
		t.Errorf("%v %v", names, err)
	}
}

func TestInPartNamesThePartOnce(t *testing.T) {
	fe := &FileError{Problem: ProblemMalformed, Detail: "x"}
	if got := inPart(fe, "/a"); got != fe {
		t.Errorf("file error changed: %v", got)
	}
	var re *RenderError
	if errors.As(inPart(&RenderError{Code: ProblemTag, Part: "/b"}, "/a"), &re); re.Part != "/b" {
		t.Errorf("part %s", re.Part)
	}
	if errors.As(inPart(&RenderError{Code: ProblemTag}, "/a"), &re); re.Part != "/a" {
		t.Errorf("part %s", re.Part)
	}
}

func TestPictureSizes(t *testing.T) {
	tg := &tag{Text: "{{%p}}"}
	data := pngData(t, 4, 2)
	for _, c := range []struct {
		width, height any
		cx, cy        int64
		bad           bool
	}{
		{nil, nil, 1, 2, false},
		{json.Number("8"), nil, 8 * emuPerPixel, 4 * emuPerPixel, false},
		{nil, json.Number("6"), 12 * emuPerPixel, 6 * emuPerPixel, false},
		{json.Number("3"), json.Number("5"), 3 * emuPerPixel, 5 * emuPerPixel, false},
		{json.Number("1"), json.Number("100000"), emuPerPixel, 100000 * emuPerPixel, false},
		{json.Number("0"), nil, 0, 0, true},
		{nil, json.Number("100001"), 0, 0, true},
		{json.Number("1.5"), nil, 0, 0, true},
		{"3", nil, 0, 0, true},
	} {
		m := map[string]any{"data": data}
		if c.width != nil {
			m["width"] = c.width
		}
		if c.height != nil {
			m["height"] = c.height
		}
		pic, err := pictureOf(tg, m)
		if c.bad {
			if err == nil {
				t.Errorf("%v x %v accepted", c.width, c.height)
			}
			continue
		}
		if err != nil {
			t.Errorf("%v x %v: %v", c.width, c.height, err)
			continue
		}
		if cx, cy := pic.size(1, 2); cx != c.cx || cy != c.cy {
			t.Errorf("%v x %v: %d x %d, want %d x %d", c.width, c.height, cx, cy, c.cx, c.cy)
		}
	}
}

// A GIF header may give a zero width or height (GIF89a, the logical screen descriptor); image.DecodeConfig of Go
// 1.27.4 reads it without complaint.
func TestPictureWithoutPixelsIsAProblem(t *testing.T) {
	tg := &tag{Text: "{{%p}}"}
	for _, c := range []struct {
		gif string
		ok  bool
	}{{"\x00\x00\x05\x00", false}, {"\x05\x00\x00\x00", false}, {"\x01\x00\x01\x00", true}} {
		g := base64.StdEncoding.EncodeToString([]byte("GIF89a" + c.gif + "\x00\x00\x00;"))
		if _, err := pictureOf(tg, map[string]any{"data": g}); (err == nil) != c.ok {
			t.Errorf("%q: %v", c.gif, err)
		}
	}
}
