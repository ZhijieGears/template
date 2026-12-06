package compare

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/ZhijieGears/template/bench/docxplate"
	"github.com/ZhijieGears/template/bench/excelize"
	"github.com/ZhijieGears/template/bench/gomustache"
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
	batches = sync.OnceValue(large.Batches)
)

var Parts = []Part{
	{Name: "docx 模板填充", File: "fill-docx.json", Check: checkFile, Candidates: []Candidate{
		{Name: Own, Footprint: "own", Run: own.FillDocx},
		{Name: "bobiverse/docxplate", Footprint: "docxplate", Run: docxplate.Fill, Same: true},
	}},
	{Name: "xlsx 模板填充", File: "fill-xlsx.json", Check: checkFile, Candidates: []Candidate{{Name: Own, Footprint: "own", Run: own.FillXlsx}}},
	{Name: "xlsx 大数据流式写", Generate: stream, Check: checkStream, Candidates: []Candidate{
		{Name: Own, Footprint: "own", Run: own.FillXlsx},
		{Name: "excelize", Footprint: "excelize", Run: excelize.Fill, Same: true},
	}},
	{Name: "pptx 模板填充", File: "fill-pptx.json", Check: checkFile, Candidates: []Candidate{{Name: Own, Footprint: "own", Run: own.FillPptx}}},
	{Name: "批量生成", Generate: batches, Check: checkBatch, Candidates: []Candidate{{Name: Own, Footprint: "own", Run: own.Batch}}},
	{Name: "文本模板沙箱渲染", File: "render-text.json", Check: checkText, Candidates: []Candidate{
		{Name: Own, Footprint: "own", Run: own.RenderText},
		{Name: "cbroglie/mustache", Footprint: "mustache", Run: mustache.Render, Same: true},
		{Name: "go-mustache/mustache", Footprint: "gomustache", Run: gomustache.Render, Same: true},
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
	var out []map[string]any
	if p.File != "" {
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
		for _, c := range f.Cases {
			if p.Select == nil || p.Select(c) {
				out = append(out, c)
			}
		}
	}
	if p.Generate != nil {
		out = append(out, p.Generate()...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no cases selected from the file %q and none generated", p.Name, p.File)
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
	want := map[string]any{}
	for f, v := range k {
		if f != "params" && f != "note" && !slices.ContainsFunc(p.Input, func(in string) bool { return strings.Split(in, ":")[0] == f }) {
			want[f] = v
		}
	}
	got, err := asJSON(c.Run(k))
	if err != nil {
		return false
	}
	w, err := asJSON(want)
	if err != nil {
		return false
	}
	return same(got, w)
}

func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}

func asJSON(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	return out, decode(b, &out)
}

func same(a, b any) bool {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		rx, okx := new(big.Rat).SetString(string(x))
		ry, oky := new(big.Rat).SetString(string(y))
		return okx && oky && rx.Cmp(ry) == 0
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			if w, ok := y[k]; !ok || !same(v, w) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !same(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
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
	return same(result(got), normal(want))
}

func checkBatch(got any, k map[string]any) bool {
	m, _ := normal(got).(map[string]any)
	rs, _ := m["results"].([]any)
	for i, r := range rs {
		rs[i] = result(r)
	}
	return same(rs, normal(k["results"]))
}

func checkText(got any, k map[string]any) bool {
	return same(normal(got), normal(map[string]any{"results": k["results"]}))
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
	return same(sheet["cells"], normal(k["cells"]))
}
