package ops

import (
	"errors"
	"strings"
	"testing"
)

// slideFile is a presentation of one slide whose root declares ns and whose shape tree holds shapes.
func slideFile(t *testing.T, ns, shapes string) []byte {
	t.Helper()
	ct := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/ppt/presentation.xml" ContentType="` + ox + `presentationml.presentation.main+xml"/></Types>`
	return zipOf(t, zpart{name: "[Content_Types].xml", data: []byte(ct)},
		zpart{name: "_rels/.rels", data: relsXML(`<Relationship Id="rId1" Type="` + transitional + `officeDocument" Target="ppt/presentation.xml"/>`)},
		zpart{name: "ppt/presentation.xml", data: []byte(`<p:presentation xmlns:p="` + NsP + `"/>`)},
		zpart{name: "ppt/_rels/presentation.xml.rels", data: relsXML(`<Relationship Id="rId1" Type="`+transitional+`slide" Target="slides/slide1.xml"/>`,
			`<Relationship Id="rId2" Type="`+transitional+`slide" Target="slides/missing.xml"/>`)},
		zpart{name: "ppt/slides/slide1.xml", data: []byte(`<p:sld ` + ns + `><p:cSld><p:spTree>` + shapes + `</p:spTree></p:cSld></p:sld>`)})
}

const pptNS = `xmlns:a="` + NsA + `" xmlns:r="` + NsR + `" xmlns:p="` + NsP + `"`

func sp(nv, spPr, text string) string {
	return `<p:sp><p:nvSpPr>` + nv + `<p:cNvSpPr/><p:nvPr/></p:nvSpPr>` + spPr + `<p:txBody><a:bodyPr/>` + text + `</p:txBody></p:sp>`
}

func ap(text string) string { return `<a:p><a:r><a:t>` + text + `</a:t></a:r></a:p>` }

func TestImageShapePlaces(t *testing.T) {
	pic := map[string]any{"data": pngData(t, 4, 2)}
	xfrm := func(cx, cy string) string {
		return `<p:spPr><a:xfrm><a:off x="10" y="20"/><a:ext cx="` + cx + `" cy="` + cy + `"/></a:xfrm></p:spPr>`
	}
	phNV := `<p:cNvPr id="2" name="P"/><p:cNvSpPr/><p:nvPr><p:ph type="pic" idx="1" xmlns:x="urn:x" x:a="1"/></p:nvPr>`
	for _, c := range []struct{ name, shape, want string }{
		{"own place", sp(`<p:cNvPr id="2" name="P"/>`, xfrm("100", "50"), ap("{{%p}}")), `<a:off x="10" y="20"/><a:ext cx="100" cy="50"/>`},
		{"zero height takes the pixels", sp(`<p:cNvPr id="2" name="P"/>`, xfrm("100", "0"), ap("{{%p}}")), `<a:off x="10" y="20"/><a:ext cx="38100" cy="19050"/>`},
		{"zero width takes the pixels", sp(`<p:cNvPr id="2" name="P"/>`, xfrm("0", "50"), ap("{{%p}}")), `<a:ext cx="38100" cy="19050"/>`},
		{"no place at all", sp(`<p:cNvPr id="2" name="P"/>`, `<p:spPr/>`, ap("{{%p}}")), `<a:off x="0" y="0"/><a:ext cx="38100" cy="19050"/>`},
		{"own place over the placeholder's", `<p:sp><p:nvSpPr>` + phNV + `</p:nvSpPr>` + xfrm("100", "50") + `<p:txBody>` + ap("{{%p}}") + `</p:txBody></p:sp>`, `<a:off x="10" y="20"/>`},
		{"placeholder", `<p:sp><p:nvSpPr>` + phNV + `</p:nvSpPr><p:spPr/><p:txBody>` + ap("{{%p}}") + `</p:txBody></p:sp>`, `<p:nvPr><p:ph type="pic" idx="1"/></p:nvPr></p:nvPicPr>`},
		{"a shape without an ID gets one", sp(`<p:cNvPr name="P"/>`, xfrm("100", "50"), ap("{{%p}}")), `<p:cNvPr id="1" name="P"/>`},
	} {
		slide := filled(t, compilePptx, slideFile(t, pptNS, c.shape), map[string]any{"p": pic})["/ppt/slides/slide1.xml"]
		if !strings.Contains(slide, c.want) {
			t.Errorf("%s: %s", c.name, slide)
		}
	}
}

func TestPictureUsesTheSlidesPrefixes(t *testing.T) {
	pic := map[string]any{"data": pngData(t, 4, 2)}
	shape := `<p:sp><p:nvSpPr><p:cNvPr id="2" name="P"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/><p:txBody><d:p><d:r><d:t>{{%p}}</d:t></d:r></d:p></p:txBody></p:sp>`
	strictA := "http://purl.oclc.org/ooxml/drawingml/main"
	slide := filled(t, compilePptx, slideFile(t, `xmlns:d="`+strictA+`" xmlns:p="`+NsP+`"`, shape), map[string]any{"p": pic})["/ppt/slides/slide1.xml"]
	if !strings.Contains(slide, `<p:pic xmlns:r="`+NsR+`">`) || !strings.Contains(slide, `<d:blip r:embed="rId1"/>`) {
		t.Errorf("got %s", slide)
	}
	shape = strings.ReplaceAll(shape, "d:", "a:")
	slide = filled(t, compilePptx, slideFile(t, `xmlns:p="`+NsP+`" xmlns:q="`+NsR+`"`, `<p:grpSp xmlns:a="`+NsA+`">`+shape+`</p:grpSp>`), map[string]any{"p": pic})["/ppt/slides/slide1.xml"]
	if !strings.Contains(slide, `<p:pic>`) || !strings.Contains(slide, `<a:blip q:embed="rId1"/>`) {
		t.Errorf("got %s", slide)
	}
	slide = filled(t, compilePptx, slideFile(t, `xmlns:p="`+NsP+`"`, `<p:grpSp xmlns:a="`+NsA+`">`+shape+`</p:grpSp>`), map[string]any{"p": pic})["/ppt/slides/slide1.xml"]
	if !strings.Contains(slide, `<p:pic xmlns:r="`+NsR+`">`) {
		t.Errorf("got %s", slide)
	}
}

func TestImageTagSharesItsShapeWithNoOtherTag(t *testing.T) {
	for _, other := range []string{"{{name}}", "{{%q}}"} {
		shape := sp(`<p:cNvPr id="2" name="P"/>`, `<p:spPr/>`, ap("{{%p}}")+ap(other))
		_, err := compilePptx(slideFile(t, pptNS, shape), DefaultLimits())
		var re *RenderError
		if !errors.As(err, &re) || re.Code != ProblemTag || re.Tag != "{{%p}}" {
			t.Errorf("%s: got %v", other, err)
		}
	}
}

func TestLineFeedsInSlideText(t *testing.T) {
	shape := sp(`<p:cNvPr id="2" name="P"/>`, `<p:spPr/>`, `<a:p><a:r><a:rPr lang="en"/><a:t>{{v}}</a:t></a:r><a:r><a:t>{{v}}</a:t></a:r></a:p>`)
	slide := filled(t, compilePptx, slideFile(t, pptNS, shape), map[string]any{"v": "a\tb\nc"})["/ppt/slides/slide1.xml"]
	want := `<a:r><a:rPr lang="en"/><a:t>a` + "\t" + `b</a:t></a:r><a:br><a:rPr lang="en"/></a:br><a:r><a:rPr lang="en"/><a:t>c</a:t></a:r>` +
		`<a:r><a:t>a` + "\t" + `b</a:t></a:r><a:br/><a:r><a:t>c</a:t></a:r>`
	if !strings.Contains(slide, want) {
		t.Errorf("got  %s\nwant %s", slide, want)
	}
}
