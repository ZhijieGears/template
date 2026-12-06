package ops

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestTagErrorsNameTheTag(t *testing.T) {
	for _, c := range []struct{ s, tag string }{
		{"{{}}x", "{{}}"},
		{"{{=}}x", "{{=}}"},
		{"{{=<% %>}}x", "{{=<% %>}}"},
		{"{{=<% %>=}}", ""},
		{"{{" + strings.Repeat("a", 38), "{{" + strings.Repeat("a", 38)},
		{"{{" + strings.Repeat("a", 39), "{{" + strings.Repeat("a", 38)},
		{"{{" + strings.Repeat("a", 37) + "é", "{{" + strings.Repeat("a", 37)},
	} {
		_, _, err := nextTag(c.s, 0, "{{", "}}")
		var got string
		if re := (*RenderError)(nil); errors.As(err, &re) {
			got = re.Tag
			if re.Error() != string(re.Code)+"  "+re.Tag {
				t.Errorf("error text %q", re.Error())
			}
		} else if err != nil {
			t.Fatalf("%s: %v", c.s, err)
		}
		if got != c.tag {
			t.Errorf("%q: tag %q, want %q", c.s, got, c.tag)
		}
	}
	if e := (&RenderError{Code: ProblemTag, Part: "/p", Tag: "{{x"}); e.Error() != "tag /p {{x" {
		t.Errorf("error text %q", e.Error())
	}
}

func TestBudgetAllowsItsLimits(t *testing.T) {
	l := DefaultLimits()
	l.Iterations, l.Depth, l.OutputBytes = 3, 2, 10
	b := NewBudget(context.Background(), l)
	for i := range 3 {
		if err := b.Iterate("{{#a}}"); err != nil {
			t.Fatalf("iteration %d: %v", i+1, err)
		}
	}
	if err := b.Iterate("{{#a}}"); problemOf2(err) != string(ProblemIterations) {
		t.Errorf("fourth iteration: %v", err)
	}
	if b.Enter("a") != nil || b.Enter("b") != nil {
		t.Error("depth 2 refused")
	}
	if err := b.Enter("c"); problemOf2(err) != string(ProblemDepth) {
		t.Errorf("depth 3: %v", err)
	}
	b.Leave()
	b.Leave()
	if b.Enter("d") != nil {
		t.Error("leaving did not free the depth")
	}
	if b.Wrote(10) != nil {
		t.Error("10 bytes refused")
	}
	if err := b.Wrote(1); problemOf2(err) != string(ProblemOutput) {
		t.Errorf("11 bytes: %v", err)
	}
}

func TestBudgetLooksAtTheClockEvery256Steps(t *testing.T) {
	l := DefaultLimits()
	l.TimeMS = 1
	b := NewBudget(context.Background(), l)
	time.Sleep(5 * time.Millisecond)
	for i := 1; i < 256; i++ {
		if err := b.Tick(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if err := b.Tick(); problemOf2(err) != string(ProblemTime) {
		t.Errorf("step 256: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b = NewBudget(ctx, DefaultLimits())
	var err error
	for range 256 {
		err = b.Tick()
	}
	if ce := (*ErrCanceled)(nil); !errors.As(err, &ce) {
		t.Errorf("canceled: %v", err)
	}
}

func TestTemplateBytesAllowTheirLimit(t *testing.T) {
	l := DefaultLimits()
	l.TemplateBytes = 10
	if _, err := ParseTextTemplate("012345678", map[string]string{"p": "9"}, true, l); err != nil {
		t.Errorf("10 bytes: %v", err)
	}
	if _, err := ParseTextTemplate("0123456789", map[string]string{"p": "x"}, true, l); err == nil {
		t.Error("11 bytes accepted")
	}
}

func TestClipWithoutARuneStart(t *testing.T) {
	if got := clip(strings.Repeat("\x80", 41)); got != "" {
		t.Errorf("got %q", got)
	}
}
