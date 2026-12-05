package main

import (
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/template"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "template", Version: version, Manifest: template.Manifest, Open: template.Open,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
