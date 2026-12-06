package main

import (
	"github.com/ZhijieGears/template/bench/adapt/own"
	"github.com/ZhijieGears/template/bench/footprint/measure"
)

func main() { measure.Run("xlsx 模板填充", own.PrepareFill, own.FillXlsx) }
