package ops

import (
	"context"
	"errors"
	"strings"

	"github.com/ZhijieGears/template/gen"
)

type tnodeKind uint8

const (
	tText tnodeKind = iota
	tValue
	tSection
	tPartial
)

type tnode struct {
	kind     tnodeKind
	text     string
	tag      tag
	escape   bool
	children []tnode
	indent   string
}

// standaloneKinds are the tags that take their line with them when alone on it (Mustache specification v1.4.3,
// sections.yml, inverted.yml, comments.yml, partials.yml, delimiters.yml: "Standalone Lines").
func standalone(k tagKind) bool {
	return k == tagSection || k == tagInverted || k == tagClose || k == tagComment || k == tagPartial || k == tagDelims
}

// parseText parses a Mustache template.
func parseText(src string) ([]tnode, error) {
	open, shut := "{{", "}}"
	type frame struct {
		node  tnode
		nodes []tnode
	}
	var stack []frame
	var nodes []tnode
	pos, lastTagEnd := 0, 0
	for {
		t, ok, err := nextTag(src, pos, open, shut)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		if t.Kind == tagImage {
			return nil, &RenderError{Code: ProblemTag, Tag: t.Text}
		}
		textEnd, next := t.Start, t.End
		indent := ""
		if standalone(t.Kind) {
			lineStart := strings.LastIndexByte(src[:t.Start], '\n') + 1
			lineEnd := len(src)
			if i := strings.IndexByte(src[t.End:], '\n'); i >= 0 {
				lineEnd = t.End + i + 1
			}
			before, after := src[lineStart:t.Start], strings.TrimRight(src[t.End:lineEnd], "\r\n")
			if lastTagEnd <= lineStart && blank(before) && blank(after) && (lineEnd == len(src) || strings.HasSuffix(src[t.End:lineEnd], "\n")) {
				textEnd, next, indent = lineStart, lineEnd, before
			}
		}
		if textEnd > pos {
			nodes = append(nodes, tnode{kind: tText, text: src[pos:textEnd]})
		}
		pos, lastTagEnd = next, t.End
		switch t.Kind {
		case tagValue, tagRaw:
			nodes = append(nodes, tnode{kind: tValue, tag: t, escape: t.Kind == tagValue})
		case tagSection, tagInverted:
			stack = append(stack, frame{node: tnode{kind: tSection, tag: t}, nodes: nodes})
			nodes = nil
		case tagClose:
			if len(stack) == 0 || stack[len(stack)-1].node.tag.Name != t.Name {
				return nil, &RenderError{Code: ProblemSection, Tag: t.Text}
			}
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			f.node.children = nodes
			nodes = append(f.nodes, f.node)
		case tagPartial:
			nodes = append(nodes, tnode{kind: tPartial, tag: t, indent: indent})
		case tagDelims:
			open, shut = t.Open, t.Shut
		case tagComment, tagImage:
		}
	}
	if len(stack) > 0 {
		return nil, &RenderError{Code: ProblemSection, Tag: stack[len(stack)-1].node.tag.Text}
	}
	if pos < len(src) {
		nodes = append(nodes, tnode{kind: tText, text: src[pos:]})
	}
	return nodes, nil
}

func blank(s string) bool { return strings.Trim(s, " \t") == "" }

// TextTemplate is a parsed renderText request: the template and its partials.
type TextTemplate struct {
	nodes    []tnode
	partials map[string]string
	parsed   map[[2]string][]tnode
	escape   bool
}

func ParseTextTemplate(src string, partials map[string]string, escape bool, l Limits) (*TextTemplate, error) {
	n := len(src)
	for _, p := range partials {
		n += len(p)
	}
	if n > l.TemplateBytes {
		return nil, &RenderError{Code: ProblemTooLarge}
	}
	nodes, err := parseText(src)
	if err != nil {
		return nil, err
	}
	return &TextTemplate{nodes: nodes, partials: partials, parsed: map[[2]string][]tnode{}, escape: escape}, nil
}

func (t *TextTemplate) Render(ctx context.Context, data map[string]any, l Limits) (string, error) {
	r := &textRender{t: t, b: NewBudget(ctx, l)}
	if err := r.nodes(t.nodes, stack{data}); err != nil {
		return "", err
	}
	return r.out.String(), nil
}

type textRender struct {
	t   *TextTemplate
	b   *Budget
	out strings.Builder
}

func (r *textRender) write(s string) error {
	r.out.WriteString(s)
	return r.b.Wrote(len(s))
}

func (r *textRender) nodes(nodes []tnode, s stack) error {
	for i := range nodes {
		n := &nodes[i]
		if err := r.b.Tick(); err != nil {
			return err
		}
		switch n.kind {
		case tText:
			if err := r.write(n.text); err != nil {
				return err
			}
		case tValue:
			v, ok := text(s.lookup(n.tag.Name))
			if !ok {
				return &RenderError{Code: ProblemValue, Tag: n.tag.Text}
			}
			if n.escape && r.t.escape {
				v = escapeHTML(v)
			}
			if err := r.write(v); err != nil {
				return err
			}
		case tSection:
			if err := r.section(n, s); err != nil {
				return err
			}
		case tPartial:
			if err := r.partial(n, s); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *textRender) section(n *tnode, s stack) error {
	items, push := sectionItems(&n.tag, s.lookup(n.tag.Name))
	if len(items) == 0 {
		return nil
	}
	if err := r.b.Enter(n.tag.Text); err != nil {
		return err
	}
	for _, it := range items {
		if err := r.b.Iterate(n.tag.Text); err != nil {
			return err
		}
		inner := s
		if push {
			inner = append(s[:len(s):len(s)], it)
		}
		if err := r.nodes(n.children, inner); err != nil {
			return err
		}
	}
	r.b.Leave()
	return nil
}

func (r *textRender) partial(n *tnode, s stack) error {
	src, ok := r.t.partials[n.tag.Name]
	if !ok {
		return nil
	}
	key := [2]string{n.tag.Name, n.indent}
	nodes, ok := r.t.parsed[key]
	if !ok {
		var err error
		if nodes, err = parseText(indentLines(src, n.indent)); err != nil {
			return err
		}
		r.t.parsed[key] = nodes
	}
	if err := r.b.Enter(n.tag.Text); err != nil {
		return err
	}
	if err := r.b.Iterate(n.tag.Text); err != nil {
		return err
	}
	if err := r.nodes(nodes, s); err != nil {
		return err
	}
	r.b.Leave()
	return nil
}

// indentLines puts indent before every line of a standalone partial (Mustache specification v1.4.3,
// partials.yml "Standalone Indentation").
func indentLines(s, indent string) string {
	if indent == "" {
		return s
	}
	var b strings.Builder
	for line := range strings.SplitAfterSeq(s, "\n") {
		if line != "" {
			b.WriteString(indent)
			b.WriteString(line)
		}
	}
	return b.String()
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func escapeHTML(s string) string {
	if !strings.ContainsAny(s, `&<>"'`) {
		return s
	}
	return htmlEscaper.Replace(s)
}

// RenderText renders the template with each data set.
func RenderText(ctx context.Context, req *gen.TextRequest, l Limits) ([]gen.TextResult, error) {
	out := make([]gen.TextResult, len(req.Data))
	t, err := ParseTextTemplate(req.Template, req.Partials.Or(nil), req.Escape.Or(gen.TextRequestEscapeHTML) == gen.TextRequestEscapeHTML, l)
	if err != nil {
		return everyResult(out, err, func(p []gen.RenderProblem) gen.TextResult { return gen.TextResult{Problems: p} })
	}
	for i, item := range req.Data {
		data, err := Data(item)
		if err != nil {
			return nil, &RequestError{Detail: err.Error()}
		}
		s, err := t.Render(ctx, data, l)
		if err != nil {
			p, err := problemsOf(err)
			if err != nil {
				return nil, err
			}
			out[i] = gen.TextResult{Problems: p}
			continue
		}
		out[i] = gen.TextResult{Problems: []gen.RenderProblem{}, Text: gen.NewOptString(s)}
	}
	return out, nil
}

// problemsOf turns a render's error into its result's problems; the time budget of the request running out, or
// anything unexpected, stays an error of the operation.
func problemsOf(err error) ([]gen.RenderProblem, error) {
	if re := (*RenderError)(nil); errors.As(err, &re) {
		return []gen.RenderProblem{re.Problem()}, nil
	}
	if fe := (*FileError)(nil); errors.As(err, &fe) {
		return []gen.RenderProblem{{Code: fe.Problem}}, nil
	}
	return nil, err
}

func everyResult[R any](out []R, err error, f func([]gen.RenderProblem) R) ([]R, error) {
	p, err := problemsOf(err)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i] = f(p)
	}
	return out, nil
}
