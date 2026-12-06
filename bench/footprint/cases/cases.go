package cases

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

type Case struct {
	File string
	Case map[string]any
}

func Read(files []string, generated map[string]func() []map[string]any) func() []Case {
	return func() []Case {
		var out []Case
		for _, name := range files {
			b, err := os.ReadFile(filepath.Join("..", "tests", "cases", name))
			if err != nil {
				panic(err)
			}
			var f struct {
				Cases []map[string]any `json:"cases"`
			}
			d := json.NewDecoder(bytes.NewReader(b))
			d.UseNumber()
			if err := d.Decode(&f); err != nil {
				panic(err)
			}
			for _, c := range f.Cases {
				out = append(out, Case{name, c})
			}
		}
		for name, g := range generated {
			for _, c := range g() {
				out = append(out, Case{name, c})
			}
		}
		return out
	}
}
