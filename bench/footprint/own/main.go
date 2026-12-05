package main

import (
	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/template/bench/footprint/cases"
	"github.com/ZhijieGears/template/bench/large"
	"github.com/ZhijieGears/template/bench/own"
)

var run = map[string]func(map[string]any) any{
	"fill-docx.json":   own.FillDocx,
	"fill-xlsx.json":   own.FillXlsx,
	"fill-pptx.json":   own.FillPptx,
	"render-text.json": own.RenderText,
	"stream":           own.FillXlsx,
}

func main() {
	files := []string{"fill-docx.json", "fill-xlsx.json", "fill-pptx.json", "render-text.json"}
	bench.Footprint(cases.Read(files, map[string]func() []map[string]any{"stream": large.Stream}), func(c cases.Case) { run[c.File](c.Case) })
}
