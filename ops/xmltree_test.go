package ops

import (
	"errors"
	"testing"
	"unicode/utf16"
)

func mustParse(t *testing.T, s string) *Node {
	t.Helper()
	doc, err := ParseXML([]byte(s))
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return doc
}

func TestUntouchedXMLWritesItsOwnBytes(t *testing.T) {
	for _, s := range []string{
		`<?xml version="1.0"?>` + "\n" + `<a x='1'><!-- c --><b></b><c  y="2" /><d>t &amp; u</d><?pi x?></a>`,
		`<a><b/></a>`,
	} {
		if got := string(mustParse(t, s).Bytes()); got != s {
			t.Errorf("got  %s\nwant %s", got, s)
		}
	}
}

func TestChangedElementsAreWrittenAgain(t *testing.T) {
	doc := mustParse(t, `<a><b x="1"></b><c/><d>x</d><e/></a>`)
	r := doc.Root()
	b, c, d, e := r.Elems()[0], r.Elems()[1], r.Elems()[2], r.Elems()[3]
	b.SetAttr("", "y", "", "<\"&>\n\r\t")
	b.SetAttr("", "x", "", "2")
	c.Append(NewText("a<b"))
	d.Children = nil
	if n := e.RemoveAttrs(func(Attr) bool { return true }); n != 0 {
		t.Errorf("removed %d from an element without attributes", n)
	}
	want := `<a><b x="2" y="&lt;&quot;&amp;&gt;&#10;&#13;&#9;"/><c>a&lt;b</c><d></d><e/></a>`
	if got := string(doc.Bytes()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestEmptiedNonEmptyElementKeepsItsOpenTag(t *testing.T) {
	doc := mustParse(t, `<a><b q="1">x</b></a>`)
	b := doc.Root().Elems()[0]
	b.Children = nil
	if got := string(doc.Bytes()); got != `<a><b q="1"></b></a>` {
		t.Errorf("got %s", got)
	}
	b.Append(NewElem("", "c", ""))
	if got := string(doc.Bytes()); got != `<a><b q="1"><c/></b></a>` {
		t.Errorf("got %s", got)
	}
}

func TestSelfClosedElementGainsChildren(t *testing.T) {
	doc := mustParse(t, `<a><b q="1"/></a>`)
	doc.Root().Elems()[0].Append(NewText("x"))
	if got := string(doc.Bytes()); got != `<a><b q="1">x</b></a>` {
		t.Errorf("got %s", got)
	}
}

func TestNamespacesFollowTheirScope(t *testing.T) {
	doc := mustParse(t, `<r xmlns:w="A" xmlns="D"><w:x/><y xmlns:w="B"><w:x/><z/></y><w:x w:v="1" xmlns:q="Q" q:v="2"/><z/></r>`)
	var got []string
	doc.Walk(func(n *Node) bool {
		if n.Kind == ElemNode {
			got = append(got, n.Local+"="+n.Space)
		}
		return true
	})
	want := []string{"r=D", "x=A", "y=D", "x=B", "z=D", "x=A", "z=D"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v, want %v", got, want)
			break
		}
	}
	doc2 := mustParse(t, `<r xmlns="D"><y xmlns="E"><z/></y><z/></r>`)
	if got := doc2.Root().Elems()[1].Space; got != "D" {
		t.Errorf("a default namespace leaks out of its element: %s", got)
	}
	x := doc.Root().Elems()[2]
	if x.Attr("A", "v") != "1" || x.Attr("Q", "v") != "2" || x.Attr("", "v") != "" {
		t.Errorf("attributes %+v", x.Attrs)
	}
}

func TestStrictNamespacesReadAsTransitional(t *testing.T) {
	doc := mustParse(t, `<w:document xmlns:w="http://purl.oclc.org/ooxml/wordprocessingml/main"/>`)
	if !doc.Root().Is(NsW, "document") {
		t.Errorf("space %s", doc.Root().Space)
	}
}

func TestMalformedXML(t *testing.T) {
	for _, s := range []string{
		`<a><b></a></b>`,
		`<a/></a>`,
		`<w:a xmlns:w="x"></a>`,
		`<a xmlns:w="x"></w:a>`,
		`<a><b>`,
		`<!-- only a comment -->`,
		`<?xml version="1.0"?><!DOCTYPE a><a/>`,
	} {
		_, err := ParseXML([]byte(s))
		var fe *FileError
		if !errors.As(err, &fe) {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func utf16Bytes(s string, little bool) []byte {
	out := []byte{0xFE, 0xFF}
	if little {
		out = []byte{0xFF, 0xFE}
	}
	for _, u := range utf16.Encode([]rune(s)) {
		if little {
			out = append(out, byte(u), byte(u>>8))
		} else {
			out = append(out, byte(u>>8), byte(u))
		}
	}
	return out
}

// ISO/IEC 29500-2 8.1.4 allows parts in UTF-8 or UTF-16 with a byte order mark.
func TestUTF16PartsBecomeUTF8(t *testing.T) {
	for _, c := range []struct {
		in, want string
	}{
		{`<?xml version="1.0" encoding="UTF-16" standalone="yes"?><a>é€𝄞</a>`, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><a>é€𝄞</a>`},
		{`<?xml version='1.0' encoding='utf-16'?><a/>`, `<?xml version='1.0' encoding='UTF-8'?><a/>`},
		{`<?xml version="1.0"?><a/>`, `<?xml version="1.0"?><a/>`},
		{`<a>x</a>`, `<a>x</a>`},
	} {
		for _, little := range []bool{true, false} {
			b := utf16Bytes(c.in, little)
			doc, err := ParseXML(append(b, 0))
			if err != nil {
				t.Fatalf("%s (little endian %v): %v", c.in, little, err)
			}
			if got := string(doc.Bytes()); got != c.want {
				t.Errorf("little endian %v: got %s, want %s", little, got, c.want)
			}
		}
	}
	if got := string(mustParse(t, "\xEF\xBB\xBF<a/>").Bytes()); got != "<a/>" {
		t.Errorf("UTF-8 byte order mark: %q", got)
	}
	if _, err := ParseXML([]byte{0xFF}); err == nil {
		t.Error("one byte parsed")
	}
}

// ST_OnOff, ISO/IEC 29500-1 17.17.4.
func TestOnOff(t *testing.T) {
	doc := mustParse(t, `<w:r xmlns:w="`+NsW+`"><w:a/><w:b w:val="true"/><w:c w:val="1"/><w:d w:val="on"/>`+
		`<w:e w:val="false"/><w:f w:val="0"/><w:g w:val="off"/><w:h val="1"/><w:i w:val=""/><w:j val="0"/></w:r>`)
	r := doc.Root()
	for local, want := range map[string]bool{"a": true, "b": true, "c": true, "d": true, "e": false, "f": false, "g": false, "h": true, "i": true, "j": false, "missing": false} {
		if got := r.On(NsW, local); got != want {
			t.Errorf("%s: %v", local, got)
		}
	}
	if v, ok := r.Val(NsW, "missing"); v != "" || ok {
		t.Errorf("missing: %q %v", v, ok)
	}
	if v, ok := r.Val(NsW, "h"); v != "1" || !ok {
		t.Errorf("unprefixed val: %q %v", v, ok)
	}
}

func TestRemoveAttrsKeepsNamespaceDeclarations(t *testing.T) {
	doc := mustParse(t, `<a xmlns:x="X" x:space="1" space="2" b="3"/>`)
	r := doc.Root()
	if n := r.RemoveAttrs(func(a Attr) bool { return a.Local == "space" || a.Local == "x" }); n != 2 {
		t.Errorf("removed %d", n)
	}
	if got := string(doc.Bytes()); got != `<a xmlns:x="X" b="3"/>` {
		t.Errorf("got %s", got)
	}
}

func TestUnwrapMovesChildrenIntoPlace(t *testing.T) {
	doc := mustParse(t, `<a><x/><b><c/><d/></b><y/></a>`)
	b := doc.Root().Elems()[1]
	c := b.Elems()[0]
	b.Unwrap()
	if got := string(doc.Bytes()); got != `<a><x/><c/><d/><y/></a>` {
		t.Errorf("got %s", got)
	}
	if c.Parent != doc.Root() || b.Parent != nil || c.Index() != 1 {
		t.Errorf("parents not moved")
	}
	stray := NewElem("", "s", "")
	stray.Parent = doc.Root()
	if i := stray.Index(); i != -1 {
		t.Errorf("index of a node its parent does not hold: %d", i)
	}
	var none *Node
	if none.Is("", "a") {
		t.Error("nil node is an element")
	}
}

func TestOnlyAByteOrderMarkStartsUTF16(t *testing.T) {
	for _, c := range []struct {
		name     string
		in, want []byte
	}{
		{"a little-endian mark alone", []byte{0xFF, 0xFE}, []byte{}},
		{"0xFF without 0xFE after it", []byte{0xFF, 0x41}, []byte{0xFF, 0x41}},
		{"0xFE without 0xFF after it", []byte{0xFE, 0x41}, []byte{0xFE, 0x41}},
		{"one byte", []byte{0xFF}, []byte{0xFF}},
	} {
		if got := utf8XML(c.in); string(got) != string(c.want) {
			t.Errorf("%s: utf8XML(% x) = % x, want % x", c.name, c.in, got, c.want)
		}
	}
}

func TestRemovingNoAttributeKeepsTheElementsBytes(t *testing.T) {
	s := `<a x='1'  b="2"/>`
	doc := mustParse(t, s)
	if n := doc.Root().RemoveAttrs(func(Attr) bool { return false }); n != 0 {
		t.Errorf("removed %d", n)
	}
	if got := string(doc.Bytes()); got != s {
		t.Errorf("got %s, want %s", got, s)
	}
}

func TestValPrefersTheQualifiedAttributeEvenWhenEmpty(t *testing.T) {
	doc := mustParse(t, `<w:p xmlns:w="`+NsW+`"><w:b w:val="" val="1"/><w:i val="0"/></w:p>`)
	r := doc.Root()
	if v, ok := r.Val(NsW, "b"); !ok || v != "" {
		t.Errorf("b: %q %v, want the empty w:val", v, ok)
	}
	if v, ok := r.Val(NsW, "i"); !ok || v != "0" {
		t.Errorf("i: %q %v, want the unqualified val", v, ok)
	}
}
