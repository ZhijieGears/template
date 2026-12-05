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

// Read gives the cases of the named files and of the generators, as the comparison runs them; numbers stay
// json.Number, as the Gear reads them (1.10 stays 1.10).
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
