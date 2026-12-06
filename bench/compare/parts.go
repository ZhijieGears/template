package compare

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/template/bench/adapt/docxplate"
	"github.com/ZhijieGears/template/bench/adapt/excelize"
	"github.com/ZhijieGears/template/bench/adapt/gomustache"
	"github.com/ZhijieGears/template/bench/adapt/mustache"
	"github.com/ZhijieGears/template/bench/adapt/own"
	"github.com/ZhijieGears/template/bench/cases"
	"github.com/ZhijieGears/template/internal/casejson"
	"github.com/ZhijieGears/template/internal/describe"
)

const Own = "自己写"

type Candidate struct {
	Name      string
	Footprint string
	Prepare   func(c map[string]any) any
	Run       func(in any) any
	Same      bool
}

func (c Candidate) Input(k map[string]any) any {
	if c.Prepare == nil {
		return k
	}
	return c.Prepare(k)
}

type Part struct {
	Name       string
	Input      []string
	Candidates []Candidate
	Check      func(got any, k map[string]any) bool
}

var Parts = []Part{
	{Name: "docx 模板填充", Check: checkFile, Candidates: []Candidate{
		{Name: Own, Footprint: "own-docx", Prepare: own.PrepareFill, Run: own.FillDocx},
		{Name: "bobiverse/docxplate", Footprint: "docxplate", Prepare: docxplate.Prepare, Run: docxplate.Run, Same: true},
	}},
	{Name: "xlsx 模板填充", Check: checkFile, Candidates: []Candidate{{Name: Own, Footprint: "own-xlsx", Prepare: own.PrepareFill, Run: own.FillXlsx}}},
	{Name: "xlsx 大数据流式写", Check: checkStream, Candidates: []Candidate{
		{Name: Own, Footprint: "own-stream", Prepare: own.PrepareFill, Run: own.FillXlsx},
		{Name: "excelize", Footprint: "excelize", Prepare: excelize.Prepare, Run: excelize.Run, Same: true},
	}},
	{Name: "pptx 模板填充", Check: checkFile, Candidates: []Candidate{{Name: Own, Footprint: "own-pptx", Prepare: own.PrepareFill, Run: own.FillPptx}}},
	{Name: "批量生成", Check: checkBatch, Candidates: []Candidate{{Name: Own, Footprint: "own-batch", Prepare: own.PrepareBatch, Run: own.Batch}}},
	{Name: "文本模板沙箱渲染", Check: checkText, Candidates: []Candidate{
		{Name: Own, Footprint: "own-text", Prepare: own.PrepareText, Run: own.RenderText},
		{Name: "cbroglie/mustache", Footprint: "mustache", Prepare: mustache.Prepare, Run: mustache.Run, Same: true},
		{Name: "go-mustache/mustache", Footprint: "gomustache", Prepare: gomustache.Prepare, Run: gomustache.Run, Same: true},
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
	src, err := cases.Of(p.Name)
	if err != nil {
		return nil, err
	}
	return src.Read(p.Name, root)
}

func (p Part) BenchCandidates(cs []map[string]any) []bench.Candidate {
	out := make([]bench.Candidate, len(p.Candidates))
	for i, c := range p.Candidates {
		out[i] = bench.Candidate{Calls: make([]func(), len(cs)), Pass: make([]bool, len(cs)), Same: c.Same}
		for j, k := range cs {
			in := c.Input(k)
			out[i].Calls[j] = func() { c.Run(in) }
			out[i].Pass[j] = p.Passes(c, in, k)
		}
	}
	return out
}

func (p Part) Passes(c Candidate, in any, k map[string]any) (pass bool) {
	defer func() {
		if recover() != nil {
			pass = false
		}
	}()
	if p.Check != nil {
		return p.Check(c.Run(in), k)
	}
	want := map[string]any{}
	for f, v := range k {
		if f != "params" && f != "note" && !slices.ContainsFunc(p.Input, func(in string) bool { return strings.Split(in, ":")[0] == f }) {
			want[f] = v
		}
	}
	return casejson.Equal(c.Run(in), want)
}

func normal(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out any
	if err := casejson.Decode(b, &out); err != nil {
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
	return casejson.Same(result(got), normal(want))
}

func checkBatch(got any, k map[string]any) bool {
	m, _ := normal(got).(map[string]any)
	rs, _ := m["results"].([]any)
	for i, r := range rs {
		rs[i] = result(r)
	}
	return casejson.Same(rs, normal(k["results"]))
}

func checkText(got any, k map[string]any) bool {
	return casejson.Same(normal(got), normal(map[string]any{"results": k["results"]}))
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
	return casejson.Same(sheet["cells"], normal(k["cells"]))
}
