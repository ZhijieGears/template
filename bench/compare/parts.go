package compare

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/ZhijieGears/template/bench/excelize"
	"github.com/ZhijieGears/template/bench/large"
	"github.com/ZhijieGears/template/bench/mustache"
	"github.com/ZhijieGears/template/bench/own"
	"github.com/ZhijieGears/template/internal/describe"
)

const Own = "自己写"

type Candidate struct {
	Name      string
	Footprint string
	Run       func(c map[string]any) any
	Same      bool
}

type Part struct {
	Name       string
	File       string
	Select     func(c map[string]any) bool
	Input      []string
	Candidates []Candidate
	Generate   func() []map[string]any
	Check      func(got any, k map[string]any) bool
}

var (
	stream  = sync.OnceValue(large.Stream)
	batches = sync.OnceValue(func() []map[string]any { return large.Batches(filepath.Join("..", "..")) })
)

func none(map[string]any) bool { return false }

var Parts = []Part{
	{Name: "docx 模板填充", File: "fill-docx.json", Check: checkFile, Candidates: []Candidate{{Name: Own, Footprint: "own", Run: own.FillDocx}}},
	{Name: "xlsx 模板填充", File: "fill-xlsx.json", Check: checkFile, Candidates: []Candidate{{Name: Own, Footprint: "own", Run: own.FillXlsx}}},
	{Name: "xlsx 大数据流式写", File: "fill-xlsx.json", Select: none, Generate: stream, Check: checkStream, Candidates: []Candidate{
		{Name: Own, Footprint: "own", Run: own.FillXlsx},
		{Name: "excelize", Footprint: "excelize", Run: excelize.Fill, Same: true},
	}},
	{Name: "pptx 模板填充", File: "fill-pptx.json", Check: checkFile, Candidates: []Candidate{{Name: Own, Footprint: "own", Run: own.FillPptx}}},
	{Name: "批量生成", File: "fill-docx.json", Select: none, Generate: batches, Check: checkBatch, Candidates: []Candidate{{Name: Own, Footprint: "own", Run: own.Batch}}},
	{Name: "文本模板沙箱渲染", File: "render-text.json", Check: checkText, Candidates: []Candidate{
		{Name: Own, Footprint: "own", Run: own.RenderText},
		{Name: "cbroglie/mustache", Footprint: "mustache", Run: mustache.Render, Same: true},
	}},
}

func Find(names []string) ([]Part, error) {
	if len(names) == 0 {
		return Parts, nil
	}
	var out []Part
	for _, n := range names {
		i := slices.IndexFunc(Parts, func(p Part) bool { return p.Name == n })
		if i < 0 {
			return nil, fmt.Errorf("no part named %q", n)
		}
		out = append(out, Parts[i])
	}
	return out, nil
}

func (p Part) OwnIndex() int {
	return slices.IndexFunc(p.Candidates, func(c Candidate) bool { return c.Name == Own })
}

func (p Part) Cases(root string) ([]map[string]any, error) {
	b, err := os.ReadFile(filepath.Join(root, "tests", "cases", p.File))
	if err != nil {
		return nil, err
	}
	var f struct {
		Cases []map[string]any `json:"cases"`
	}
	if err := decode(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", p.File, err)
	}
	var out []map[string]any
	for _, c := range f.Cases {
		if p.Select == nil || p.Select(c) {
			out = append(out, c)
		}
	}
	if p.Generate != nil {
		out = append(out, p.Generate()...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no cases in %s and none generated", p.Name, p.File)
	}
	return out, nil
}

func (p Part) Passes(c Candidate, k map[string]any) (pass bool) {
	defer func() {
		if recover() != nil {
			pass = false
		}
	}()
	if p.Check != nil {
		return p.Check(c.Run(k), k)
	}
	b, err := json.Marshal(c.Run(k))
	if err != nil {
		return false
	}
	var got any
	if err := json.Unmarshal(b, &got); err != nil {
		return false
	}
	want := map[string]any{}
	for f, v := range k {
		if f != "params" && f != "note" && !slices.ContainsFunc(p.Input, func(in string) bool { return strings.Split(in, ":")[0] == f }) {
			want[f] = v
		}
	}
	return reflect.DeepEqual(got, want)
}

// decode keeps numbers as their JSON text (json.Number), as the Gear reads data: 1.10 stays 1.10.
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}

func normal(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out any
	if err := decode(b, &out); err != nil {
		panic(err)
	}
	return out
}

func described(file string) any {
	data, err := base64.StdEncoding.DecodeString(file)
	if err != nil {
		panic(err)
	}
	d, err := describe.File(data)
	if err != nil {
		panic(err)
	}
	return normal(d)
}

func result(r any) any {
	m, _ := normal(r).(map[string]any)
	if f, ok := m["file"].(string); ok {
		m["file"] = described(f)
	}
	return m
}

func checkFile(got any, k map[string]any) bool {
	want := map[string]any{"problems": k["problems"]}
	if f, ok := k["file"]; ok {
		want["file"] = f
	}
	return reflect.DeepEqual(result(got), normal(want))
}

func checkBatch(got any, k map[string]any) bool {
	m, _ := normal(got).(map[string]any)
	rs, _ := m["results"].([]any)
	for i, r := range rs {
		rs[i] = result(r)
	}
	return reflect.DeepEqual(rs, normal(k["results"]))
}

func checkText(got any, k map[string]any) bool {
	return reflect.DeepEqual(normal(got), normal(map[string]any{"results": k["results"]}))
}

func checkStream(got any, k map[string]any) bool {
	var file string
	switch g := got.(type) {
	case []byte:
		file = base64.StdEncoding.EncodeToString(g)
	default:
		m, _ := normal(g).(map[string]any)
		file, _ = m["file"].(string)
	}
	d, _ := described(file).(map[string]any)
	sheets, _ := d["sheets"].([]any)
	sheet, _ := sheets[0].(map[string]any)
	return reflect.DeepEqual(sheet["cells"], normal(k["cells"]))
}
