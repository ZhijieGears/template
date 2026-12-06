package main

import (
	"github.com/ZhijieGears/template/bench/adapt/excelize"
	"github.com/ZhijieGears/template/bench/footprint/measure"
)

func main() { measure.Run("xlsx 大数据流式写", excelize.Prepare, excelize.Run) }
