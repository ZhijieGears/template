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

type fref struct {
	sheet  string
	name   string
	rows   bool
	rng    bool
	c1, c2 int
	r1, r2 int
	a      [4]bool
}

type fpiece struct {
	lit string
	ref *fref
}

// parseFormula splits a formula (ISO/IEC 29500-1 18.17 Formulas) into literal text and the references whose rows
// can move. String literals, structured references, references into another workbook ([1]Sheet!A1,
// '[1]Sheet'!A1) and references over several sheets (Sheet1:Sheet3!A1, 'Sheet 1:Sheet 3'!A1) stay literal.
func parseFormula(f string) []fpiece {
	var out []fpiece
	var lit strings.Builder
	// sheetRef handles the reference after a sheet prefix f[i:j] that ends in "!": it moves only when the prefix
	// names one sheet of this workbook.
	sheetRef := func(i, j int, name string, movable bool) int {
		r, end := parseRef(f, j)
		if r == nil {
			lit.WriteString(f[i:j])
			return j
		}
		if !movable {
			lit.WriteString(f[i:end])
			return end
		}
		if lit.Len() > 0 {
			out = append(out, fpiece{lit: lit.String()})
			lit.Reset()
		}
		r.sheet, r.name = f[i:j], name
		out = append(out, fpiece{ref: r})
		return end
	}
	external := false
	for i := 0; i < len(f); {
		c := f[i]
		switch {
		case c == '"':
			j := quoted(f, i, '"')
			lit.WriteString(f[i:j])
			i = j
		case c == '[':
			j := i
			for depth := 0; j < len(f); {
				if f[j] == '[' {
					depth++
				} else if f[j] == ']' {
					depth--
				}
				j++
				if depth == 0 {
					break
				}
			}
			lit.WriteString(f[i:j])
			external = true
			i = j
			continue
		case c == '\'':
			j := quoted(f, i, '\'')
			if j < len(f) && f[j] == '!' {
				name := f[i+1 : j-1]
				i = sheetRef(i, j+1, strings.ReplaceAll(name, "''", "'"), !external && !strings.ContainsAny(name, ":[]"))
			} else {
				lit.WriteString(f[i:j])
				i = j
			}
		case word(c):
			j := wordRun(f, i)
			several := false
			if j < len(f) && f[j] == ':' {
				if k := wordRun(f, j+1); k > j+1 && k < len(f) && f[k] == '!' {
					j, several = k, true
				}
			}
			if j < len(f) && f[j] == '!' {
				i = sheetRef(i, j+1, f[i:j], !external && !several)
			} else if r, end := parseRef(f, i); r != nil && !external {
				if lit.Len() > 0 {
					out = append(out, fpiece{lit: lit.String()})
					lit.Reset()
				}
				out = append(out, fpiece{ref: r})
				i = end
			} else {
				lit.WriteString(f[i:j])
				i = j
			}
		default:
			lit.WriteByte(c)
			i++
		}
		external = false
	}
	if lit.Len() > 0 {
		out = append(out, fpiece{lit: lit.String()})
	}
	return out
}

func wordRun(f string, i int) int {
	for i < len(f) && (word(f[i]) || f[i] == '.') {
		i++
	}
	return i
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
	// Three letters reach XFD. The bound keeps col from overflowing; a fourth letter read or left makes no reference,
	// as col passes maxCols or rowAt fails on the letter.
	for j < len(f) && j-s < 3 && (f[j] >= 'A' && f[j] <= 'Z' || f[j] >= 'a' && f[j] <= 'z') {
		col = col*26 + int(f[j]|0x20-'a'+1)
		j++
	}
	if j == s || col > maxCols {
		return 0, 0, false, false, 0, false
	}
	row, absRow, end, ok = rowAt(f, j)
	return col, row, absCol, absRow, end, ok
}

// rowAt reads at most eight digits; a ninth leaves end on a digit, which every caller rejects as not ending the reference.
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
	if j == s || row < 1 || row > maxRows {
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

func parseCellRef(s string) (col, row int, ok bool) {
	c, r, _, _, end, ok := cellAt(s, 0)
	return c, r, ok && end == len(s)
}

func parseArea(s string) (*fref, bool) {
	r, end := parseRef(s, 0)
	if r == nil || end != len(s) {
		return nil, false
	}
	return r, true
}
