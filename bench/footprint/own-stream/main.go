package main

import (
	"github.com/ZhijieGears/template/bench/adapt/own"
	"github.com/ZhijieGears/template/bench/footprint/measure"
)

func main() { measure.Run("xlsx 大数据流式写", own.PrepareFill, own.FillXlsx) }
