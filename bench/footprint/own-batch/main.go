package main

import (
	"github.com/ZhijieGears/template/bench/adapt/own"
	"github.com/ZhijieGears/template/bench/footprint/measure"
)

func main() { measure.Run("批量生成", own.PrepareBatch, own.Batch) }
