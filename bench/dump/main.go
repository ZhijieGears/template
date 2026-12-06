// Command dump writes every file the fill cases and the streamed sheet make into a folder, to open them in another
// program (bench/results/2026-12-05-libreoffice opened them with LibreOffice 26.2.6 headless).
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/template/bench/compare"
)

var parts = []struct{ part, stem, ext string }{
	{"docx 模板填充", "fill-docx", "docx"},
	{"xlsx 模板填充", "fill-xlsx", "xlsx"},
	{"pptx 模板填充", "fill-pptx", "pptx"},
	{"xlsx 大数据流式写", "stream", "xlsx"},
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./dump <folder>")
		os.Exit(2)
	}
	i := 0
	for _, d := range parts {
		ps, err := compare.Find([]string{d.part})
		if err != nil {
			panic(err)
		}
		p := ps[0]
		own := p.Candidates[p.OwnIndex()]
		cs, _, err := p.Cases("..")
		if err != nil {
			panic(err)
		}
		for _, c := range cs {
			write(own.Run(own.Input(c)), filepath.Join(os.Args[1], fmt.Sprintf("%02d-%s.%s", i, d.stem, d.ext)), c["note"])
			i++
		}
	}
}

func write(result any, name string, note any) {
	b, err := json.Marshal(result)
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
		return
	}
	data, err := base64.StdEncoding.DecodeString(r.File)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		panic(err)
	}
	fmt.Printf("%s\t%v\n", filepath.Base(name), note)
}
