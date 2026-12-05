package own

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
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

type request interface{ UnmarshalJSON([]byte) error }

var requests sync.Map

func requestOf[R any, P interface {
	*R
	request
}](c map[string]any) P {
	body, ok := c["request"].(map[string]any)
	if !ok {
		body = map[string]any{}
		if p, ok := c["params"].(map[string]any); ok {
			for k, v := range p {
				body[k] = v
			}
		}
		body["data"] = []any{c["data"]}
	}
	b, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	key := reflect.TypeFor[R]().Name() + string(b)
	if v, ok := requests.Load(key); ok {
		if cached, ok := v.(P); ok {
			return cached
		}
	}
	var r R
	p := P(&r)
	if err := p.UnmarshalJSON(b); err != nil {
		panic(err)
	}
	requests.Store(key, p)
	return p
}

var ctx = context.Background()

func first(r *gen.FillResponse) *gen.FileResult { return &r.Results[0] }

func FillDocx(c map[string]any) any {
	r, _ := gear().FillDocx(ctx, requestOf[gen.FillRequest](c))
	return first(r)
}

func FillXlsx(c map[string]any) any {
	r, _ := gear().FillXlsx(ctx, requestOf[gen.FillRequest](c))
	return first(r)
}

func FillPptx(c map[string]any) any {
	r, _ := gear().FillPptx(ctx, requestOf[gen.FillRequest](c))
	return first(r)
}

func Batch(c map[string]any) any {
	g, req := gear(), requestOf[gen.FillRequest](c)
	var r *gen.FillResponse
	switch c["operation"] {
	case "fillDocx":
		r, _ = g.FillDocx(ctx, req)
	case "fillXlsx":
		r, _ = g.FillXlsx(ctx, req)
	default:
		r, _ = g.FillPptx(ctx, req)
	}
	return r
}

func RenderText(c map[string]any) any {
	r, _ := gear().RenderText(ctx, requestOf[gen.TextRequest](c))
	return r
}
