package ops

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
	"strings"
)

// output is the package one render writes: the template's parts, those the render changed and the ones it
// added.
type output struct {
	pkg     *Package
	b       *Budget
	edits   map[string][]byte
	added   []string
	removed map[string]bool
	types   contentTypes
	media   map[[32]byte]string
	rels    map[string][]Rel
	strict  bool
	newRels map[string][]Rel
}

// newOutput starts the package of one render; rels holds the relationships of every part the render may add a
// relationship to, read once when the template was compiled.
func newOutput(p *Package, b *Budget, rels map[string][]Rel, strict bool) *output {
	return &output{
		pkg: p, b: b, edits: map[string][]byte{}, removed: map[string]bool{},
		types: contentTypes{defaults: slices.Clone(p.types.defaults), overrides: slices.Clone(p.types.overrides)},
		media: map[[32]byte]string{}, rels: rels, strict: strict, newRels: map[string][]Rel{},
	}
}

func (o *output) write(name string, b []byte) {
	key := strings.ToLower(name)
	if !o.pkg.Has(name) {
		if _, ok := o.edits[key]; !ok {
			o.added = append(o.added, name)
		}
	}
	o.edits[key] = b
}

func (o *output) remove(name string) {
	o.removed[strings.ToLower(name)] = true
	o.types.removeOverride(name)
}

func (o *output) has(name string) bool {
	key := strings.ToLower(name)
	_, edited := o.edits[key]
	return !o.removed[key] && (edited || o.pkg.Has(name))
}

// addImage stores a picture once per package and relates it to the source part, returning the relationship ID.
func (o *output) addImage(source, dir string, data []byte, ext, ct string) (string, error) {
	sum := sha256.Sum256(data)
	name, ok := o.media[sum]
	if !ok {
		for n := len(o.media) + 1; ; n++ {
			name = fmt.Sprintf("%s/image-tpl%d.%s", dir, n, ext)
			if !o.has(name) {
				break
			}
		}
		o.media[sum] = name
		o.write(name, data)
		if err := o.b.Wrote(len(data)); err != nil {
			return "", err
		}
		o.types.addDefault(ext, ct)
	}
	for _, r := range o.newRels[source] {
		if r.Part == name {
			return r.ID, nil
		}
	}
	id := ""
	for n := len(o.rels[source]) + len(o.newRels[source]) + 1; ; n++ {
		id = fmt.Sprintf("rId%d", n)
		taken := func(r Rel) bool { return r.ID == id }
		if !slices.ContainsFunc(o.rels[source], taken) && !slices.ContainsFunc(o.newRels[source], taken) {
			break
		}
	}
	o.newRels[source] = append(o.newRels[source], Rel{ID: id, Type: o.relType("image"), Target: relTarget(source, name), Part: name})
	return id, nil
}

// relType gives the relationship type URI of kind in the namespace the package uses (ISO/IEC 29500-1 strict
// documents use http://purl.oclc.org/ooxml/officeDocument/relationships/).
func (o *output) relType(kind string) string {
	if o.strict {
		return "http://purl.oclc.org/ooxml/officeDocument/relationships/" + kind
	}
	return "http://schemas.openxmlformats.org/officeDocument/2006/relationships/" + kind
}

func (o *output) saveRels() {
	for source, added := range o.newRels {
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
		b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
		for _, r := range append(slices.Clone(o.rels[source]), added...) {
			b.WriteString(`<Relationship Id="` + escapeAttr(r.ID) + `" Type="` + escapeAttr(r.Type) + `" Target="` + escapeAttr(r.Target) + `"`)
			if r.External {
				b.WriteString(` TargetMode="External"`)
			}
			b.WriteString(`/>`)
		}
		b.WriteString(`</Relationships>`)
		o.write(relsName(source), []byte(b.String()))
		o.types.addDefault("rels", relsCT)
	}
}

// save writes the package: parts the render did not change are copied compressed as they are.
func (o *output) save() ([]byte, error) {
	o.saveRels()
	o.write("/[Content_Types].xml", o.types.marshal())
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name string, b []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name[1:], Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	}
	for _, f := range o.pkg.entries {
		key := strings.ToLower("/" + f.Name)
		if o.removed[key] {
			continue
		}
		if b, ok := o.edits[key]; ok {
			if err := put("/"+f.Name, b); err != nil {
				return nil, err
			}
			continue
		}
		r, err := f.OpenRaw()
		if err != nil {
			return nil, err
		}
		h := f.FileHeader
		w, err := zw.CreateRaw(&h)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(w, r); err != nil {
			return nil, err
		}
	}
	for _, name := range o.added {
		if o.removed[strings.ToLower(name)] {
			continue
		}
		if err := put(name, o.edits[strings.ToLower(name)]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// relNS is the relationships namespace of the package's markup (transitional or strict).
func (o *output) relNS() string {
	if o.strict {
		return "http://purl.oclc.org/ooxml/officeDocument/relationships"
	}
	return NsR
}

// ns gives a transitional namespace of ISO/IEC 29500-4 as the package writes it: its strict form (ISO/IEC
// 29500-1 annex A) in a strict package.
func (o *output) ns(transitional string) string {
	if !o.strict {
		return transitional
	}
	switch transitional {
	case NsWP:
		return "http://purl.oclc.org/ooxml/drawingml/wordprocessingDrawing"
	case NsA:
		return "http://purl.oclc.org/ooxml/drawingml/main"
	case nsPic:
		return "http://purl.oclc.org/ooxml/drawingml/picture"
	}
	return transitional
}
