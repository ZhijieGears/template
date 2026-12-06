package ops

import (
	"context"
	"strconv"

	"github.com/ZhijieGears/template/gen"
)

func compilePptx(file []byte, l Limits) (*pkgTemplate, error) {
	pkg, main, err := OpenKind(file, l, KindPowerPoint)
	if err != nil {
		return nil, err
	}
	slides, err := pkg.RelsByKind(main, "slide")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range slides {
		if !pkg.Has(s.Part) {
			continue
		}
		names = append(names, s.Part)
		notes, err := pkg.RelsByKind(s.Part, "notesSlide")
		if err != nil {
			return nil, err
		}
		for _, n := range notes {
			if pkg.Has(n.Part) {
				names = append(names, n.Part)
			}
		}
	}
	t, err := compileParts(pkg, names, drawingML)
	if err != nil {
		return nil, err
	}
	for _, p := range t.parts {
		if err := imageShapes(p.doc); err != nil {
			return nil, inPart(err, p.name)
		}
	}
	t.mediaDir = "/ppt/media"
	t.image = pptxImage
	return t, nil
}

func imageShapes(doc *Node) error {
	var runs []*Node
	doc.Walk(func(n *Node) bool {
		if n.Kind == ElemNode && n.Tpl != nil && n.Tpl.Kind == tagImage {
			runs = append(runs, n)
		}
		return true
	})
	for _, run := range runs {
		sp := run.Parent
		for sp != nil && !sp.Is(NsP, "sp") {
			sp = sp.Parent
		}
		bad := &RenderError{Code: ProblemTag, Tag: run.Tpl.Text}
		if sp == nil {
			return bad
		}
		alone := true
		// Another tag shows as a section wrapper or as the text of its own run, which keeps the tag's text.
		sp.Walk(func(n *Node) bool {
			if n != run && (n.Kind == TplNode || n.Is(NsA, "t") && n.Parent != run && n.AllText() != "") {
				alone = false
			}
			return true
		})
		if !alone {
			return bad
		}
		sp.Tpl = run.Tpl
		run.Tpl = nil
	}
	return nil
}

// pptxImage writes the shape of an image tag as a picture in its place (ISO/IEC 29500-1 19.3.1.37 pic).
func pptxImage(t *pkgTemplate, o *output, part string) func(r *treeRender, sp *Node, v any) error {
	return func(r *treeRender, sp *Node, v any) error {
		p, err := pictureOf(sp.Tpl, v)
		if err != nil {
			return err
		}
		rid, err := o.addImage(part, t.mediaDir, p.data, p.ext, p.ct)
		if err != nil {
			return err
		}
		id := sp.Path(NsP, "nvSpPr").Child(NsP, "cNvPr").Attr("", "id")
		if r.ids.used[id] || id == "" {
			id = strconv.Itoa(r.ids.take())
		} else {
			r.ids.used[id] = true
		}
		name := sp.Path(NsP, "nvSpPr").Child(NsP, "cNvPr").Attr("", "name")
		pp, ap := sp.Prefix, prefixOr(sp, NsA, "a")
		xfrm := sp.Path(NsP, "spPr").Child(NsA, "xfrm")
		ph := sp.Path(NsP, "nvSpPr", "nvPr").Child(NsP, "ph")
		nvPr, spPr := "<"+pp+":nvPr/>", ""
		if xfrm == nil && ph != nil {
			// A placeholder without its own xfrm takes position and size from the layout's placeholder of the same
			// type and idx; a pic carrying the ph does the same (ISO/IEC 29500-1 19.3.1.36 ph).
			nvPr = "<" + pp + ":nvPr><" + pp + ":ph"
			for _, a := range ph.Attrs {
				if a.Prefix == "" && a.Local != "xmlns" {
					nvPr += " " + a.Local + `="` + escapeAttr(a.Value) + `"`
				}
			}
			nvPr += "/></" + pp + ":nvPr>"
			spPr = "<" + pp + ":spPr/>"
		} else {
			x, y := xfrm.Child(NsA, "off").Attr("", "x"), xfrm.Child(NsA, "off").Attr("", "y")
			if x == "" {
				x, y = "0", "0"
			}
			fw, _ := strconv.ParseInt(xfrm.Child(NsA, "ext").Attr("", "cx"), 10, 64)
			fh, _ := strconv.ParseInt(xfrm.Child(NsA, "ext").Attr("", "cy"), 10, 64)
			if fw <= 0 || fh <= 0 {
				fw, fh = int64(p.pxW)*emuPerPixel, int64(p.pxH)*emuPerPixel
			}
			cx, cy := p.size(fw, fh)
			spPr = "<" + pp + ":spPr><" + ap + ":xfrm><" + ap + `:off x="` + x + `" y="` + y + `"/><` + ap + `:ext cx="` + strconv.FormatInt(cx, 10) + `" cy="` + strconv.FormatInt(cy, 10) + `"/></` + ap + ":xfrm><" + ap + `:prstGeom prst="rect"><` + ap + ":avLst/></" + ap + ":prstGeom></" + pp + ":spPr>"
		}
		r.out.WriteString("<" + pp + ":pic" + nsDecl(sp, NsA, ap, o.ns(NsA)) + nsDecl(sp, NsR, "r", o.relNS()) + ">" +
			"<" + pp + ":nvPicPr><" + pp + `:cNvPr id="` + id + `" name="` + escapeAttr(name) + `"/><` + pp + ":cNvPicPr><" + ap + `:picLocks noChangeAspect="1"/></` + pp + ":cNvPicPr>" + nvPr + "</" + pp + ":nvPicPr>" +
			"<" + pp + ":blipFill><" + ap + `:blip ` + prefixOr(sp, NsR, "r") + `:embed="` + rid + `"/><` + ap + ":stretch><" + ap + ":fillRect/></" + ap + ":stretch></" + pp + ":blipFill>" +
			spPr + "</" + pp + ":pic>")
		return r.account()
	}
}

func prefixOf(n *Node, ns string) string {
	for ; n != nil; n = n.Parent {
		for _, a := range n.Attrs {
			if a.Prefix == "xmlns" && canonicalNS(a.Value) == ns {
				return a.Local
			}
		}
	}
	return ""
}

func prefixOr(n *Node, ns, fallback string) string {
	if p := prefixOf(n, ns); p != "" {
		return p
	}
	return fallback
}

func nsDecl(n *Node, ns, prefix, uri string) string {
	if prefixOf(n, ns) != "" {
		return ""
	}
	return ` xmlns:` + prefix + `="` + uri + `"`
}

func FillPptx(ctx context.Context, req *gen.FillRequest, l Limits) ([]gen.FileResult, error) {
	t, err := templateOf(req.Template, l, compilePptx)
	var render func(context.Context, map[string]any) ([]byte, error)
	if err == nil {
		render = func(ctx context.Context, d map[string]any) ([]byte, error) { return t.render(ctx, d, l) }
	}
	return fillResults(ctx, req.Data, err, render)
}
