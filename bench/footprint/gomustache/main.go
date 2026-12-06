package main

import (
	"github.com/ZhijieGears/template/bench/adapt/gomustache"
	"github.com/ZhijieGears/template/bench/footprint/measure"
)

func main() { measure.Run("文本模板沙箱渲染", gomustache.Prepare, gomustache.Run) }
