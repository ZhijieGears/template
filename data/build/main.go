// Command build fetches, builds, lists and releases the Gear's data packages and raw files (gearkit
// datapack/build): go run ./data/build from the repository root.
package main

import (
	"github.com/ZhijieGears/gearkit/go/datapack/build"

	"github.com/ZhijieGears/template"
	"github.com/ZhijieGears/template/data"
)

func main() { build.Main(template.Manifest, data.Recipes()) }
