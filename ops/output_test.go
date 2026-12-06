package ops

import (
	"context"
	"testing"
)

func TestImagesTakeFreeNamesAndRelationshipIDs(t *testing.T) {
	data := zipOf(t, ctPart(), zpart{name: "w/media/image-tpl1.png", data: []byte("old")})
	p, err := OpenPackage(data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	rels := map[string][]Rel{"/w/d.xml": {{ID: "rId1"}, {ID: "rId3"}}}
	o := newOutput(p, NewBudget(context.Background(), DefaultLimits()), rels, false)
	for _, c := range []struct{ data, id, part string }{
		{"a", "rId2", "/w/media/image-tpl2.png"},
		{"b", "rId4", "/w/media/image-tpl3.png"},
		{"a", "rId2", "/w/media/image-tpl2.png"},
	} {
		id, err := o.addImage("/w/d.xml", "/w/media", []byte(c.data), "png", "image/png")
		if err != nil || id != c.id {
			t.Errorf("%s: %s %v, want %s", c.data, id, err, c.id)
		}
		if got := o.newRels["/w/d.xml"]; got[len(got)-1].Part != c.part && c.data != "a" {
			t.Errorf("%s: part %s, want %s", c.data, got[len(got)-1].Part, c.part)
		}
	}
	if n := len(o.newRels["/w/d.xml"]); n != 2 {
		t.Errorf("%d new relationships", n)
	}
	if r := o.newRels["/w/d.xml"][0]; r.Part != "/w/media/image-tpl2.png" || r.Target != "media/image-tpl2.png" || r.Type != "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" {
		t.Errorf("relationship %+v", r)
	}
	if !o.has("/W/MEDIA/IMAGE-TPL1.PNG") || !o.has("/w/media/image-tpl3.png") || o.has("/w/media/image-tpl4.png") {
		t.Error("has")
	}
	o.remove("/w/media/image-tpl1.png")
	if o.has("/w/media/image-tpl1.png") {
		t.Error("removed part still there")
	}
}

func TestStrictPackagesGetStrictRelationshipTypes(t *testing.T) {
	if got := (&output{strict: true}).relType("image"); got != "http://purl.oclc.org/ooxml/officeDocument/relationships/image" {
		t.Errorf("got %s", got)
	}
}
