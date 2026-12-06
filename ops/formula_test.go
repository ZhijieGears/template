package ops

import (
	"strings"
	"testing"
)

// marked writes a parsed formula with each movable reference in «».
func marked(ps []fpiece) string {
	var b strings.Builder
	for _, p := range ps {
		if p.ref == nil {
			b.WriteString(p.lit)
			continue
		}
		b.WriteString("«")
		p.ref.write(&b)
		b.WriteString("»")
	}
	return b.String()
}

// ISO/IEC 29500-1 18.17 Formulas.
func TestFormulaReferences(t *testing.T) {
	for f, want := range map[string]string{
		"A1+$B$2*C$3-$D4":                 "«A1»+«$B$2»*«C$3»-«$D4»",
		"SUM(Sheet1!A1:B2)":               "SUM(«Sheet1!A1:B2»)",
		"'My ''Sheet'''!C3":               "«'My ''Sheet'''!C3»",
		"Sheet.1!A1&x_y!B2":               "«Sheet.1!A1»&«x_y!B2»",
		"é!A1":                            "«é!A1»",
		`"A1"&B2&"say ""C3"""`:            `"A1"&«B2»&"say ""C3"""`,
		`'it''s`:                          `'it''s`,
		`"open`:                           `"open`,
		"Table1[[#This Row],[Qty]]*A1":    "Table1[[#This Row],[Qty]]*«A1»",
		"T[[a]":                           "T[[a]",
		"1:3+$2:$4":                       "«1:3»+«$2:$4»",
		"A:A+1:+2:x":                      "A:A+1:+2:x",
		"LOG10(A1)+A1.5+Z9!":              "LOG10(«A1»)+A1.5+Z9!",
		"XFD1048576+XFE1+A1048577+A0":     "«XFD1048576»+XFE1+A1048577+A0",
		"AAAA1+A123456789+A12345678+A1B2": "AAAA1+A123456789+A12345678+A1B2",
		"a1:b2":                           "«A1:B2»",
		"A1:B2C":                          "«A1»:B2C",
		"Bad!x+Bad!":                      "Bad!x+Bad!",
		"Sheet1:Sheet3!A1+A2":             "Sheet1:Sheet3!A1+«A2»",
		"SUM(Sheet1:Sheet3!A1:B2)":        "SUM(Sheet1:Sheet3!A1:B2)",
		"'Sheet 1:Sheet 3'!A1":            "'Sheet 1:Sheet 3'!A1",
		"[1]Sheet1!A1+A2":                 "[1]Sheet1!A1+«A2»",
		"'[1]My Sheet'!A1+A2":             "'[1]My Sheet'!A1+«A2»",
		"[1]!Name+A2":                     "[1]!Name+«A2»",
		"Z0z9À!A1":                        "«Z0z9À!A1»",
		"Sheet1:!A1":                      "Sheet1:!«A1»",
		"1:2x":                            "1:2x",
		"A000000001+A9":                   "A000000001+«A9»",
	} {
		ps := parseFormula(f)
		if got := marked(ps); got != want {
			t.Errorf("%s: got %s, want %s", f, got, want)
		}
		if f != "a1:b2" {
			if got := joinFormula(ps); got != f {
				t.Errorf("%s comes back as %s", f, got)
			}
		}
	}
	for f, n := range map[string]int{"A1": 1, "A1+S!B2": 3, "(A1)": 3} {
		if ps := parseFormula(f); len(ps) != n {
			t.Errorf("%s: %d pieces, want %d", f, len(ps), n)
		}
	}
	if ps := parseFormula("'My ''Sheet'''!C3"); ps[0].ref.name != "My 'Sheet'" {
		t.Errorf("sheet name %q", ps[0].ref.name)
	}
}

// ISO/IEC 29500-1 18.3.1.40: the other cells of a shared formula move its relative references.
func TestShiftFormula(t *testing.T) {
	for _, c := range []struct {
		f      string
		dr, dc int
		want   string
	}{
		{"A1+$A$1+A$1+$A1", 2, 1, "B3+$A$1+B$1+$A3"},
		{"S!A2", -1, 0, "S!A1"},
		{"S!A1", -1, 0, "S!#REF!"},
		{"A1048576", 0, 0, "A1048576"},
		{"A1048576", 1, 0, "#REF!"},
		{"A1:B1048576", 1, 0, "#REF!"},
		{"B1", 0, -1, "A1"},
		{"A1", 0, -1, "#REF!"},
		{"XFD1", 0, 1, "#REF!"},
		{"A1:XFD1", 0, 1, "#REF!"},
		{"1:2", 1, 5, "2:3"},
		{"$1:2", 1, 0, "$1:3"},
	} {
		if got := joinFormula(shiftFormula(parseFormula(c.f), c.dr, c.dc)); got != c.want {
			t.Errorf("%s by %d, %d: got %s, want %s", c.f, c.dr, c.dc, got, c.want)
		}
	}
}

func TestCellAndAreaReferences(t *testing.T) {
	if c, r, ok := parseCellRef("$C$7"); c != 3 || r != 7 || !ok {
		t.Errorf("$C$7: %d %d %v", c, r, ok)
	}
	for _, s := range []string{"C7x", "C", "7", ""} {
		if _, _, ok := parseCellRef(s); ok {
			t.Errorf("%q is a cell", s)
		}
	}
	for _, s := range []string{"Z1", "z1"} {
		if c, _, ok := parseCellRef(s); c != 26 || !ok {
			t.Errorf("%s: column %d", s, c)
		}
	}
	if r, ok := parseArea("A1:C3"); !ok || r.c2 != 3 || r.r2 != 3 {
		t.Errorf("A1:C3: %+v %v", r, ok)
	}
	for _, s := range []string{"A1:C3)", "x", "A1:"} {
		if _, ok := parseArea(s); ok {
			t.Errorf("%q is an area", s)
		}
	}
}
