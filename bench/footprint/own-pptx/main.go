package main

import (
	"github.com/ZhijieGears/template/bench/adapt/own"
	"github.com/ZhijieGears/template/bench/footprint/measure"
)

func main() { measure.Run("pptx 模板填充", own.PrepareFill, own.FillPptx) }
