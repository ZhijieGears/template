package ops

import (
	"strconv"
	"strings"
)

// maxRows and maxCols are the size of a worksheet (ISO/IEC 29500-1 18.3.1.73 row, 18.3.1.4 c: rows 1 to 1048576,
// columns A to XFD).
const (
	maxRows = 1048576
	maxCols = 16384
)

// fref is a reference in a formula: a cell, a range of cells or a range of whole rows, on the formula's own sheet
// or on a named one. Column-only ranges (A:C) never change when rows move and are left as text.
type fref struct {
	sheet  string // the sheet prefix as written, with its "!", or ""
	name   string // the sheet's name, unquoted
	rows   bool   // a range of whole rows (3:5)
	rng    bool
	c1, c2 int
	r1, r2 int
	a      [4]bool // absolute: c1, r1, c2, r2
}

type fpiece struct {
	lit string
	ref *fref
}

// parseFormula splits a formula (ISO/IEC 29500-1 18.17 Formulas) into literal text and the references whose rows
// can move. String literals, structured references, external workbook references ([1]Sheet!A1) and references
// over several sheets (Sheet1:Sheet3!A1) stay literal.
func parseFormula(f string) []fpiece {
	var out []fpiece
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			out = append(out, fpiece{lit: lit.String()})
			lit.Reset()
		}
	}
	external := false
	for i := 0; i < len(f); {
		c := f[i]
		switch {
		case c == '"':
			j := quoted(f, i, '"')
			lit.WriteString(f[i:j])
			i = j
			continue
		case c == '[':
			depth, j := 0, i
			for ; j < len(f); j++ {
				if f[j] == '[' {
					depth++
				} else if f[j] == ']' {
					depth--
					if depth == 0 {
						j++
						break
					}
				}
			}
			lit.WriteString(f[i:j])
			external = true
			i = j
			continue
		case c == '\'':
			j := quoted(f, i, '\'')
			if j < len(f) && f[j] == '!' && !external && !strings.Contains(f[i+1:j-1], ":") {
				if r, end := parseRef(f, j+1); r != nil {
					r.sheet = f[i : j+1]
					r.name = strings.ReplaceAll(f[i+1:j-1], "''", "'")
					flush()
					out = append(out, fpiece{ref: r})
					i = end
					external = false
					continue
				}
			}
			lit.WriteString(f[i:j])
			i = j
			external = false
			continue
		case word(c):
			j := i
			for j < len(f) && (word(f[j]) || f[j] == '.') {
				j++
			}
			if j < len(f) && f[j] == '!' {
				if r, end := parseRef(f, j+1); r != nil && !external {
					r.sheet = f[i : j+1]
					r.name = f[i:j]
					flush()
					out = append(out, fpiece{ref: r})
					i = end
					continue
				}
				lit.WriteString(f[i : j+1])
				i = j + 1
				external = false
				continue
			}
			if r, end := parseRef(f, i); r != nil && !external {
				flush()
				out = append(out, fpiece{ref: r})
				i = end
				continue
			}
			lit.WriteString(f[i:j])
			i = j
			external = false
			continue
		}
		lit.WriteByte(c)
		external = false
		i++
	}
	flush()
	return out
}

func word(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c == '\\' || c >= 0x80
}

func quoted(f string, i int, q byte) int {
	j := i + 1
	for j < len(f) {
		if f[j] == q {
			if j+1 < len(f) && f[j+1] == q {
				j += 2
				continue
			}
			return j + 1
		}
		j++
	}
	return len(f)
}

// parseRef reads a cell (A1), a range (A1:B2) or a range of rows (3:5) at i, which must end the word: it returns
// nil when the text there is something else (a name, a function, a number).
func parseRef(f string, i int) (*fref, int) {
	c1, r1, a1, a2, j, ok := cellAt(f, i)
	if ok {
		r := &fref{c1: c1, r1: r1, c2: c1, r2: r1, a: [4]bool{a1, a2, a1, a2}}
		if j < len(f) && f[j] == ':' {
			if c2, r2, b1, b2, k, ok := cellAt(f, j+1); ok && wordEnd(f, k) {
				r.rng, r.c2, r.r2, r.a[2], r.a[3] = true, c2, r2, b1, b2
				return r, k
			}
		}
		if wordEnd(f, j) {
			return r, j
		}
		return nil, 0
	}
	r1, a1, j, ok = rowAt(f, i)
	if !ok || j >= len(f) || f[j] != ':' {
		return nil, 0
	}
	r2, b1, k, ok := rowAt(f, j+1)
	if !ok || !wordEnd(f, k) {
		return nil, 0
	}
	return &fref{rows: true, rng: true, r1: r1, r2: r2, a: [4]bool{false, a1, false, b1}}, k
}

func wordEnd(f string, j int) bool {
	return j >= len(f) || !word(f[j]) && f[j] != '(' && f[j] != '.' && f[j] != '!' && f[j] != '['
}

func cellAt(f string, i int) (col, row int, absCol, absRow bool, end int, ok bool) {
	j := i
	if j < len(f) && f[j] == '$' {
		absCol = true
		j++
	}
	s := j
	for j < len(f) && j-s < 4 && (f[j] >= 'A' && f[j] <= 'Z' || f[j] >= 'a' && f[j] <= 'z') {
		col = col*26 + int(f[j]|0x20-'a'+1)
		j++
	}
	if j == s || j-s > 3 || col > maxCols {
		return 0, 0, false, false, 0, false
	}
	row, absRow, end, ok = rowAt(f, j)
	return col, row, absCol, absRow, end, ok
}

func rowAt(f string, i int) (row int, abs bool, end int, ok bool) {
	j := i
	if j < len(f) && f[j] == '$' {
		abs = true
		j++
	}
	s := j
	for j < len(f) && f[j] >= '0' && f[j] <= '9' && j-s < 8 {
		row = row*10 + int(f[j]-'0')
		j++
	}
	if j == s || row < 1 || row > maxRows || j < len(f) && f[j] >= '0' && f[j] <= '9' {
		return 0, false, 0, false
	}
	return row, abs, j, true
}

func colName(c int) string {
	var b []byte
	for c > 0 {
		c--
		b = append([]byte{byte('A' + c%26)}, b...)
		c /= 26
	}
	return string(b)
}

func (r *fref) cell(b *strings.Builder, c, row int, ac, ar bool) {
	if !r.rows {
		if ac {
			b.WriteByte('$')
		}
		b.WriteString(colName(c))
	}
	if ar {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(row))
}

func (r *fref) write(b *strings.Builder) {
	b.WriteString(r.sheet)
	r.cell(b, r.c1, r.r1, r.a[0], r.a[1])
	if r.rng {
		b.WriteByte(':')
		r.cell(b, r.c2, r.r2, r.a[2], r.a[3])
	}
}

func joinFormula(ps []fpiece) string {
	var b strings.Builder
	for _, p := range ps {
		if p.ref == nil {
			b.WriteString(p.lit)
		} else {
			p.ref.write(&b)
		}
	}
	return b.String()
}

// shiftFormula moves the relative references of a shared formula from its master cell dr rows down and dc
// columns right (ISO/IEC 29500-1 18.3.1.40: the formula of the other cells is derived from the master's); a
// reference that leaves the sheet becomes #REF!.
func shiftFormula(ps []fpiece, dr, dc int) []fpiece {
	out := make([]fpiece, len(ps))
	for i, p := range ps {
		if p.ref == nil {
			out[i] = p
			continue
		}
		r := *p.ref
		move := func(v *int, abs bool, d, limit int) bool {
			if !abs {
				*v += d
			}
			return *v >= 1 && *v <= limit
		}
		ok := move(&r.r1, r.a[1], dr, maxRows) && move(&r.r2, r.a[3], dr, maxRows)
		if !r.rows {
			ok = ok && move(&r.c1, r.a[0], dc, maxCols) && move(&r.c2, r.a[2], dc, maxCols)
		}
		if !ok {
			out[i] = fpiece{lit: r.sheet + "#REF!"}
			continue
		}
		out[i] = fpiece{ref: &r}
	}
	return out
}

// parseCellRef reads a whole cell reference such as B7 or $B$7.
func parseCellRef(s string) (col, row int, ok bool) {
	c, r, _, _, end, ok := cellAt(s, 0)
	return c, r, ok && end == len(s)
}

// parseArea reads a cell or a range of cells (A1, A1:C3) as written in sqref and ref attributes.
func parseArea(s string) (*fref, bool) {
	r, end := parseRef(s, 0)
	if r == nil || end != len(s) {
		return nil, false
	}
	return r, true
}
