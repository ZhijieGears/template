package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ZhijieGears/template/gen"
)

type tagKind uint8

const (
	tagValue tagKind = iota
	tagRaw
	tagSection
	tagInverted
	tagClose
	tagComment
	tagPartial
	tagDelims
	tagImage
)

// tag is one Mustache tag found in a text: its kind, the field it names (Eq after "=" in {{#name=v}}), the tag
// as written and its byte offsets in the text.
type tag struct {
	Kind       tagKind
	Name       string
	Eq         string
	HasEq      bool
	Text       string
	Start, End int
	Open, Shut string
}

// nextTag finds the first tag of s at or after from with the delimiters open and shut. It returns ok false when
// there is no further tag, and a *RenderError (tag) for one that does not parse.
func nextTag(s string, from int, open, shut string) (tag, bool, error) {
	i := strings.Index(s[from:], open)
	if i < 0 {
		return tag{}, false, nil
	}
	start := from + i
	body := start + len(open)
	t := tag{Start: start}
	closer := shut
	if open == "{{" && strings.HasPrefix(s[body:], "{") {
		closer = "}" + shut
	}
	j := strings.Index(s[body:], closer)
	if j < 0 {
		return tag{}, false, &RenderError{Code: ProblemTag, Tag: clip(s[start:])}
	}
	inner := s[body : body+j]
	t.End = body + j + len(closer)
	t.Text = s[start:t.End]
	if closer != shut {
		t.Kind = tagRaw
		inner = inner[1:]
	} else if inner != "" {
		switch inner[0] {
		case '&':
			t.Kind, inner = tagRaw, inner[1:]
		case '#':
			t.Kind, inner = tagSection, inner[1:]
		case '^':
			t.Kind, inner = tagInverted, inner[1:]
		case '/':
			t.Kind, inner = tagClose, inner[1:]
		case '!':
			t.Kind = tagComment
			return t, true, nil
		case '>':
			t.Kind, inner = tagPartial, inner[1:]
		case '%':
			t.Kind, inner = tagImage, inner[1:]
		case '=':
			if len(inner) < 2 || inner[len(inner)-1] != '=' {
				return tag{}, false, &RenderError{Code: ProblemTag, Tag: t.Text}
			}
			f := strings.Fields(inner[1 : len(inner)-1])
			if len(f) != 2 || strings.Contains(f[0], "=") || strings.Contains(f[1], "=") {
				return tag{}, false, &RenderError{Code: ProblemTag, Tag: t.Text}
			}
			t.Kind, t.Open, t.Shut = tagDelims, f[0], f[1]
			return t, true, nil
		}
	}
	name := strings.TrimSpace(inner)
	if (t.Kind == tagSection || t.Kind == tagInverted) && strings.Contains(name, "=") {
		n, v, _ := strings.Cut(name, "=")
		name, t.Eq, t.HasEq = strings.TrimSpace(n), strings.TrimSpace(v), true
	}
	if name == "" || strings.ContainsAny(name, " \t\r\n") {
		return tag{}, false, &RenderError{Code: ProblemTag, Tag: t.Text}
	}
	t.Name = name
	return t, true, nil
}

func clip(s string) string {
	if len(s) <= 40 {
		return s
	}
	cut := 40
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// RenderError is a problem that ends a render: of the template (Tag says where) or of one data set.
type RenderError struct {
	Code gen.ProblemCode
	Part string
	Tag  string
}

func (e *RenderError) Error() string { return string(e.Code) + " " + e.Part + " " + e.Tag }

func (e *RenderError) Problem() gen.RenderProblem {
	p := gen.RenderProblem{Code: e.Code}
	if e.Part != "" {
		p.Part = gen.NewOptString(e.Part)
	}
	if e.Tag != "" {
		p.Tag = gen.NewOptString(e.Tag)
	}
	return p
}

// Data decodes one data set, keeping numbers as their JSON text.
func Data(item gen.DataSetsItem) (map[string]any, error) {
	out := make(map[string]any, len(item))
	for k, raw := range item {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		var v any
		if err := d.Decode(&v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}

type stack []any

func (s stack) lookup(name string) any {
	if name == "." {
		return s[len(s)-1]
	}
	first, rest, dotted := strings.Cut(name, ".")
	for i := len(s) - 1; i >= 0; i-- {
		m, ok := s[i].(map[string]any)
		if !ok {
			continue
		}
		v, ok := m[first]
		if !ok {
			continue
		}
		for dotted {
			first, rest, dotted = strings.Cut(rest, ".")
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[first]
		}
		return v
	}
	return nil
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	}
	return true
}

// text gives a value as text; ok is false for an object or array.
func text(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", true
	case string:
		return x, true
	case json.Number:
		return string(x), true
	case bool:
		if x {
			return "true", true
		}
		return "false", true
	}
	return "", false
}

// sectionItems gives the contexts a section renders with: one per list item, the value once for another true
// value, none for a false one; an {{#name=v}} section renders once, with no context pushed, when it holds.
func sectionItems(t *tag, v any) (items []any, push bool) {
	if t.HasEq {
		s, ok := text(v)
		if (ok && s == t.Eq) != (t.Kind == tagInverted) {
			return []any{nil}, false
		}
		return nil, false
	}
	if t.Kind == tagInverted {
		if truthy(v) {
			return nil, false
		}
		return []any{nil}, false
	}
	if l, ok := v.([]any); ok {
		return l, true
	}
	if truthy(v) {
		return []any{v}, true
	}
	return nil, false
}

// validXMLChars reports whether s holds only characters XML 1.0 allows (section 2.2 Char).
func validXMLChars(s string) bool {
	for _, r := range s {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF || r == utf8.RuneError {
			return false
		}
	}
	return true
}

// Budget holds the limits of one render.
type Budget struct {
	ctx        context.Context
	l          Limits
	deadline   time.Time
	iterations int64
	depth      int
	out        int64
	steps      int
}

func NewBudget(ctx context.Context, l Limits) *Budget {
	return &Budget{ctx: ctx, l: l, deadline: time.Now().Add(time.Duration(l.TimeMS) * time.Millisecond)}
}

// ErrCanceled ends a render whose request ran out of its time budget; the operation returns the context's error.
type ErrCanceled struct{ Err error }

func (e *ErrCanceled) Error() string { return e.Err.Error() }

func (e *ErrCanceled) Unwrap() error { return e.Err }

func (b *Budget) Iterate(t string) error {
	b.iterations++
	if b.iterations > b.l.Iterations {
		return &RenderError{Code: ProblemIterations, Tag: t}
	}
	return b.Tick()
}

// Tick checks the clock every 256 calls.
func (b *Budget) Tick() error {
	b.steps++
	if b.steps&255 != 0 {
		return nil
	}
	if err := b.ctx.Err(); err != nil {
		return &ErrCanceled{Err: err}
	}
	if time.Now().After(b.deadline) {
		return &RenderError{Code: ProblemTime}
	}
	return nil
}

func (b *Budget) Enter(t string) error {
	b.depth++
	if b.depth > b.l.Depth {
		return &RenderError{Code: ProblemDepth, Tag: t}
	}
	return nil
}

func (b *Budget) Leave() { b.depth-- }

func (b *Budget) Wrote(n int) error {
	b.out += int64(n)
	if b.out > b.l.OutputBytes {
		return &RenderError{Code: ProblemOutput}
	}
	return nil
}
