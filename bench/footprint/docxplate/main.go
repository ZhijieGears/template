package main

import (
	"github.com/ZhijieGears/template/bench/adapt/docxplate"
	"github.com/ZhijieGears/template/bench/footprint/measure"
)

func main() { measure.Run("docx 模板填充", docxplate.Prepare, docxplate.Run) }
