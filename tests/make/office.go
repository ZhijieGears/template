package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

const doc = "/word/document.xml"

var docxParts = []string{"/[Content_Types].xml", "/_rels/.rels", "/word/document.xml"}

func sorted(lists ...[]string) []string {
	return slices.Sorted(slices.Values(slices.Concat(lists...)))
}

// dfile describes a filled Word document as internal/describe does: the body's paragraphs and tables, the other
// stories, the drawing IDs, the fields and the part names.
func dfile(body []any, stories m, ids []string, parts []string) m {
	if stories == nil {
		stories = m{}
	}
	if ids == nil {
		ids = []string{}
	}
	if parts == nil {
		parts = docxParts
	}
	return m{"body": body, "stories": stories, "drawing_ids": ids, "fields": 0, "parts": sorted(parts)}
}

func dtable(rows ...[]string) m { return m{"table": rows} }

func fillDocx() m {
	pic := png(20, 10)
	img := func(extra m) m {
		out := m{"data": b64(pic)}
		maps.Copy(out, extra)
		return out
	}
	withImage := sorted(docxParts, []string{"/word/media/image-tpl1.png", "/word/_rels/document.xml.rels"})
	var cases []m
	add := func(c m) { cases = append(cases, c) }

	t := docx(para("Dear {{name}}, total {{total}} ({{paid}}){{missing}}."), docOpts{})
	add(fillCase("placeholders: a number keeps its JSON text, true is true, a missing field is nothing", t,
		m{"name": "Ana", "total": num("1.10"), "paid": true}, dfile([]any{"Dear Ana, total 1.10 (true)."}, nil, nil, nil)))
	t = docx(para("Hello ", bold("{{fir"), "st}} and {{la", "st}}!"), docOpts{})
	add(fillCase("tags split over runs are joined; the value takes the formatting of the tag's first character", t,
		m{"first": "Ann", "last": "Lee"}, dfile([]any{"Hello <b>Ann</b> and Lee!"}, nil, nil, nil)))
	t = docx(para("{{v}}"), docOpts{})
	v := "<w:p>&{{x}} { MERGEFIELD x } \"=1+1\"\tend\nnext"
	add(fillCase("data stays text: markup, a tag, a field instruction and a formula come out as characters; "+
		"tab and line feed become w:tab and w:br", t, m{"v": v, "x": "never"}, dfile([]any{v}, nil, nil, nil)))
	t = docx(para("Start")+para("{{#vip}}")+para("VIP {{name}}")+para("{{/vip}}")+para("{{^vip}}Regular{{/vip}}")+para("End"), docOpts{})
	add(fillCase("a section over paragraphs shows them for a true value; the paragraphs holding only the tags go", t,
		m{"vip": true, "name": "Bo"}, dfile([]any{"Start", "VIP Bo", "", "End"}, nil, nil, nil)))
	add(fillCase("an inverted section shows for false; the same template, a second data set of the batch", t,
		m{"vip": false, "name": "Bo"}, dfile([]any{"Start", "Regular", "End"}, nil, nil, nil)))
	add(fillCase("an empty string is false", t, m{"vip": "", "name": "Bo"}, dfile([]any{"Start", "Regular", "End"}, nil, nil, nil)))
	t = docx(para("{{#status=approved}}Approved{{/status}}{{#status=rejected}}Rejected{{/status}}"+
		"{{^status=approved}} (not approved){{/status}}{{#n=2}}, two{{/n}}"), docOpts{})
	add(fillCase("an equality section compares the field's text with the value", t,
		m{"status": "approved", "n": 2}, dfile([]any{"Approved, two"}, nil, nil, nil)))
	add(fillCase("an inverted equality section shows when the text differs", t,
		m{"status": "rejected", "n": num("2.0")}, dfile([]any{"Rejected (not approved)"}, nil, nil, nil)))
	t = docx(para("{{#items}}")+para("- {{name}}: {{qty}}")+para("{{/items}}")+para("Tags: {{#tags}}[{{.}}]{{/tags}}"), docOpts{})
	add(fillCase("a list repeats paragraphs, each item pushed on the stack; {{.}} is the item", t,
		m{"items": []m{{"name": "a", "qty": 1}, {"name": "b", "qty": 2}}, "tags": []string{"x", "y"}},
		dfile([]any{"- a: 1", "- b: 2", "Tags: [x][y]"}, nil, nil, nil)))
	add(fillCase("an empty list shows nothing", t, m{"items": []m{}, "tags": []string{}}, dfile([]any{"Tags: "}, nil, nil, nil)))
	t = docx(table([][]string{{"Item", "Qty"}, {"{{#items}}{{name}}", "{{qty}}{{/items}}"}, {"Total", "{{total}}"}}), docOpts{})
	add(fillCase("tags in two cells of one row repeat the row", t,
		m{"items": []m{{"name": "a", "qty": 1}, {"name": "b", "qty": 2}}, "total": 3},
		dfile([]any{dtable([]string{"Item", "Qty"}, []string{"a", "1"}, []string{"b", "2"}, []string{"Total", "3"})}, nil, nil, nil)))
	t = docx(para("{{#groups}}")+para("Group {{title}}")+table([][]string{{"{{#rows}}{{.}}", "{{/rows}}"}})+para("{{/groups}}"), docOpts{})
	add(fillCase("sections nest: paragraphs and a table repeat per group, rows per item", t,
		m{"groups": []m{{"title": "A", "rows": []string{"x", "y"}}, {"title": "B", "rows": []string{"z"}}}},
		dfile([]any{"Group A", dtable([]string{"x", ""}, []string{"y", ""}), "Group B", dtable([]string{"z", ""})}, nil, nil, nil)))
	t = docx(para("{{#title}}")+table([][]string{{"{{title}}"}})+para("{{/title}}"), docOpts{})
	add(fillCase("a section over a paragraph and a table repeats both at the level that holds them", t,
		m{"title": "T"}, dfile([]any{dtable([]string{"T"})}, nil, nil, nil)))
	t = docx(para("Logo: {{%logo}}"), docOpts{})
	add(fillCase("an image tag becomes an inline picture, its height from the aspect ratio", t,
		m{"logo": img(m{"width": 40})},
		dfile([]any{"Logo: [image /word/media/image-tpl1.png 40x20]"}, nil, []string{"1"}, withImage)))
	t = docx(para("{{#people}}")+para("{{%photo}} {{name}}")+para("{{/people}}"), docOpts{})
	add(fillCase("a repeated picture is stored once and each drawing gets its own ID; without a size it takes "+
		"the picture's pixels", t, m{"people": []m{{"name": "A", "photo": img(nil)}, {"name": "B", "photo": img(nil)}}},
		dfile([]any{"[image /word/media/image-tpl1.png 20x10] A", "[image /word/media/image-tpl1.png 20x10] B"}, nil,
			[]string{"1", "2"}, withImage)))
	t = docx(para("Body {{title}}"), docOpts{stories: []story{
		{"header", "header1.xml", para("Header {{title}}")}, {"footer", "footer1.xml", para("{{company}}")},
	}})
	add(fillCase("headers and footers are filled", t, m{"title": "T", "company": "C"},
		dfile([]any{"Body T"}, m{"/word/header1.xml": []string{"Header T"}, "/word/footer1.xml": []string{"C"}}, nil,
			sorted(docxParts, []string{"/word/_rels/document.xml.rels", "/word/header1.xml", "/word/footer1.xml"}))))
	t = docx(para("a{{! a note }}b{{{raw}}}{{&amp}}"), docOpts{})
	add(fillCase("comments give nothing; {{{x}}} and {{&x}} are plain values in Office templates", t,
		m{"raw": "<i>", "amp": "&"}, dfile([]any{"ab<i>&"}, nil, nil, nil)))
	t = docx(para("{{v}}"), docOpts{})
	add(fillCase("an object where text is wanted is a problem of that data set", t, m{"v": m{"a": 1}}, nil,
		prob("value", doc, "{{v}}")))
	add(fillCase("a control character cannot go into XML", t, m{"v": "a\u0001b"}, nil, prob("char", doc, "{{v}}")))
	t = docx(para("{{%logo}}"), docOpts{})
	add(fillCase("an image field that is not a picture", t, m{"logo": m{"data": b64([]byte("not a picture at all"))}}, nil,
		prob("image", doc, "{{%logo}}")))
	add(fillCase("an image field that is text", t, m{"logo": "logo.png"}, nil, prob("image", doc, "{{%logo}}")))
	add(fillCase("a size out of range", t, m{"logo": img(m{"width": 0})}, nil, prob("image", doc, "{{%logo}}")))
	for _, x := range []struct{ note, body, tag, code string }{
		{"a section never closed", para("{{#a}}x"), "{{#a}}", "section"},
		{"a closing tag that does not match", para("{{#a}}x{{/b}}"), "{{/b}}", "section"},
		{"a partial is not allowed in an Office template", para("{{>p}}"), "{{>p}}", "tag"},
		{"a delimiter change is not allowed in an Office template", para("{{=<% %>=}}"), "{{=<% %>=}}", "tag"},
		{"{{ without }}", para("Dear {{name"), "{{name", "tag"},
		{"an empty name", para("{{ }}"), "{{ }}", "tag"},
		{
			"tags in the choice and the fallback of one drawing cannot hold a section",
			para(`<w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><wps:txbx><w:txbxContent>` + para("{{#a}}") +
				"</w:txbxContent></wps:txbx></w:drawing></mc:Choice><mc:Fallback><w:pict><w:txbxContent>" + para("{{/a}}") +
				"</w:txbxContent></w:pict></mc:Fallback></mc:AlternateContent></w:r>"),
			"{{#a}}", "section",
		},
	} {
		add(fillCase(x.note+": a template problem is in every result", docx(x.body, docOpts{}), m{}, nil, prob(x.code, doc, x.tag)))
	}
	nested := strings.Repeat("{{#a}}", 4) + "x" + strings.Repeat("{{/a}}", 4)
	add(fillCase("40 items nested four deep pass the 1000000 iterations", docx(para(nested), docOpts{}), m{"a": range0(40)}, nil,
		prob("iterations", doc, "{{#a}}")))
	deep := strings.Repeat("{{#t}}", 65) + "x" + strings.Repeat("{{/t}}", 65)
	add(fillCase("65 nested sections pass the depth 64", docx(para(deep), docOpts{}), m{"t": true}, nil, prob("depth", doc, "{{#t}}")))
	dtd := docx(para("x"), docOpts{declaration: `<!DOCTYPE w:document [<!ENTITY xxe SYSTEM "file:///etc/passwd">]>`})
	add(fillCase("a document type declaration (external entities) is refused", dtd, m{}, nil, prob("dtd", "", "")))
	bomb := docx(para("x"), docOpts{extra: []part{{"word/media/zeros.bin", make([]byte, 4<<20)}}})
	add(fillCase("a part inflating more than 200 times past 1 MiB (a ZIP bomb)", bomb, m{}, nil, prob("ratio", "", "")))
	add(fillCase("not a ZIP file", []byte("just text"), m{}, nil, prob("not_package", "", "")))
	add(fillCase("a workbook given to fillDocx", xlsx([]namedSheet{{"S", sheet(map[int][]cellSpec{1: {c("A1", "x")}}, "", "")}}, bookOpts{}), m{}, nil,
		prob("kind", "", "")))
	return file("fillDocx", byHand, cases)
}

const sheet1 = "/xl/worksheets/sheet1.xml"

var xlsxParts = []string{"/[Content_Types].xml", "/_rels/.rels", "/xl/workbook.xml", "/xl/_rels/workbook.xml.rels"}

// xfile describes a filled workbook as internal/describe does.
func xfile(sheets []m, parts []string, names, tables m) m {
	if names == nil {
		names = m{}
	}
	if tables == nil {
		tables = m{}
	}
	return m{"calc": "1", "names": names, "sheets": sheets, "tables": tables, "parts": sorted(parts)}
}

type xs struct {
	merged, cf, dv []string
	dimension      string
}

func xsheet(name string, cells map[string]string, o xs) m {
	nonNil := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	return m{"name": name, "cells": cells, "merged": nonNil(o.merged), "hyperlinks": []string{}, "cf": nonNil(o.cf), "dv": nonNil(o.dv), "dimension": o.dimension}
}

func fillXlsx() m {
	var cases []m
	add := func(c m) { cases = append(cases, c) }
	sst := []string{"<t>Report {{title}}</t>", "<t>Item</t>", "<t>Qty</t>", "<t>{{#items}}{{name}}</t>", "<r><rPr><b/></rPr><t>{{qty}}</t></r>"}
	report := sheet(map[int][]cellSpec{
		1:  {c("A1", shared(0)), {"B1", "{{date}}", "1"}},
		2:  {c("A2", shared(1)), c("B2", shared(2)), c("C2", "Price"), c("D2", "Amount")},
		3:  {c("A3", shared(3)), c("B3", shared(4)), c("C3", "{{price}}"), c("D3", formula("B3*C3")), c("E3", "{{/items}}")},
		4:  {c("A4", "Total"), c("D4", formula("SUM(D3:D3)")), c("E4", formula("D4*$B$6"))},
		6:  {c("A6", "Rate"), c("B6", "{{rate}}")},
		7:  {c("A7", "=1+1 stays"), c("B7", "{{formula_like}}"), c("C7", "{{ok}}"), c("D7", "{{none}}")},
		10: {c("A10", sharedFormula{0, `A6&"!"`, "A10:B10"}), c("B10", sharedFormula{si: 0})},
	}, `<mergeCells count="2"><mergeCell ref="A1:C1"/><mergeCell ref="E3:F3"/></mergeCells>`+
		`<conditionalFormatting sqref="D3"><cfRule type="expression" priority="1"><formula>$D3&gt;100</formula>`+
		`</cfRule></conditionalFormatting><dataValidations count="1"><dataValidation type="whole" sqref="B3">`+
		`<formula1>0</formula1></dataValidation></dataValidations><tableParts count="1"><tablePart r:id="rT"/></tableParts>`,
		"A1:F10")
	summary := sheet(map[int][]cellSpec{
		1: {c("A1", formula("Report!D4"))}, 2: {c("A2", formula("SUM(Report!B3:B3)"))}, 3: {c("A3", formula("'Report'!A10"))},
	}, "", "")
	tbl := decl + `<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="T" displayName="T" ` +
		`ref="A2:D4"><autoFilter ref="A2:D4"/><tableColumns count="4"><tableColumn id="1" name="Item"/>` +
		`<tableColumn id="2" name="Qty"/><tableColumn id="3" name="Price"/><tableColumn id="4" name="Amount"/>` +
		`</tableColumns></table>`
	t := xlsx([]namedSheet{{"Report", report}, {"Summary", summary}}, bookOpts{
		sst: sst, calcChain: true, names: `<definedName name="Amounts">Report!$D$3:$D$3</definedName>`,
		sheetRels: map[int]sheetRels{0: {
			rels:  []rel{{"rT", "table", "../tables/table1.xml"}},
			parts: []extraPart{{"xl/tables/table1.xml", ox + "spreadsheetml.table+xml", tbl}},
		}},
	})
	parts := sorted(xlsxParts, []string{"/xl/worksheets/sheet1.xml", "/xl/worksheets/sheet2.xml", "/xl/sharedStrings.xml",
		"/xl/worksheets/_rels/sheet1.xml.rels", "/xl/tables/table1.xml"})
	type it struct {
		name, qty, price string
		priceValue       any
	}
	items := []it{{"a", "2", "1.50", num("1.50")}, {"b", "3", "4", 4}, {"c", "1", "200", 200}}
	itemData := make([]m, len(items))
	cells := map[string]string{"A1": "s:Report Q1", "B1": "s:2026-12-01", "A2": "s:Item", "B2": "s:Qty", "C2": "s:Price", "D2": "s:Amount"}
	for i, x := range items {
		qty, _ := strconv.Atoi(x.qty)
		itemData[i] = m{"name": x.name, "qty": qty, "price": x.priceValue}
		r := strconv.Itoa(3 + i)
		cells["A"+r] = "s:" + x.name
		cells["B"+r] = "n:" + x.qty
		cells["C"+r] = "n:" + x.price
		cells["D"+r] = fmt.Sprintf("f:B%s*C%s", r, r)
	}
	maps.Copy(cells, map[string]string{
		"A6": "s:Total", "D6": "f:SUM(D3:D5)", "E6": "f:D6*$B$8", "A8": "s:Rate", "B8": "n:0.10",
		"A9": "s:=1+1 stays", "B9": "s:=SUM(A1)", "C9": "b:1", "A12": `f:A8&"!"`, "B12": `f:B8&"!"`,
	})
	data := func(items []m) m {
		return m{"title": "Q1", "date": "2026-12-01", "items": items, "rate": num("0.10"), "formula_like": "=SUM(A1)", "ok": true}
	}
	add(fillCase("a row section repeats its rows; numbers and booleans keep their type, a string starting with = stays a string; "+
		"formulas, merged cells, conditional formats, validations, names, the table and the other sheet follow the rows; "+
		"the calculation chain goes", t, data(itemData),
		xfile([]m{
			xsheet("Report", cells, xs{merged: []string{"A1:C1", "E3:F3", "E4:F4", "E5:F5"}, cf: []string{"D3:D5|$D3>100"}, dv: []string{"B3:B5"}, dimension: "A1:F12"}),
			xsheet("Summary", map[string]string{"A1": "f:Report!D6", "A2": "f:SUM(Report!B3:B5)", "A3": "f:'Report'!A12"}, xs{}),
		}, parts, m{"Amounts": "Report!$D$3:$D$5"}, m{"/xl/tables/table1.xml": "A2:D6"})))
	cells0 := map[string]string{}
	for k, v := range cells {
		if strings.ContainsAny(k[:1], "ABCDE") && (k[1:] == "1" || k[1:] == "2") {
			cells0[k] = v
		}
	}
	maps.Copy(cells0, map[string]string{
		"A3": "s:Total", "D3": "f:SUM(#REF!)", "E3": "f:D3*$B$5", "A5": "s:Rate", "B5": "n:0.10",
		"A6": "s:=1+1 stays", "B6": "s:=SUM(A1)", "C6": "b:1", "A9": `f:A5&"!"`, "B9": `f:B5&"!"`,
	})
	add(fillCase("zero items remove the rows; a range left without rows becomes #REF!", t, data([]m{}),
		xfile([]m{
			xsheet("Report", cells0, xs{merged: []string{"A1:C1"}, dimension: "A1:F9"}),
			xsheet("Summary", map[string]string{"A1": "f:Report!D3", "A2": "f:SUM(Report!#REF!)", "A3": "f:'Report'!A9"}, xs{}),
		}, parts, m{"Amounts": "Report!#REF!"}, m{"/xl/tables/table1.xml": "A2:D3"})))
	groups := sheet(map[int][]cellSpec{
		1: {c("A1", "{{#groups}}Group {{title}}")}, 2: {c("A2", "{{#items}}{{.}}"), c("B2", "{{/items}}")},
		3: {c("A3", "Subtotal"), c("B3", formula("COUNTA(A2:A2)")), c("C3", "{{/groups}}")},
		4: {c("A4", "Groups: {{count}}{{#flag}} (flagged){{/flag}}"), c("B4", formula("COUNTA(A1:A3)"))},
	}, "", "")
	t = xlsx([]namedSheet{{"G", groups}}, bookOpts{})
	add(fillCase("row sections nest; a reference from a repetition stays in it, a range from outside covers all; "+
		"a section inside one cell repeats text", t,
		m{"groups": []m{{"title": "G1", "items": []string{"a", "b"}}, {"title": "G2", "items": []string{"c"}}}, "count": 2, "flag": true},
		xfile([]m{xsheet("G", map[string]string{
			"A1": "s:Group G1", "A2": "s:a", "A3": "s:b", "A4": "s:Subtotal", "B4": "f:COUNTA(A2:A3)", "A5": "s:Group G2",
			"A6": "s:c", "A7": "s:Subtotal", "B7": "f:COUNTA(A6:A6)", "A8": "s:Groups: 2 (flagged)", "B8": "f:COUNTA(A1:A7)",
		}, xs{})}, sorted(xlsxParts, []string{sheet1}), nil, nil)))
	one := func(rows map[int][]cellSpec) []byte { return xlsx([]namedSheet{{"S", sheet(rows, "", "")}}, bookOpts{}) }
	add(fillCase("an image tag is not allowed in xlsx", one(map[int][]cellSpec{1: {c("A1", "{{%logo}}")}}), m{}, nil,
		prob("tag", sheet1, "{{%logo}}")))
	add(fillCase("row sections must nest", one(map[int][]cellSpec{1: {c("A1", "{{#a}}")}, 2: {c("A2", "{{#b}}")}, 3: {c("A3", "{{/a}}")}, 4: {c("A4", "{{/b}}")}}),
		m{}, nil, prob("section", sheet1, "{{/a}}")))
	add(fillCase("a row section never closed", one(map[int][]cellSpec{1: {c("A1", "{{#a}}"), c("B1", "x")}}), m{}, nil,
		prob("section", sheet1, "{{#a}}")))
	add(fillCase("600 by 600 repetitions of three rows would pass the 1048576 rows of a sheet",
		one(map[int][]cellSpec{1: {c("A1", "{{#a}}")}, 2: {c("A2", "{{#b}}")}, 4: {c("A4", "{{/b}}")}, 5: {c("A5", "{{/a}}")}}),
		m{"a": range0(600), "b": range0(600)}, nil, prob("output_bytes", sheet1, "{{#b}}")))
	return file("fillXlsx", byHand, cases)
}

const slide1 = "/ppt/slides/slide1.xml"

var pptxParts = []string{"/[Content_Types].xml", "/_rels/.rels", "/ppt/presentation.xml", "/ppt/_rels/presentation.xml.rels", "/ppt/slides/slide1.xml"}

// pfile describes a filled presentation as internal/describe does.
func pfile(slides []m, parts []string) m {
	if parts == nil {
		parts = pptxParts
	}
	return m{"slides": slides, "parts": sorted(parts)}
}

func texts(lines ...string) m { return m{"text": lines} }

func fillPptx() m {
	img := m{"data": b64(png(20, 10))}
	img40 := m{"data": img["data"], "width": 40}
	var cases []m
	add := func(c m) { cases = append(cases, c) }
	p := func(runs ...any) []any { return runs }
	t := pptx([]slide{{
		[]string{
			shape(2, [][]any{p("Hello ", bold("{{na"), "me}}")}, square),
			shape(3, [][]any{p("{{#items}}"), p("• {{.}}"), p("{{/items}}")}, square),
			shape(4, [][]any{p("{{addr}}")}, square),
		},
		[]string{shape(2, [][]any{p("Speaker: {{speaker}}")}, square)},
	}})
	add(fillCase("shapes and notes are filled; paragraphs repeat; a line feed becomes a:br", t,
		m{"name": "Ann", "items": []string{"a", "b"}, "addr": "L1\nL2", "speaker": "Bo"},
		pfile([]m{{"shapes": []m{texts("Hello <b>Ann</b>"), texts("• a", "• b"), texts("L1\nL2")}, "ids": []string{"1", "2", "3", "4"}, "notes": []string{"Speaker: Bo"}}},
			sorted(pptxParts, []string{"/ppt/slides/_rels/slide1.xml.rels", "/ppt/notesSlides/notesSlide1.xml"}))))
	t = pptx([]slide{{[]string{ptable(2, [][]string{{"Name", "Qty"}, {"{{#rows}}{{n}}", "{{q}}{{/rows}}"}})}, nil}})
	add(fillCase("tags in two cells of one row repeat the row", t, m{"rows": []m{{"n": "a", "q": 1}, {"n": "b", "q": 2}}},
		pfile([]m{{"shapes": []m{{"table": [][]string{{"Name", "Qty"}, {"a", "1"}, {"b", "2"}}}}, "ids": []string{"1", "2"}}}, nil)))
	t = pptx([]slide{{[]string{shape(2, [][]any{p("{{%pic}}")}, &xfrm{100, 200, 300000, 150000})}, nil}})
	withImage := sorted(pptxParts, []string{"/ppt/media/image-tpl1.png", "/ppt/slides/_rels/slide1.xml.rels"})
	picture := func(where string) []m {
		return []m{{"shapes": []m{{"picture": "/ppt/media/image-tpl1.png " + where}}, "ids": []string{"1", "2"}}}
	}
	add(fillCase("an image shape becomes a picture at the shape's place and size", t, m{"pic": img},
		pfile(picture("100,200 300000x150000"), withImage)))
	add(fillCase("a picture with a width takes its height from the aspect ratio", t, m{"pic": img40},
		pfile(picture("100,200 381000x190500"), withImage)))
	t = pptx([]slide{{[]string{shape(2, [][]any{p("{{%pic}}")}, nil, [2]string{"type", "pic"}, [2]string{"idx", "1"})}, nil}})
	add(fillCase("a placeholder shape without a position of its own keeps the layout's: the picture fills the placeholder", t,
		m{"pic": img40}, pfile(picture("placeholder pic 1"), withImage)))
	t = pptx([]slide{{[]string{
		shape(2, [][]any{p("{{#vip}}VIP")}, square), shape(3, [][]any{p("Gold{{/vip}}")}, square), shape(4, [][]any{p("Always")}, square),
	}, nil}})
	add(fillCase("a section over shapes shows them", t, m{"vip": true},
		pfile([]m{{"shapes": []m{texts("VIP"), texts("Gold"), texts("Always")}, "ids": []string{"1", "2", "3", "4"}}}, nil)))
	add(fillCase("a section over shapes hides them", t, m{"vip": false},
		pfile([]m{{"shapes": []m{texts("Always")}, "ids": []string{"1", "4"}}}, nil)))
	add(fillCase("repeated shapes get new IDs", t, m{"vip": []int{1, 2}},
		pfile([]m{{"shapes": []m{texts("VIP"), texts("Gold"), texts("VIP"), texts("Gold"), texts("Always")}, "ids": []string{"1", "2", "3", "5", "6", "4"}}}, nil)))
	t = pptx([]slide{{[]string{shape(2, [][]any{p("Photo {{%pic}}")}, square)}, nil}})
	add(fillCase("an image tag must be the whole text of its shape", t, m{"pic": img}, nil, prob("tag", slide1, "{{%pic}}")))
	return file("fillPptx", byHand, cases)
}
