package ops

import (
	"context"
	"strconv"

	"github.com/ZhijieGears/template/gen"
)

func compileDocx(file []byte, l Limits) (*pkgTemplate, error) {
	pkg, main, err := OpenKind(file, l, KindWord)
	if err != nil {
		return nil, err
	}
	names, err := storyNames(pkg, main, "header", "footer", "footnotes", "endnotes", "comments")
	if err != nil {
		return nil, err
	}
	t, err := compileParts(pkg, names, wordML)
	if err != nil {
		return nil, err
	}
	t.mediaDir = "/word/media"
	t.image = docxImage
	return t, nil
}

// docxImage writes an image tag's run as an inline picture (ISO/IEC 29500-1 20.4.2.8 inline, 20.2.2.5 pic).
func docxImage(t *pkgTemplate, o *output, part string) func(r *treeRender, run *Node, v any) error {
	return func(r *treeRender, run *Node, v any) error {
		p, err := pictureOf(run.Tpl, v)
		if err != nil {
			return err
		}
		rid, err := o.addImage(part, t.mediaDir, p.data, p.ext, p.ct)
		if err != nil {
			return err
		}
		cx, cy := p.size(int64(p.pxW)*emuPerPixel, int64(p.pxH)*emuPerPixel)
		id := strconv.Itoa(r.ids.take())
		w, h := strconv.FormatInt(cx, 10), strconv.FormatInt(cy, 10)
		run.writeOpen(r.out, false)
		if props := run.Child(NsW, "rPr"); props != nil {
			props.write(r.out)
		}
		pre := run.Prefix + ":"
		r.out.WriteString("<" + pre + `drawing><wp:inline xmlns:wp="` + o.ns(NsWP) + `" distT="0" distB="0" distL="0" distR="0">` +
			`<wp:extent cx="` + w + `" cy="` + h + `"/><wp:docPr id="` + id + `" name="Picture ` + id + `"/>` +
			`<wp:cNvGraphicFramePr><a:graphicFrameLocks xmlns:a="` + o.ns(NsA) + `" noChangeAspect="1"/></wp:cNvGraphicFramePr>` +
			`<a:graphic xmlns:a="` + o.ns(NsA) + `"><a:graphicData uri="` + o.ns(nsPic) + `"><pic:pic xmlns:pic="` + o.ns(nsPic) + `">` +
			`<pic:nvPicPr><pic:cNvPr id="0" name="Picture ` + id + `"/><pic:cNvPicPr/></pic:nvPicPr>` +
			`<pic:blipFill><a:blip xmlns:r="` + o.relNS() + `" r:embed="` + rid + `"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>` +
			`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` + w + `" cy="` + h + `"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>` +
			`</pic:pic></a:graphicData></a:graphic></wp:inline></` + pre + "drawing>")
		run.writeClose(r.out)
		return r.account()
	}
}

const nsPic = "http://schemas.openxmlformats.org/drawingml/2006/picture"

func FillDocx(ctx context.Context, req *gen.FillRequest, l Limits) ([]gen.FileResult, error) {
	t, err := templateOf(req.Template, l, compileDocx)
	var render func(context.Context, map[string]any) ([]byte, error)
	if err == nil {
		render = func(ctx context.Context, d map[string]any) ([]byte, error) { return t.render(ctx, d, l) }
	}
	return fillResults(ctx, req.Data, err, render)
}

func templateOf[T any](s string, l Limits, compile func([]byte, Limits) (T, error)) (T, error) {
	var zero T
	b, err := decodeTemplate(s)
	if err != nil {
		return zero, err
	}
	return compile(b, l)
}
