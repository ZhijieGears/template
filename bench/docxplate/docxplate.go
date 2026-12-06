// Package docxplate fills the docx cases with github.com/bobiverse/docxplate v1.4.8. Its language (README of
// v1.4.8) has no sections: a placeholder naming a list field, {{list.field}}, repeats the paragraph or table row
// that holds it, and conditions are triggers that remove a row, list or table. Before the template is opened, the
// adapter rewrites the one shape that maps onto that mechanically: a {{#list}} section over a list whose tags stand
// alone in the paragraphs around one paragraph, or that opens and closes inside one table row, loses its tags and
// its inner {{x}} become {{list.x}} ({{.}} becomes {{list}}). The rewrite is cached per case, so the timing is
// docxplate's own work. The data goes in as JSON: given a map, Template.Params in v1.4.8 skips the walk that names
// the nested parameters (JSONToParams does it), and no {{list.x}} is found.
package docxplate

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/bobiverse/docxplate"
)

var rewritten sync.Map

func Fill(c map[string]any) any {
	data, _ := c["data"].(map[string]any)
	key := reflect.ValueOf(c).Pointer()
	tpl, ok := rewritten.Load(key)
	if !ok {
		p, _ := c["params"].(map[string]any)
		s, _ := p["template"].(string)
		raw, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return map[string]any{"problems": []map[string]any{{"code": "file"}}}
		}
		tpl, _ = rewritten.LoadOrStore(key, rewrite(raw, data))
	}
	b, _ := tpl.([]byte)
	return fill(b, data)
}

func fill(tpl []byte, data map[string]any) (out any) {
	defer func() {
		if recover() != nil {
			out = map[string]any{"problems": []map[string]any{{"code": "tag"}}}
		}
	}()
	t, err := docxplate.OpenTemplateWithBytes(tpl)
	if err != nil {
		return map[string]any{"problems": []map[string]any{{"code": "file"}}}
	}
	j, err := json.Marshal(data)
	if err != nil {
		return map[string]any{"problems": []map[string]any{{"code": "value"}}}
	}
	t.Params(j)
	b, err := t.Bytes()
	if err != nil {
		return map[string]any{"problems": []map[string]any{{"code": "file"}}}
	}
	return map[string]any{"problems": []any{}, "file": b}
}

var (
	paragraph = regexp.MustCompile(`(?s)<w:p[ >].*?</w:p>`)
	row       = regexp.MustCompile(`(?s)<w:tr[ >].*?</w:tr>`)
	text      = regexp.MustCompile(`(?s)<w:t[ >][^<]*</w:t>`)
	tag       = regexp.MustCompile(`\{\{([#/]?)([^{}]*)\}\}`)
)

func rewrite(tpl []byte, data map[string]any) []byte {
	zr, err := zip.NewReader(bytes.NewReader(tpl), int64(len(tpl)))
	if err != nil {
		return tpl
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return tpl
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return tpl
		}
		if strings.HasPrefix(f.Name, "word/") && strings.HasSuffix(f.Name, ".xml") {
			b = []byte(rows(paragraphs(string(b), data), data))
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			return tpl
		}
		if _, err := w.Write(b); err != nil {
			return tpl
		}
	}
	if err := zw.Close(); err != nil {
		return tpl
	}
	return buf.Bytes()
}

func plain(xml string) string {
	var s strings.Builder
	for _, t := range text.FindAllString(xml, -1) {
		s.WriteString(t[strings.IndexByte(t, '>')+1 : len(t)-len("</w:t>")])
	}
	return s.String()
}

func isList(data map[string]any, name string) bool {
	_, ok := data[name].([]any)
	return ok
}

func prefix(xml, list string) string {
	return tag.ReplaceAllStringFunc(xml, func(m string) string {
		g := tag.FindStringSubmatch(m)
		switch {
		case g[1] != "":
			return m
		case g[2] == ".":
			return "{{" + list + "}}"
		default:
			return "{{" + list + "." + g[2] + "}}"
		}
	})
}

func paragraphs(xml string, data map[string]any) string {
	locs := paragraph.FindAllStringIndex(xml, -1)
	for i := len(locs) - 3; i >= 0; i-- {
		open, body, end := xml[locs[i][0]:locs[i][1]], xml[locs[i+1][0]:locs[i+1][1]], xml[locs[i+2][0]:locs[i+2][1]]
		g := tag.FindStringSubmatch(plain(open))
		if g == nil || g[1] != "#" || plain(open) != g[0] || plain(end) != "{{/"+g[2]+"}}" || !isList(data, g[2]) ||
			xml[locs[i][1]:locs[i+1][0]] != "" || xml[locs[i+1][1]:locs[i+2][0]] != "" {
			continue
		}
		xml = xml[:locs[i][0]] + prefix(body, g[2]) + xml[locs[i+2][1]:]
		locs = paragraph.FindAllStringIndex(xml, -1)
		if i > len(locs)-3 {
			i = len(locs) - 2
		}
	}
	return xml
}

func rows(xml string, data map[string]any) string {
	return row.ReplaceAllStringFunc(xml, func(r string) string {
		g := tag.FindStringSubmatch(plain(r))
		if g == nil || g[1] != "#" || !isList(data, g[2]) || !strings.HasSuffix(plain(r), "{{/"+g[2]+"}}") {
			return r
		}
		r = strings.Replace(r, g[0], "", 1)
		r = strings.Replace(r, "{{/"+g[2]+"}}", "", 1)
		return prefix(r, g[2])
	})
}
