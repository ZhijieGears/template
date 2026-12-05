package ops

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	// The decoders register the formats image.DecodeConfig reads (Go 1.27 image package documentation).
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strconv"
	"strings"

	"github.com/ZhijieGears/template/gen"
)

type storyPart struct {
	name string
	doc  *Node
}

// pkgTemplate is a compiled docx or pptx template: the parts holding text, each a compiled tree.
type pkgTemplate struct {
	pkg      *Package
	d        dialect
	parts    []storyPart
	rels     map[string][]Rel
	strict   bool
	maxID    int
	mediaDir string
	image    func(t *pkgTemplate, o *output, part string) func(r *treeRender, n *Node, v any) error
}

func compileParts(pkg *Package, names []string, d dialect) (*pkgTemplate, error) {
	t := &pkgTemplate{pkg: pkg, d: d, rels: map[string][]Rel{}}
	root, err := pkg.Rels("/")
	if err != nil {
		return nil, err
	}
	for _, r := range root {
		t.strict = t.strict || strings.HasPrefix(r.Type, "http://purl.oclc.org/ooxml/")
	}
	for _, name := range names {
		b, err := pkg.Read(name)
		if err != nil {
			return nil, err
		}
		doc, err := ParseXML(b)
		if err != nil {
			return nil, err
		}
		if err := isolate(doc, d); err != nil {
			return nil, inPart(err, name)
		}
		if err := compile(doc, d); err != nil {
			return nil, inPart(err, name)
		}
		if t.rels[name], err = pkg.Rels(name); err != nil {
			return nil, err
		}
		t.parts = append(t.parts, storyPart{name, doc})
		t.maxID = max(t.maxID, maxID(doc, d))
	}
	return t, nil
}

func inPart(err error, part string) error {
	if re := (*RenderError)(nil); errors.As(err, &re) && re.Part == "" {
		c := *re
		c.Part = part
		return &c
	}
	return err
}

func (t *pkgTemplate) render(ctx context.Context, data map[string]any, l Limits) ([]byte, error) {
	b := NewBudget(ctx, l)
	o := newOutput(t.pkg, b, t.rels, t.strict)
	var shared *ids
	if t.d.ns == NsW {
		shared = newIDs(t.maxID)
	}
	for _, p := range t.parts {
		ids := shared
		if ids == nil {
			ids = newIDs(maxID(p.doc, t.d))
		}
		r := &treeRender{d: t.d, b: b, out: &bytes.Buffer{}, ids: ids, image: t.image(t, o, p.name)}
		if err := r.node(p.doc, stack{data}); err != nil {
			return nil, inPart(err, p.name)
		}
		o.write(p.name, r.out.Bytes())
	}
	return o.save()
}

// picture is the value of an image field.
type picture struct {
	data          []byte
	ext, ct       string
	pxW, pxH      int
	width, height int
}

func pictureOf(t *tag, v any) (picture, error) {
	bad := &RenderError{Code: ProblemImage, Tag: t.Text}
	m, ok := v.(map[string]any)
	if !ok {
		return picture{}, bad
	}
	s, ok := m["data"].(string)
	if !ok {
		return picture{}, bad
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return picture{}, bad
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 {
		return picture{}, bad
	}
	p := picture{data: data, ext: format, ct: "image/" + format, pxW: c.Width, pxH: c.Height}
	for _, f := range []struct {
		key string
		to  *int
	}{{"width", &p.width}, {"height", &p.height}} {
		raw, ok := m[f.key]
		if !ok {
			continue
		}
		n, ok := raw.(json.Number)
		if !ok {
			return picture{}, bad
		}
		i, err := strconv.Atoi(string(n))
		if err != nil || i < 1 || i > 100000 {
			return picture{}, bad
		}
		*f.to = i
	}
	return p, nil
}

// emuPerPixel is 914400 EMU per inch (ISO/IEC 29500-1 20.1.2.1) over 96 CSS pixels per inch.
const emuPerPixel = 9525

// size gives the picture's size in EMU: the given width and height, one of them with the other from the aspect
// ratio, or else the fallback.
func (p picture) size(fallbackW, fallbackH int64) (int64, int64) {
	switch {
	case p.width > 0 && p.height > 0:
		return int64(p.width) * emuPerPixel, int64(p.height) * emuPerPixel
	case p.width > 0:
		return int64(p.width) * emuPerPixel, int64(p.width) * int64(p.pxH) * emuPerPixel / int64(p.pxW)
	case p.height > 0:
		return int64(p.height) * int64(p.pxW) * emuPerPixel / int64(p.pxH), int64(p.height) * emuPerPixel
	}
	return fallbackW, fallbackH
}

func fillResults(ctx context.Context, data gen.DataSets, compileErr error, render func(context.Context, map[string]any) ([]byte, error)) ([]gen.FileResult, error) {
	out := make([]gen.FileResult, len(data))
	if compileErr != nil {
		return everyResult(out, compileErr, func(p []gen.RenderProblem) gen.FileResult { return gen.FileResult{Problems: p} })
	}
	for i, item := range data {
		d, err := Data(item)
		if err != nil {
			return nil, &RequestError{Detail: err.Error()}
		}
		b, err := render(ctx, d)
		if err != nil {
			p, err := problemsOf(err)
			if err != nil {
				return nil, err
			}
			out[i] = gen.FileResult{Problems: p}
			continue
		}
		out[i] = gen.FileResult{Problems: []gen.RenderProblem{}, File: gen.NewOptString(base64.StdEncoding.EncodeToString(b))}
	}
	return out, nil
}

func decodeTemplate(s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, &RenderError{Code: ProblemNotPackage}
	}
	return b, nil
}

func storyNames(pkg *Package, main string, kinds ...string) ([]string, error) {
	names := []string{main}
	rels, err := pkg.Rels(main)
	if err != nil {
		return nil, err
	}
	for _, r := range rels {
		for _, k := range kinds {
			if r.Kind == k && !r.External && pkg.Has(r.Part) {
				names = append(names, r.Part)
			}
		}
	}
	return names, nil
}
