package ops

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const sNS = `xmlns="` + NsS + `" xmlns:r="` + NsR + `"`

type xsheetSpec struct {
	name, xml string
	rels      []string
	parts     []zpart
}

type bookSpec struct {
	sheets   []xsheetSpec
	wbRels   []string
	parts    []zpart
	workbook string
}

// bookFile is a workbook package: sheet i is xl/worksheets/sheet<i+1>.xml with relationship rId<i+1>.
func bookFile(t *testing.T, b bookSpec) []byte {
	t.Helper()
	ct := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/xl/workbook.xml" ContentType="` + ox + `spreadsheetml.sheet.main+xml"/></Types>`
	parts := []zpart{
		{name: "[Content_Types].xml", data: []byte(ct)},
		{name: "_rels/.rels", data: relsXML(`<Relationship Id="rId1" Type="` + transitional + `officeDocument" Target="xl/workbook.xml"/>`)},
	}
	var entries string
	rels := b.wbRels
	for i, s := range b.sheets {
		n := string(rune('1' + i))
		entries += `<sheet name="` + s.name + `" sheetId="` + n + `" r:id="rId` + n + `"/>`
		rels = append(rels, `<Relationship Id="rId`+n+`" Type="`+transitional+`worksheet" Target="worksheets/sheet`+n+`.xml"/>`)
		parts = append(parts, zpart{name: "xl/worksheets/sheet" + n + ".xml", data: []byte(s.xml)})
		if s.rels != nil {
			parts = append(parts, zpart{name: "xl/worksheets/_rels/sheet" + n + ".xml.rels", data: relsXML(s.rels...)})
		}
		parts = append(parts, s.parts...)
	}
	wb := b.workbook
	if wb == "" {
		wb = `<workbook ` + sNS + `><sheets>{{sheets}}</sheets><calcPr calcId="1"/></workbook>`
	}
	parts = append(parts, zpart{name: "xl/workbook.xml", data: []byte(strings.Replace(wb, "{{sheets}}", entries, 1))},
		zpart{name: "xl/_rels/workbook.xml.rels", data: relsXML(rels...)})
	return zipOf(t, append(parts, b.parts...)...)
}

func ws(body string) string { return `<worksheet ` + sNS + `>` + body + `</worksheet>` }

func istr(ref, s string) string {
	return `<c r="` + ref + `" t="inlineStr"><is><t>` + s + `</t></is></c>`
}

func rowOf(n string, cells ...string) string {
	return `<row r="` + n + `">` + strings.Join(cells, "") + `</row>`
}

func contains(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%s lacks %s:\n%s", what, w, got)
		}
	}
}

func TestSheetObjectsFollowTheRows(t *testing.T) {
	const xdr = `xmlns:xdr="` + nsXDR + `"`
	sheetS := ws(`<dimension ref="A1:C3"/><sheetData>` +
		rowOf("1", istr("A1", "Head"), `<c r="B1" s="1"/>`) +
		rowOf("2", istr("A2", "{{#items}}{{.}}"), istr("B2", "{{/items}}")) +
		rowOf("3", istr("A3", "End"), `<c r="C3"><f t="array" ref="C3">A2*2</f><v>0</v></c>`) +
		`</sheetData><autoFilter ref="A1:A3"/>` +
		`<foo:mergeCells xmlns:foo="urn:foo"><foo:mergeCell ref="A2:B2"/></foo:mergeCells>` +
		`<mergeCells count="2"><mergeCell ref="A2:B2"/><mergeCell/> </mergeCells>` +
		`<conditionalFormatting sqref="A2"><cfRule type="expression"><formula xml:space="preserve">$A2&gt;1</formula></cfRule></conditionalFormatting>` +
		`<dataValidations><dataValidation sqref="B2"><formula1>$A$2</formula1><formula2>$A$3</formula2></dataValidation></dataValidations>` +
		`<hyperlinks><hyperlink ref="A2" r:id="h"/><hyperlink location="x"/></hyperlinks>`)
	sheetT := ws(`<sheetData>` + rowOf("1", istr("A1", "{{title}}")) + `</sheetData><mergeCells count="1"><mergeCell ref="A1:B1"/></mergeCells>`)
	drawing := `<xdr:wsDr ` + xdr + `><xdr:twoCellAnchor><xdr:from><xdr:col>2</xdr:col><xdr:row xml:space="preserve">2</xdr:row></xdr:from><xdr:to><xdr:row>0</xdr:row></xdr:to>` +
		`<xdr:ext><xdr:row>2</xdr:row></xdr:ext></xdr:twoCellAnchor></xdr:wsDr>`
	chart := `<c:chartSpace xmlns:c="` + nsChart + `"><c:f xml:space="preserve">S!$A$2:$A$2</c:f><c:f>T!$A$1</c:f></c:chartSpace>`
	comments := `<comments ` + sNS + `><commentList><comment ref="A3"><text/></comment><comment ref="A2:A3"/></commentList></comments>`
	table := `<table ` + sNS + ` ref="A1:A3"><autoFilter ref="A1:A3"/><sortState ref="A2:A3"/><tableColumns><tableColumn ref="A9" name="x"/></tableColumns></table>`
	vml := `<x:Row>2</x:Row><x:Row></x:Row><x:Row>2</x:Row><x:Row>x</x:Row><x:Row>0</x:Row><x:Row>7`
	pivot := `<pivotCacheDefinition ` + sNS + `><cacheSource><worksheetSource ref="A1:A3" sheet="s"/></cacheSource><x><worksheetSource ref="A1:A3" sheet="T"/><worksheetSource ref="A1:A3"/><worksheetSource ref="A1:A3" sheet="Nope"/><cacheField ref="A1:A3" sheet="s"/></x></pivotCacheDefinition>`
	file := bookFile(t, bookSpec{
		sheets: []xsheetSpec{
			{name: "S", xml: sheetS, rels: []string{
				`<Relationship Id="d" Type="` + transitional + `drawing" Target="../drawings/drawing1.xml"/>`,
				`<Relationship Id="c" Type="` + transitional + `comments" Target="../comments1.xml"/>`,
				`<Relationship Id="v" Type="` + transitional + `vmlDrawing" Target="../drawings/vml1.vml"/>`,
				`<Relationship Id="t" Type="` + transitional + `table" Target="../tables/table1.xml"/>`,
				`<Relationship Id="m" Type="` + transitional + `comments" Target="../missing.xml"/>`,
				`<Relationship Id="h" Type="` + transitional + `hyperlink" Target="https://example.com" TargetMode="External"/>`,
			}, parts: []zpart{
				{name: "xl/drawings/drawing1.xml", data: []byte(drawing)},
				{name: "xl/drawings/_rels/drawing1.xml.rels", data: relsXML(
					`<Relationship Id="c1" Type="`+transitional+`chart" Target="../charts/chart1.xml"/>`,
					`<Relationship Id="c2" Type="`+transitional+`chart" Target="https://example.com/c.xml" TargetMode="External"/>`,
					`<Relationship Id="i1" Type="`+transitional+`image" Target="../media/a.png"/>`)},
				{name: "xl/charts/chart1.xml", data: []byte(chart)},
				{name: "xl/media/a.png", data: []byte(`<not-xml`)},
				{name: "xl/comments1.xml", data: []byte(comments)},
				{name: "xl/drawings/vml1.vml", data: []byte(vml)},
				{name: "xl/tables/table1.xml", data: []byte(table)},
			}},
			{name: "T", xml: sheetT, rels: []string{
				`<Relationship Id="c" Type="` + transitional + `comments" Target="../comments2.xml"/>`,
				`<Relationship Id="d" Type="` + transitional + `drawing" Target="../drawings/drawing2.xml"/>`,
			}, parts: []zpart{
				{name: "xl/comments2.xml", data: []byte(`<comments ` + sNS + `><commentList><comment ref="A1"/></commentList></comments>`)},
				{name: "xl/drawings/drawing2.xml", data: []byte(`<xdr:wsDr ` + xdr + `/>`)},
				{name: "xl/drawings/_rels/drawing2.xml.rels", data: relsXML(`<Relationship Id="c1" Type="` + transitional + `chart" Target="../charts/chart2.xml"/>`)},
				{name: "xl/charts/chart2.xml", data: []byte(`<c:chartSpace xmlns:c="` + nsChart + `"><c:f>S!$A$3</c:f></c:chartSpace>`)},
			}},
		},
		wbRels: []string{
			`<Relationship Id="p" Type="` + transitional + `pivotCacheDefinition" Target="pivotCache/def1.xml"/>`,
			`<Relationship Id="p2" Type="` + transitional + `pivotCacheDefinition" Target="https://example.com/p.xml" TargetMode="External"/>`,
			`<Relationship Id="s" Type="` + transitional + `sharedStrings" Target="missing.xml"/>`,
			`<Relationship Id="s2" Type="` + transitional + `sharedStrings" Target="https://example.com/s.xml" TargetMode="External"/>`,
		},
		parts: []zpart{{name: "xl/pivotCache/def1.xml", data: []byte(pivot)}},
	})
	parts := filled(t, compileXlsx, file, map[string]any{"items": []any{"a", "b", "c"}, "title": "T"})
	contains(t, "sheet S", parts["/xl/worksheets/sheet1.xml"],
		`<dimension ref="A1:C5"/>`, `<autoFilter ref="A1:A5"/>`, `<c r="B1" s="1"/>`,
		`<row r="5"><c r="A5" t="inlineStr"><is><t>End</t></is></c><c r="C5"><f t="array" ref="C5">A2*2</f></c></row>`,
		`<foo:mergeCells xmlns:foo="urn:foo"><foo:mergeCell ref="A2:B2"/></foo:mergeCells>`,
		`<mergeCells count="4"><mergeCell ref="A2:B2"/><mergeCell ref="A3:B3"/><mergeCell ref="A4:B4"/><mergeCell/> </mergeCells>`,
		`<conditionalFormatting sqref="A2:A4"><cfRule type="expression"><formula>$A2&gt;1</formula></cfRule></conditionalFormatting>`,
		`<dataValidations><dataValidation sqref="B2:B4"><formula1>$A$2</formula1><formula2>$A$5</formula2></dataValidation></dataValidations>`,
		`<hyperlinks><hyperlink ref="A2" r:id="h"/><hyperlink ref="A3" r:id="h"/><hyperlink ref="A4" r:id="h"/><hyperlink location="x"/></hyperlinks>`)
	contains(t, "sheet T", parts["/xl/worksheets/sheet2.xml"], `<mergeCells count="1"><mergeCell ref="A1:B1"/></mergeCells>`, `<t xml:space="preserve">T</t>`)
	contains(t, "drawing", parts["/xl/drawings/drawing1.xml"], `<xdr:from><xdr:col>2</xdr:col><xdr:row>4</xdr:row></xdr:from><xdr:to><xdr:row>0</xdr:row></xdr:to><xdr:ext><xdr:row>2</xdr:row></xdr:ext>`)
	contains(t, "chart", parts["/xl/charts/chart1.xml"], `<c:f>S!$A$2:$A$4</c:f><c:f>T!$A$1</c:f>`)
	contains(t, "chart of the other sheet", parts["/xl/charts/chart2.xml"], `<c:f>S!$A$5</c:f>`)
	contains(t, "comments", parts["/xl/comments1.xml"], `<comments `+sNS+`><commentList><comment ref="A5"><text/></comment><comment ref="A2:A3"/></commentList></comments>`)
	if got := parts["/xl/comments2.xml"]; got != `<comments `+sNS+`><commentList><comment ref="A1"/></commentList></comments>` {
		t.Errorf("comments of a sheet without sections: %s", got)
	}
	if got := parts["/xl/drawings/vml1.vml"]; got != `<x:Row>4</x:Row><x:Row></x:Row><x:Row>4</x:Row><x:Row>x</x:Row><x:Row>0</x:Row><x:Row>7` {
		t.Errorf("vml: %s", got)
	}
	contains(t, "table", parts["/xl/tables/table1.xml"], ` ref="A1:A5"><autoFilter ref="A1:A5"/><sortState ref="A2:A5"/><tableColumns><tableColumn ref="A9" name="x"/>`)
	contains(t, "pivot cache", parts["/xl/pivotCache/def1.xml"], `refreshOnLoad="1"`, `<worksheetSource ref="A1:A5" sheet="s"/>`,
		`<worksheetSource ref="A1:A3" sheet="T"/><worksheetSource ref="A1:A3"/><worksheetSource ref="A1:A3" sheet="Nope"/><cacheField ref="A1:A3" sheet="s"/>`)
}

func TestSheetWithoutSectionsKeepsItsParts(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{a}}")) + `</sheetData><hyperlinks><hyperlink ref="A1"/></hyperlinks>`)
	file := bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}, workbook: `<workbook ` + sNS + `><sheets>{{sheets}}</sheets>` +
		`<definedNames><definedName name="N">S!$A$1</definedName></definedNames><extLst/></workbook>`})
	parts := filled(t, compileXlsx, file, map[string]any{"a": "x"})
	contains(t, "workbook", parts["/xl/workbook.xml"], `<definedName name="N">S!$A$1</definedName></definedNames><calcPr fullCalcOnLoad="1"/><extLst/>`)
	contains(t, "sheet", parts["/xl/worksheets/sheet1.xml"], `<hyperlinks><hyperlink ref="A1"/></hyperlinks>`)
}

func TestCalculationChainGoes(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#a}}x"), istr("B1", "{{/a}}")) + `</sheetData>`)
	file := bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}},
		wbRels:   []string{`<Relationship Id="c" Type="` + transitional + `calcChain" Target="calcChain.xml"/>`, `<Relationship Id="e" Type="` + transitional + `x" Target="https://example.com/x" TargetMode="External"/>`},
		parts:    []zpart{{name: "xl/calcChain.xml", data: []byte(`<calcChain ` + sNS + `/>`)}},
		workbook: `<workbook ` + sNS + `><sheets>{{sheets}}</sheets></workbook>`})
	parts := filled(t, compileXlsx, file, map[string]any{"a": []any{1}})
	if _, ok := parts["/xl/calcChain.xml"]; ok {
		t.Error("calculation chain kept")
	}
	rels := parts["/xl/_rels/workbook.xml.rels"]
	if strings.Contains(rels, "calcChain") || !strings.Contains(rels, `Target="https://example.com/x" TargetMode="External"/>`) {
		t.Errorf("relationships: %s", rels)
	}
	contains(t, "workbook", parts["/xl/workbook.xml"], `</sheets><calcPr fullCalcOnLoad="1"/></workbook>`)
}

func TestRowsAndCellsWithoutReferences(t *testing.T) {
	sheet := ws(`<sheetData><row><c t="inlineStr"><is><t>a</t></is></c><c><v>1</v></c></row><row x14ac:dy="1" xmlns:x14ac="urn:x"><c t="s"/></row>` +
		`<row r="4">` + istr("B4", "{{#a}}{{.}}") + istr("C4", "{{/a}}") + `</row><row><c t="s"><v>0</v></c></row></sheetData>`)
	file := bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}},
		wbRels: []string{`<Relationship Id="s" Type="` + transitional + `sharedStrings" Target="sst.xml"/>`},
		parts:  []zpart{{name: "xl/sst.xml", data: []byte(`<sst ` + sNS + `><si><t>last</t></si></sst>`)}}})
	got := filled(t, compileXlsx, file, map[string]any{"a": []any{"x", "y"}})["/xl/worksheets/sheet1.xml"]
	contains(t, "sheet", got, `<row r="1"><c r="A1" t="inlineStr"><is><t>a</t></is></c><c r="B1"><v>1</v></c></row>`,
		`<row x14ac:dy="1" xmlns:x14ac="urn:x" r="2"><c r="A2" t="s"/></row>`, `<row r="4"><c r="B4" t="inlineStr"><is><r><t xml:space="preserve">x</t></r></is></c><c r="C4"/></row>`,
		`<row r="5"><c r="B5" t="inlineStr"><is><r><t xml:space="preserve">y</t></r></is></c><c r="C5"/></row>`, `<row r="6"><c r="A6" t="s"><v>0</v></c></row>`)
}

func TestMalformedSheets(t *testing.T) {
	for _, c := range []struct{ name, data string }{
		{"rows out of order", `<row r="2"/><row r="2"/>`},
		{"a row past the sheet", `<row r="1048577"/>`},
		{"a shared string past the table", `<row r="1"><c r="A1" t="s"><v>1</v></c></row>`},
		{"a negative shared string", `<row r="1"><c r="A1" t="s"><v>-1</v></c></row>`},
		{"a bad cell reference", `<row r="1"><c r="1A"/></row>`},
	} {
		file := bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: ws(`<sheetData>` + c.data + `</sheetData>`)}},
			wbRels: []string{`<Relationship Id="s" Type="` + transitional + `sharedStrings" Target="sst.xml"/>`},
			parts:  []zpart{{name: "xl/sst.xml", data: []byte(`<sst ` + sNS + `><si><t>only</t></si></sst>`)}}})
		_, err := compileXlsx(file, DefaultLimits())
		if problemOf(t, err) != "malformed" {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	file := bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: ws(`<sheetData/>`)}},
		wbRels: []string{`<Relationship Id="p" Type="` + transitional + `pivotCacheDefinition" Target="p.xml"/>`},
		parts:  []zpart{{name: "xl/p.xml", data: []byte(`<pivotCacheDefinition`)}}})
	if _, err := compileXlsx(file, DefaultLimits()); problemOf(t, err) != "malformed" {
		t.Errorf("a malformed pivot cache: %v", err)
	}
	file = bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: ws(`<sheetData><row r="1048576"/></sheetData>`)}}})
	if _, err := compileXlsx(file, DefaultLimits()); err != nil {
		t.Errorf("last row: %v", err)
	}
}

func TestRowSectionsNest(t *testing.T) {
	for _, c := range []struct {
		name string
		rows string
		ok   bool
	}{
		{"sharing the first row", rowOf("2", istr("A2", "{{#a}}"), istr("B2", "{{#b}}")) + rowOf("3", istr("B3", "{{/b}}")) + rowOf("4", istr("A4", "{{/a}}")), true},
		{"sharing the last row", rowOf("2", istr("A2", "{{#a}}")) + rowOf("3", istr("B3", "{{#b}}")) + rowOf("4", istr("B4", "{{/b}}"), istr("C4", "{{/a}}")), true},
		{"one starting where the other ends", rowOf("1", istr("A1", "{{#a}}")) + rowOf("2", istr("A2", "{{/a}}"), istr("B2", "{{#b}}")) + rowOf("3", istr("B3", "{{/b}}")), false},
	} {
		_, err := compileXlsx(bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: ws(`<sheetData>` + c.rows + `</sheetData>`)}}}), DefaultLimits())
		var re *RenderError
		if c.ok && err != nil || !c.ok && (!errors.As(err, &re) || re.Code != ProblemSection) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestReferencesIntoRepeatedRows(t *testing.T) {
	sheet := ws(`<sheetData>` +
		rowOf("2", istr("A2", "{{#a}}{{n}}"), `<c r="B2"><f>B3+Nope!A3+T!A3</f></c>`) +
		rowOf("3", istr("A3", "{{/a}}x{{n}}"), `<c r="B3"><f>A2</f></c>`) +
		rowOf("4", `<c r="A4"><f>SUM(A2:A3)+A3</f></c>`) +
		rowOf("5", istr("A5", "{{#none}}"), istr("B5", "{{/none}}")) +
		rowOf("6", `<c r="A6"><f>A5+SUM(A5:A5)+SUM(A4:A6)</f></c>`) + `</sheetData>`)
	other := ws(`<sheetData>` + rowOf("3", `<c r="A3"><v>1</v></c>`) + `</sheetData>`)
	file := bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}, {name: "T", xml: other}}})
	got := filled(t, compileXlsx, file, map[string]any{"a": []any{map[string]any{"n": "1"}, map[string]any{"n": "2"}}})["/xl/worksheets/sheet1.xml"]
	contains(t, "sheet", got, `<c r="B2"><f>B3+Nope!A3+T!A3</f></c>`, `<c r="B3"><f>A2</f></c>`, `<c r="B4"><f>B5+Nope!A3+T!A3</f></c>`,
		`<c r="B5"><f>A4</f></c>`, `<c r="A6"><f>SUM(A2:A5)+A3</f></c>`, `<c r="A7"><f>#REF!+SUM(#REF!)+SUM(A6:A7)</f></c>`,
		`<t xml:space="preserve">x</t></r><r><t xml:space="preserve">2</t>`)
}

func TestLayoutLimits(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#a}}"), istr("B1", "{{#b}}"), istr("C1", "{{/b}}")) + rowOf("2", istr("A2", "{{/a}}")) +
		rowOf("1048576", istr("A1048576", "end")) + `</sheetData>`)
	tpl, err := compileXlsx(bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}}), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	l := DefaultLimits()
	l.Depth = 1
	if _, err := tpl.render(context.Background(), map[string]any{"a": true, "b": []any{}}, l); err != nil {
		t.Errorf("a section without items takes no depth: %v", err)
	}
	if _, err := tpl.render(context.Background(), map[string]any{"a": []any{1, 2, 3}, "b": false}, l); problemOf2(err) != string(ProblemOutput) {
		t.Errorf("the last row pushed past the sheet: %v", err)
	}
	nested := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#a}}")) + rowOf("2", istr("A2", "{{#b}}"), istr("B2", "{{/b}}")) +
		rowOf("3", istr("A3", "{{#c}}"), istr("B3", "{{/c}}")) + rowOf("4", istr("A4", "{{/a}}")) + `</sheetData>`)
	ntpl, err := compileXlsx(bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: nested}}}), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ntpl.render(context.Background(), map[string]any{"a": true, "b": []any{}, "c": true}, l); problemOf2(err) != string(ProblemDepth) {
		t.Errorf("an empty section before a nested one frees no depth: %v", err)
	}
	sh := tpl.sheets[0]
	l = DefaultLimits()
	l.Iterations = 1 << 21
	for _, c := range []struct {
		n    int
		fits bool
	}{{maxRows / 2, true}, {maxRows/2 + 1, false}} {
		_, _, err := layout(sh.root, stack{map[string]any{"a": make([]any, c.n), "b": true}}, 1, NewBudget(context.Background(), l))
		if (err == nil) != c.fits {
			t.Errorf("%d two-row repetitions: %v", c.n, err)
		}
	}
}

func problemOf2(err error) string {
	var re *RenderError
	if errors.As(err, &re) {
		return string(re.Code)
	}
	return ""
}

func TestRowsOfASectionTallerThanOne(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#a}}{{.}}")) + rowOf("2", `<c r="A2"><f>A1</f></c>`, istr("B2", "{{/a}}")) + `</sheetData>` +
		`<mergeCells><mergeCell ref="A2:B2"/></mergeCells>`)
	got := filled(t, compileXlsx, bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}}), map[string]any{"a": []any{"x", "y"}})["/xl/worksheets/sheet1.xml"]
	contains(t, "sheet", got, `<row r="3"><c r="A3" t="inlineStr"><is><r><t xml:space="preserve">y</t></r></is></c></row>`, `<row r="4"><c r="A4"><f>A3</f></c>`,
		`<mergeCells><mergeCell ref="A2:B2"/><mergeCell ref="A4:B4"/></mergeCells>`)
}

func TestNestedRepetitionsCopyHyperlinks(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#g}}")) + rowOf("2", istr("A2", "{{#i}}{{.}}"), istr("B2", "{{/i}}")) + rowOf("3", istr("A3", "{{/g}}")) +
		`</sheetData><hyperlinks><hyperlink ref="A2"/><hyperlink ref="A:A"/></hyperlinks>`)
	got := filled(t, compileXlsx, bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}}),
		map[string]any{"g": []any{map[string]any{"i": []any{"1", "2"}}, map[string]any{"i": []any{"3"}}}})["/xl/worksheets/sheet1.xml"]
	contains(t, "sheet", got, `<hyperlinks><hyperlink ref="A2"/><hyperlink ref="A3"/><hyperlink ref="A6"/><hyperlink ref="A:A"/></hyperlinks>`)
}

func TestPrefixedSheetsAndValueTypes(t *testing.T) {
	sheet := `<x:worksheet xmlns:x="` + NsS + `"><x:sheetData><x:row r="1">` +
		`<x:c r="A1" t="inlineStr"><x:is><x:t>{{n}}</x:t></x:is></x:c><x:c r="B1" t="inlineStr"><x:is><x:t>x{{n}}</x:t></x:is></x:c>` +
		`<x:c r="C1" t="inlineStr"><x:is><x:t>{{b}}</x:t></x:is></x:c><x:c r="D1" t="inlineStr"><x:is><x:t>{{none}}</x:t></x:is></x:c>` +
		`<x:c r="E1" t="inlineStr"><x:is><x:t>{{s}}</x:t></x:is></x:c>` +
		`</x:row></x:sheetData></x:worksheet>`
	got := filled(t, compileXlsx, bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}}), map[string]any{"n": jsonNum("5"), "b": false, "s": "a\nb"})["/xl/worksheets/sheet1.xml"]
	contains(t, "sheet", got, `<x:c r="A1"><x:v>5</x:v></x:c>`, `<x:c r="B1" t="inlineStr"><x:is><x:r><x:t xml:space="preserve">x</x:t></x:r><x:r><x:t xml:space="preserve">5</x:t></x:r></x:is></x:c>`,
		`<x:c r="C1" t="b"><x:v>0</x:v></x:c>`, `<x:c r="D1"/>`, "<x:t xml:space=\"preserve\">a\nb</x:t>")
}

func TestOutputBytesCountTheRows(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#a}}{{.}}"), istr("B1", "{{/a}}")) + `</sheetData>`)
	tpl, err := compileXlsx(bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}}), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"a": []any{"x", "y", "z"}}
	b, err := tpl.render(context.Background(), data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	// What the rows of the sheet write counts, from the start of the part.
	sheetXML := unzipped(t, b)["/xl/worksheets/sheet1.xml"]
	rows := sheetXML[:strings.Index(sheetXML, "</sheetData>")]
	l := DefaultLimits()
	l.OutputBytes = int64(len(rows))
	if _, err := tpl.render(context.Background(), data, l); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	l.OutputBytes--
	if _, err := tpl.render(context.Background(), data, l); problemOf2(err) != string(ProblemOutput) {
		t.Errorf("past the limit: %v", err)
	}
}

func jsonNum(s string) any { return json.Number(s) }

func TestReferencesReachTheLastRow(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#a}}{{.}}"), istr("B1", "{{/a}}")) +
		rowOf("2", `<c r="A2"><f>A1048575+SUM(B1048574:B1048575)</f></c>`) + rowOf("1048575", istr("A1048575", "end")) + `</sheetData>`)
	got := filled(t, compileXlsx, bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}}), map[string]any{"a": []any{"x", "y"}})["/xl/worksheets/sheet1.xml"]
	contains(t, "sheet", got, `<f>A1048576+SUM(B1048575:B1048576)</f>`, `<row r="1048576">`)
}

func TestRangesOfRemovedRowsGo(t *testing.T) {
	sheet := ws(`<sheetData>` + rowOf("1", istr("A1", "{{#a}}{{.}}"), istr("B1", "{{/a}}")) + rowOf("5", istr("C5", "x")) + `</sheetData>` +
		`<mergeCells count="1"><mergeCell ref="A1:B1"/></mergeCells>` +
		`<conditionalFormatting sqref="A1" count="1"><cfRule type="expression"/></conditionalFormatting>` +
		`<dataValidations count="2"><dataValidation sqref="A1"/><dataValidation sqref="C5"/></dataValidations>`)
	got := filled(t, compileXlsx, bookFile(t, bookSpec{sheets: []xsheetSpec{{name: "S", xml: sheet}}}), map[string]any{"a": []any{}})["/xl/worksheets/sheet1.xml"]
	contains(t, "sheet", got, `<dataValidations count="1"><dataValidation sqref="C4"/></dataValidations>`)
	for _, gone := range []string{"mergeCell", "conditionalFormatting"} {
		if strings.Contains(got, gone) {
			t.Errorf("%s stays: %s", gone, got)
		}
	}
}
