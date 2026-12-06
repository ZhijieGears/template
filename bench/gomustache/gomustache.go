// Package gomustache renders the text cases with github.com/go-mustache/mustache v0.1.0. Its API (Render, v0.1.0)
// parses the template on every call and has no compiled form, so each data set parses it again; it always escapes
// HTML (no raw mode in v0.1.0), so the cases with escape none fail. The cases are decoded with json.Number, which
// v0.1.0 prints with Go's default formatting, that is as its JSON text.
package gomustache

import (
	"github.com/go-mustache/mustache"
)

type result struct {
	Problems []map[string]any `json:"problems"`
	Text     *string          `json:"text,omitempty"`
}

func Render(c map[string]any) any {
	req, _ := c["request"].(map[string]any)
	src, _ := req["template"].(string)
	partials := map[string]string{}
	if ps, ok := req["partials"].(map[string]any); ok {
		for k, v := range ps {
			partials[k], _ = v.(string)
		}
	}
	data, _ := req["data"].([]any)
	out := make([]result, len(data))
	for i, d := range data {
		s, err := mustache.Render(src, d, partials)
		if err != nil {
			out[i].Problems = []map[string]any{{"code": "tag"}}
			continue
		}
		out[i] = result{Problems: []map[string]any{}, Text: &s}
	}
	return map[string]any{"results": out}
}
