// Package mustache renders the text cases with github.com/cbroglie/mustache v1.4.2: the template is parsed once per
// request and rendered with each data set, as the Gear does; the cases are decoded
// with json.Number, so a number renders as its JSON text.
package mustache

import (
	"errors"

	"github.com/cbroglie/mustache"
)

// guarded counts the partials one render includes: cbroglie/mustache v1.4.2 fetches and parses a partial each time
// it is included and has no depth limit, so a partial that includes itself overflows the Go stack, a fatal error the
// comparison cannot recover from. The adapter stops a render after 10000 inclusions instead.
type guarded struct {
	partials map[string]string
	n        int
}

var errInclusions = errors.New("too many partial inclusions")

func (g *guarded) Get(name string) (string, error) {
	g.n++
	if g.n > 10000 {
		return "", errInclusions
	}
	return g.partials[name], nil
}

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
	raw := req["escape"] == "none"
	data, _ := req["data"].([]any)
	out := make([]result, len(data))
	g := &guarded{partials: partials}
	t, err := mustache.ParseStringPartialsRaw(src, g, raw)
	for i, d := range data {
		g.n = 0
		if err != nil {
			out[i].Problems = []map[string]any{{"code": "tag"}}
			continue
		}
		s, err := t.Render(d)
		if err != nil {
			out[i].Problems = []map[string]any{{"code": "value"}}
			continue
		}
		out[i] = result{Problems: []map[string]any{}, Text: &s}
	}
	return map[string]any{"results": out}
}
