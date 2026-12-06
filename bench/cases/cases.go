package cases

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/template/bench/large"
	"github.com/ZhijieGears/template/internal/casejson"
)

type Source struct {
	File     string
	Select   func(c map[string]any) bool
	Generate func() []map[string]any
}

var Sources = map[string]Source{
	"docx 模板填充":   {File: "fill-docx.json"},
	"xlsx 模板填充":   {File: "fill-xlsx.json"},
	"xlsx 大数据流式写": {Generate: large.Stream},
	"pptx 模板填充":   {File: "fill-pptx.json"},
	"批量生成":        {Generate: large.Batches},
	"文本模板沙箱渲染":    {File: "render-text.json"},
}

func Of(part string) (Source, error) {
	s, ok := Sources[part]
	if !ok {
		return Source{}, fmt.Errorf("no case source for part %q in bench/cases", part)
	}
	return s, nil
}

func (s Source) Read(part, root string) ([]map[string]any, error) {
	var out []map[string]any
	if s.File != "" {
		b, err := os.ReadFile(filepath.Join(root, "tests", "cases", s.File))
		if err != nil {
			return nil, err
		}
		var f struct {
			Cases []map[string]any `json:"cases"`
		}
		if err := casejson.Decode(b, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", s.File, err)
		}
		for _, c := range f.Cases {
			if s.Select == nil || s.Select(c) {
				out = append(out, c)
			}
		}
	}
	if s.Generate != nil {
		out = append(out, s.Generate()...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no cases selected from the file %q and none generated", part, s.File)
	}
	return out, nil
}
