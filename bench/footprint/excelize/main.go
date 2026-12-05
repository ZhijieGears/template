package main

import (
	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/template/bench/excelize"
	"github.com/ZhijieGears/template/bench/footprint/cases"
	"github.com/ZhijieGears/template/bench/large"
)

func main() {
	bench.Footprint(cases.Read(nil, map[string]func() []map[string]any{"stream": large.Stream}), func(c cases.Case) { excelize.Fill(c.Case) })
}
