package main

import (
	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/template/bench/footprint/cases"
	"github.com/ZhijieGears/template/bench/mustache"
)

func main() {
	bench.Footprint(cases.Read([]string{"render-text.json"}, nil), func(c cases.Case) { mustache.Render(c.Case) })
}
