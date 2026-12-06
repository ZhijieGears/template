// Package own calls this Gear in process. Prepare turns a case into the generated request once, outside the timing
// (devkit v0.12.9 README, bench/); the Run functions only call the operation.
package own

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/template"
	"github.com/ZhijieGears/template/gen"
)

var gear = sync.OnceValue(func() *template.Gear {
	dir := filepath.Join(os.TempDir(), "template-bench-data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	g, _, err := template.New(dir, gearkit.Config{})
	if err != nil {
		panic(err)
	}
	return g
})

var ctx = context.Background()

func body(c map[string]any) []byte {
	b, ok := c["request"].(map[string]any)
	if !ok {
		b = map[string]any{}
		if p, ok := c["params"].(map[string]any); ok {
			for k, v := range p {
				b[k] = v
			}
		}
		b["data"] = []any{c["data"]}
	}
	j, err := json.Marshal(b)
	if err != nil {
		panic(err)
	}
	return j
}

func PrepareFill(c map[string]any) any {
	var r gen.FillRequest
	if err := r.UnmarshalJSON(body(c)); err != nil {
		panic(err)
	}
	return &r
}

func PrepareText(c map[string]any) any {
	var r gen.TextRequest
	if err := r.UnmarshalJSON(body(c)); err != nil {
		panic(err)
	}
	return &r
}

type batch struct {
	operation string
	request   *gen.FillRequest
}

func PrepareBatch(c map[string]any) any {
	op, _ := c["operation"].(string)
	r, _ := PrepareFill(c).(*gen.FillRequest)
	return batch{op, r}
}

func fill(in any) *gen.FillRequest {
	r, _ := in.(*gen.FillRequest)
	return r
}

func first(r *gen.FillResponse) *gen.FileResult { return &r.Results[0] }

func FillDocx(in any) any {
	r, _ := gear().FillDocx(ctx, fill(in))
	return first(r)
}

func FillXlsx(in any) any {
	r, _ := gear().FillXlsx(ctx, fill(in))
	return first(r)
}

func FillPptx(in any) any {
	r, _ := gear().FillPptx(ctx, fill(in))
	return first(r)
}

func Batch(in any) any {
	b, _ := in.(batch)
	g := gear()
	var r *gen.FillResponse
	switch b.operation {
	case "fillDocx":
		r, _ = g.FillDocx(ctx, b.request)
	case "fillXlsx":
		r, _ = g.FillXlsx(ctx, b.request)
	default:
		r, _ = g.FillPptx(ctx, b.request)
	}
	return r
}

func RenderText(in any) any {
	r, _ := in.(*gen.TextRequest)
	t, _ := gear().RenderText(ctx, r)
	return t
}
