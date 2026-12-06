package main

import (
	"github.com/ZhijieGears/devkit/go/bench"

	// The baseline program carries the Gear's generated package (ogen v1.27.0 output: 488392 B of heap against 357720 B
	// without it, 2026-12-06); carrying it here too keeps the difference to the candidate alone.
	_ "github.com/ZhijieGears/template/gen"

	"github.com/ZhijieGears/template/bench/footprint/cases"
	"github.com/ZhijieGears/template/bench/gomustache"
)

func main() {
	bench.Footprint(cases.Read([]string{"render-text.json"}, nil), func(c cases.Case) { gomustache.Render(c.Case) })
}
