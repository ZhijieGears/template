// Command dump writes every file the fill cases and the streamed sheet make into a folder, to open them in another
// program (bench/results/2026-12-05-libreoffice opened them with LibreOffice 26.2.6 headless).
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/template/bench/footprint/cases"
	"github.com/ZhijieGears/template/bench/large"
	"github.com/ZhijieGears/template/bench/own"
)

var run = map[string]func(map[string]any) any{
	"fill-docx.json": own.FillDocx,
	"fill-xlsx.json": own.FillXlsx,
	"fill-pptx.json": own.FillPptx,
	"stream":         own.FillXlsx,
}

var ext = map[string]string{"fill-docx.json": "docx", "fill-xlsx.json": "xlsx", "fill-pptx.json": "pptx", "stream": "xlsx"}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./dump <folder>")
		os.Exit(2)
	}
	all := cases.Read([]string{"fill-docx.json", "fill-xlsx.json", "fill-pptx.json"}, map[string]func() []map[string]any{"stream": large.Stream})()
	for i, c := range all {
		b, err := json.Marshal(run[c.File](c.Case))
		if err != nil {
			panic(err)
		}
		var r struct {
			File string `json:"file"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			panic(err)
		}
		if r.File == "" {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(r.File)
		if err != nil {
			panic(err)
		}
		name := filepath.Join(os.Args[1], fmt.Sprintf("%02d-%s.%s", i, c.File[:len(c.File)-len(filepath.Ext(c.File))], ext[c.File]))
		if err := os.WriteFile(name, data, 0o600); err != nil {
			panic(err)
		}
		fmt.Printf("%s\t%v\n", filepath.Base(name), c.Case["note"])
	}
}
