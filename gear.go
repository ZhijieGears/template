package template

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/template/gen"
	"github.com/ZhijieGears/template/ops"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct {
	limits ops.Limits
}

var _ gen.Handler = (*Gear)(nil)

// New builds the Gear. It has no load units: every operation uses only the template and data of its request.
func New(dataDir string, c gearkit.Config) (*Gear, *gearkit.Units, error) {
	units := gearkit.NewUnits(c)
	if _, err := units.Data(dataDir, Manifest); err != nil {
		return nil, nil, err
	}
	l, err := limitsOf(c)
	if err != nil {
		return nil, nil, err
	}
	g := &Gear{limits: l}
	if err := units.Start(); err != nil {
		return nil, nil, err
	}
	return g, units, nil
}

func limitsOf(c gearkit.Config) (ops.Limits, error) {
	l := ops.DefaultLimits()
	if len(c.Raw) == 0 {
		return l, nil
	}
	var raw struct {
		Limits *ops.Limits `json:"limits"`
	}
	raw.Limits = &l
	if err := json.Unmarshal(c.Raw, &raw); err != nil {
		return l, fmt.Errorf("config: %w", err)
	}
	switch {
	case l.FileBytes < 1 || l.FileBytes > 100<<20:
		return l, errors.New("config: limits.file_bytes must be 1 to 104857600")
	case l.UnpackedBytes < 1 || l.UnpackedBytes > 4<<30:
		return l, errors.New("config: limits.unpacked_bytes must be 1 to 4294967296")
	case l.Parts < 1 || l.Parts > 100000:
		return l, errors.New("config: limits.parts must be 1 to 100000")
	case l.Ratio < 1 || l.Ratio > 1100:
		return l, errors.New("config: limits.ratio must be 1 to 1100")
	case l.TemplateBytes < 1 || l.TemplateBytes > 16<<20:
		return l, errors.New("config: limits.template_bytes must be 1 to 16777216")
	case l.OutputBytes < 1 || l.OutputBytes > 4<<30:
		return l, errors.New("config: limits.output_bytes must be 1 to 4294967296")
	case l.Iterations < 1 || l.Iterations > 1000000000:
		return l, errors.New("config: limits.iterations must be 1 to 1000000000")
	case l.Depth < 1 || l.Depth > 1000:
		return l, errors.New("config: limits.depth must be 1 to 1000")
	case l.TimeMS < 1 || l.TimeMS > 600000:
		return l, errors.New("config: limits.time_ms must be 1 to 600000")
	}
	return l, nil
}

func Open(dataDir string, c gearkit.Config) (http.Handler, error) {
	g, _, err := New(dataDir, c)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

func Handler(g *Gear) (http.Handler, error) {
	return gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
}

func (g *Gear) FillDocx(ctx context.Context, req *gen.FillRequest) (*gen.FillResponse, error) {
	out, err := ops.FillDocx(ctx, req, g.limits)
	if err != nil {
		return nil, err
	}
	return &gen.FillResponse{Results: out}, nil
}

func (g *Gear) FillXlsx(ctx context.Context, req *gen.FillRequest) (*gen.FillResponse, error) {
	out, err := ops.FillXlsx(ctx, req, g.limits)
	if err != nil {
		return nil, err
	}
	return &gen.FillResponse{Results: out}, nil
}

func (g *Gear) FillPptx(ctx context.Context, req *gen.FillRequest) (*gen.FillResponse, error) {
	out, err := ops.FillPptx(ctx, req, g.limits)
	if err != nil {
		return nil, err
	}
	return &gen.FillResponse{Results: out}, nil
}

func (g *Gear) RenderText(ctx context.Context, req *gen.TextRequest) (*gen.TextResponse, error) {
	out, err := ops.RenderText(ctx, req, g.limits)
	if err != nil {
		return nil, err
	}
	return &gen.TextResponse{Results: out}, nil
}

func (g *Gear) NewError(ctx context.Context, err error) *gen.ProblemStatusCode {
	var p gearkit.Problem
	if re := (*ops.RequestError)(nil); errors.As(err, &re) {
		p = gearkit.Problem{Status: http.StatusBadRequest, Code: gearkit.CodeInvalidRequest, Detail: re.Detail}
	} else {
		p = gearkit.ProblemFor(ctx, err)
	}
	return &gen.ProblemStatusCode{StatusCode: p.Status, Response: gen.Problem{
		Type: "about:blank", Status: p.Status, Code: p.Code, Retryable: p.Retryable,
		Detail: gen.NewOptString(p.Detail),
	}}
}
