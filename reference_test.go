package template

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ZhijieGears/template/internal/casejson"
)

// referenceFile holds another implementation's output on the cases of one case file (launchpad
// docs/platform/gears.md section 2.4, differential checks kept as tests). Only its outputs are stored: it needs
// another runtime. Each entry names its case by note and holds a filled file (base64) or the error it gave; skip
// is a case the reference cannot express, differs one where its output is known to differ; both say why. A reference
// only renders or fails, so what is compared is whether a data set gives a file and the file read back as the cases
// describe it, never this Gear's problem codes.
type referenceFile struct {
	Reference struct {
		Name     string `json:"name"`
		Version  string `json:"version"`
		Runtime  string `json:"runtime"`
		Settings string `json:"settings"`
	} `json:"reference"`
	Cases   string           `json:"cases"`
	Entries []referenceEntry `json:"entries"`
}

type referenceEntry struct {
	Note    string `json:"note"`
	File    string `json:"file"`
	Error   string `json:"error"`
	Differs string `json:"differs"`
	Skip    string `json:"skip"`
}

func readReference(t *testing.T, path string) referenceFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f referenceFile
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if f.Reference.Name == "" || f.Reference.Version == "" || f.Reference.Runtime == "" || f.Cases == "" {
		t.Fatalf("%s: the reference's name, version, runtime and case file must be given", path)
	}
	return f
}

func referenceAgrees(e referenceEntry, c map[string]any) (bool, error) {
	want, hasFile := c["file"]
	if e.Error != "" {
		return !hasFile, nil
	}
	if !hasFile {
		return false, nil
	}
	got := map[string]any{"file": e.File}
	if err := described(got); err != nil {
		return false, err
	}
	return casejson.Same(got["file"], want), nil
}

func TestReferenceOutputs(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("tests", "sources", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no reference outputs in tests/sources: %v", err)
	}
	for _, path := range paths {
		f := readReference(t, path)
		byNote := map[string]map[string]any{}
		for _, c := range readCases(t, filepath.Join("tests", "cases", f.Cases)).Cases {
			note, _ := c["note"].(string)
			byNote[note] = c
		}
		seen := map[string]bool{}
		for _, e := range f.Entries {
			c, ok := byNote[e.Note]
			switch {
			case seen[e.Note]:
				t.Errorf("%s: %q is listed twice", path, e.Note)
				continue
			case !ok:
				t.Errorf("%s: %q is no case of %s", path, e.Note, f.Cases)
				continue
			}
			seen[e.Note] = true
			if e.Skip != "" {
				if e.File != "" || e.Error != "" || e.Differs != "" {
					t.Errorf("%s: %q is skipped, so it holds no output and no difference", path, e.Note)
				}
				continue
			}
			if e.File == "" && e.Error == "" {
				t.Errorf("%s: %q has no output and no reason to skip it", path, e.Note)
				continue
			}
			agrees, err := referenceAgrees(e, c)
			switch {
			case err != nil:
				t.Errorf("%s: %q: %v", path, e.Note, err)
			case agrees && e.Differs != "":
				t.Errorf("%s: %q is marked differs (%s) but agrees: drop the mark", path, e.Note, e.Differs)
			case !agrees && e.Differs == "":
				t.Errorf("%s: %q: %s %s disagrees with the case (error %q)", path, e.Note, f.Reference.Name, f.Reference.Version, e.Error)
			}
		}
		for note := range byNote {
			if !seen[note] {
				t.Errorf("%s: case %q has no entry", path, note)
			}
		}
	}
}
