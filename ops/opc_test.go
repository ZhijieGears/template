package ops

import (
	"archive/zip"
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

type zpart struct {
	name   string
	data   []byte
	stored bool
}

func zipOf(t *testing.T, parts ...zpart) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, p := range parts {
		m := zip.Deflate
		if p.stored {
			m = zip.Store
		}
		f, err := w.CreateHeader(&zip.FileHeader{Name: p.name, Method: m})
		if err == nil {
			_, err = f.Write(p.data)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const typesXML = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
	`<Default Extension="PNG" ContentType="image/png"/><Override PartName="/Word/Doc.xml" ContentType="` + ox + `wordprocessingml.document.main+xml"/></Types>`

const ox = "application/vnd.openxmlformats-officedocument."

func ctPart() zpart { return zpart{name: "[Content_Types].xml", data: []byte(typesXML)} }

func problemOf(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var fe *FileError
	if !errors.As(err, &fe) {
		t.Fatalf("not a file error: %v", err)
	}
	if !strings.HasPrefix(fe.Error(), string(fe.Problem)+": ") || fe.Detail == "" {
		t.Errorf("error text %q", fe.Error())
	}
	return string(fe.Problem)
}

func TestPackageLimitsHoldAtTheirValue(t *testing.T) {
	big := bytes.Repeat([]byte{1}, ratioGrace+1)
	zeros := make([]byte, ratioGrace)
	data := zipOf(t, ctPart(), zpart{name: "a.bin", data: []byte("abc")})
	declared := uint64(len(typesXML) + 3)
	for _, c := range []struct {
		name  string
		data  []byte
		l     func(*Limits)
		wants string
	}{
		{"file at the limit", data, func(l *Limits) { l.FileBytes = int64(len(data)) }, ""},
		{"file past the limit", data, func(l *Limits) { l.FileBytes = int64(len(data)) - 1 }, "too_large"},
		{"parts at the limit", data, func(l *Limits) { l.Parts = 2 }, ""},
		{"parts past the limit", data, func(l *Limits) { l.Parts = 1 }, "too_many_parts"},
		{"declared at the limit", data, func(l *Limits) { l.UnpackedBytes = declared }, ""},
		{"declared past the limit", data, func(l *Limits) { l.UnpackedBytes = declared - 1 }, "too_large"},
		{"stored part past the grace at ratio 1", zipOf(t, ctPart(), zpart{name: "s.bin", data: big, stored: true}), func(l *Limits) { l.Ratio = 1 }, ""},
		{"deflated part at the grace", zipOf(t, ctPart(), zpart{name: "z.bin", data: zeros}), func(l *Limits) { l.Ratio = 1 }, ""},
		{"deflated part past the grace", zipOf(t, ctPart(), zpart{name: "z.bin", data: append(zeros, 0)}), func(l *Limits) { l.Ratio = 1 }, "ratio"},
		{"small parts may inflate any amount", zipOf(t, ctPart(), zpart{name: "z.bin", data: make([]byte, 100000)}), func(l *Limits) { l.Ratio = 1 }, ""},
	} {
		l := DefaultLimits()
		c.l(&l)
		_, err := OpenPackage(c.data, l)
		if got := problemOf(t, err); got != c.wants {
			t.Errorf("%s: %q, want %q", c.name, got, c.wants)
		}
	}
}

func TestInflatingCountsEveryRead(t *testing.T) {
	data := zipOf(t, ctPart(), zpart{name: "a.bin", data: []byte("abcdef")})
	l := DefaultLimits()
	l.UnpackedBytes = uint64(len(typesXML) + 6)
	p, err := OpenPackage(data, l)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := p.Read("/A.BIN"); err != nil || string(b) != "abcdef" {
		t.Fatalf("first read: %q %v", b, err)
	}
	if _, err := p.Read("/a.bin"); problemOf(t, err) != "too_large" {
		t.Errorf("second read: %v", err)
	}
	if _, err := p.Read("/none"); problemOf(t, err) != "malformed" {
		t.Errorf("missing part: %v", err)
	}
}

// ISO/IEC 29500-2 6.2.2.
func TestPartNames(t *testing.T) {
	for name, want := range map[string]bool{
		"a/b.xml": true, "a/": true, "": false, `a\b`: false, "a\x00b": false, "/a": false,
		"a//b": false, "a/./b": false, "a/../b": false, "a/b.": false, "./a": false,
	} {
		if got := validPartName(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
	data := zipOf(t, ctPart(), zpart{name: "a/b.xml"}, zpart{name: "c/"})
	p, err := OpenPackage(data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Parts(); !slices.Equal(got, []string{"/[Content_Types].xml", "/a/b.xml"}) {
		t.Errorf("parts %v", got)
	}
}

func relsXML(rels ...string) []byte {
	return []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + strings.Join(rels, "") + `</Relationships>`)
}

func TestMainPart(t *testing.T) {
	doc := zpart{name: "Word/Doc.xml", data: []byte("<w/>")}
	for _, c := range []struct {
		name  string
		rels  []string
		main  string
		kind  Kind
		wants string
	}{
		{"officeDocument", []string{`<Relationship Id="r1" Type="http://x/officeDocument" Target="Word/Doc.xml"/>`}, "/Word/Doc.xml", KindWord, ""},
		{"document", []string{`<Relationship Id="r1" Type="http://x/document" Target="/Word/Doc.xml"/>`}, "/Word/Doc.xml", KindWord, ""},
		{"an external main part is skipped", []string{
			`<Relationship Id="r0" Type="http://x/officeDocument" Target="https://example.com/x" TargetMode="External"/>`,
			`<Relationship Id="r1" Type="http://x/officeDocument" Target="Word/Doc.xml"/>`,
		}, "/Word/Doc.xml", KindWord, ""},
		{"missing", []string{`<Relationship Id="r1" Type="http://x/officeDocument" Target="nope.xml"/>`}, "", KindOther, "malformed"},
		{"none", []string{`<Relationship Id="r1" Type="http://x/thumbnail" Target="Word/Doc.xml"/>`}, "", KindOther, "malformed"},
	} {
		p, err := OpenPackage(zipOf(t, ctPart(), zpart{name: "_rels/.rels", data: relsXML(c.rels...)}, doc), DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		main, kind, err := p.Main()
		if main != c.main || kind != c.kind || problemOf(t, err) != c.wants {
			t.Errorf("%s: %s %v %v", c.name, main, kind, err)
		}
	}
}

func TestRelsByKindSkipsExternalTargets(t *testing.T) {
	p, err := OpenPackage(zipOf(t, ctPart(), zpart{name: "w/_rels/d.xml.rels", data: relsXML(
		`<Relationship Id="r1" Type="http://x/image" Target="media/a.png"/>`,
		`<Relationship Id="r2" Type="http://x/image" Target="https://example.com/b.png" TargetMode="External"/>`,
		`<Relationship Id="r3" Type="http://x/hyperlink" Target="c.xml"/>`,
	)}), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	rels, err := p.RelsByKind("/w/d.xml", "image")
	if err != nil || len(rels) != 1 || rels[0].Part != "/w/media/a.png" {
		t.Errorf("%+v %v", rels, err)
	}
	if ct := p.ContentType("/w/media/a.png"); ct != "image/png" {
		t.Errorf("default content type %q", ct)
	}
	if ct := p.ContentType("/w/x.gif"); ct != "" {
		t.Errorf("unknown content type %q", ct)
	}
}

// ISO/IEC 29500-2 9.3.5: targets are relative to the source part's folder; a fragment names no other part.
func TestRelationshipTargets(t *testing.T) {
	for _, c := range []struct{ source, target, part string }{
		{"/word/document.xml", "media/a.png", "/word/media/a.png"},
		{"/word/document.xml", "../customXml/item1.xml", "/customXml/item1.xml"},
		{"/word/document.xml", "/x/y.xml", "/x/y.xml"},
		{"/word/document.xml", "#bookmark", "/word"},
		{"/word/document.xml", "a.xml#b", "/word/a.xml"},
		{"/", "word/document.xml", "/word/document.xml"},
	} {
		if got := resolve(c.source, c.target); got != c.part {
			t.Errorf("resolve(%s, %s) = %s, want %s", c.source, c.target, got, c.part)
		}
	}
	for _, c := range []struct{ source, part, target string }{
		{"/xl/worksheets/sheet1.xml", "/xl/drawings/drawing1.xml", "../drawings/drawing1.xml"},
		{"/xl/worksheets/sheet1.xml", "/xl/worksheets/sheet2.xml", "sheet2.xml"},
		{"/xl/workbook.xml", "/xl/worksheets/sheet1.xml", "worksheets/sheet1.xml"},
		{"/a.xml", "/b/c.xml", "b/c.xml"},
		{"/x/a.xml", "/x", "../x"},
		{"/a/b/c.xml", "/a/d/e.xml", "../d/e.xml"},
	} {
		if got := relTarget(c.source, c.part); got != c.target {
			t.Errorf("relTarget(%s, %s) = %s, want %s", c.source, c.part, got, c.target)
		}
		if back := resolve(c.source, relTarget(c.source, c.part)); back != c.part {
			t.Errorf("round trip of %s from %s: %s", c.part, c.source, back)
		}
	}
}

func TestContentTypesAddDefaultOnce(t *testing.T) {
	ct, err := parseContentTypes([]byte(typesXML))
	if err != nil {
		t.Fatal(err)
	}
	ct.addDefault("png", "image/x")
	ct.addDefault("JPEG", "image/jpeg")
	if len(ct.defaults) != 2 || ct.of("/a.jpeg") != "image/jpeg" || ct.of("/a.png") != "image/png" {
		t.Errorf("defaults %v", ct.defaults)
	}
}
