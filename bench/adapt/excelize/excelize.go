// Package excelize fills the streamed sheet with excelize v2.11.1: it has no template language, so this adapter
// finds the row section and the placeholders itself and writes every row through excelize's StreamWriter.
package excelize

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"
)

var placeholder = regexp.MustCompile(`\{\{([#/]?)([^{}]+)\}\}`)

type input struct {
	template []byte
	data     map[string]any
}

func Prepare(c map[string]any) any {
	p, _ := c["params"].(map[string]any)
	s, _ := p["template"].(string)
	tpl, _ := base64.StdEncoding.DecodeString(s)
	data, _ := c["data"].(map[string]any)
	return input{tpl, data}
}

func Run(v any) any {
	in, _ := v.(input)
	out, err := fill(in.template, in.data)
	if err != nil {
		return nil
	}
	return out
}

func fill(tpl []byte, data map[string]any) ([]byte, error) {
	f, err := excelize.OpenReader(bytes.NewReader(tpl))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	styles := make([][]int, len(rows))
	for r, row := range rows {
		styles[r] = make([]int, len(row))
		for col := range row {
			name, err := excelize.CoordinatesToCellName(col+1, r+1)
			if err != nil {
				return nil, err
			}
			if styles[r][col], err = f.GetCellStyle(sheet, name); err != nil {
				return nil, err
			}
		}
	}
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return nil, err
	}
	at := 1
	write := func(r int, scope map[string]any) error {
		cells := make([]any, len(rows[r]))
		for col, text := range rows[r] {
			cells[col] = excelize.Cell{StyleID: styles[r][col], Value: value(text, scope, data)}
		}
		name, err := excelize.CoordinatesToCellName(1, at)
		if err != nil {
			return err
		}
		at++
		return sw.SetRow(name, cells)
	}
	for r, row := range rows {
		if len(row) == 0 {
			at++
			continue
		}
		m := placeholder.FindStringSubmatch(row[0])
		if m == nil || m[1] != "#" {
			if err := write(r, nil); err != nil {
				return nil, err
			}
			continue
		}
		items, _ := data[m[2]].([]any)
		for _, it := range items {
			scope, _ := it.(map[string]any)
			if err := write(r, scope); err != nil {
				return nil, err
			}
		}
	}
	if err := sw.Flush(); err != nil {
		return nil, err
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func lookup(name string, scope, data map[string]any) any {
	if v, ok := scope[name]; ok {
		return v
	}
	return data[name]
}

func value(text string, scope, data map[string]any) any {
	text = placeholder.ReplaceAllStringFunc(text, func(t string) string {
		if m := placeholder.FindStringSubmatch(t); m[1] != "" {
			return ""
		}
		return t
	})
	if m := placeholder.FindStringSubmatch(text); m != nil && m[0] == text {
		return lookup(strings.TrimSpace(m[2]), scope, data)
	}
	return placeholder.ReplaceAllStringFunc(text, func(t string) string {
		return fmt.Sprint(lookup(strings.TrimSpace(placeholder.FindStringSubmatch(t)[2]), scope, data))
	})
}
