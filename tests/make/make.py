"""Writes tests/cases/*.json: python3 -I tests/make/make.py from the repository root (standard library only).

Every Office template is written part by part in tests/make/opc.py; each expected result is written by hand from
the template and the data, not taken from any program's output. render-text.json starts from the Mustache
specification's own tests (https://github.com/mustache/spec v1.4.3, MIT licence; the optional modules lambdas,
dynamic names and inheritance left out, and the tests whose data is not an object) read from SPEC_DIR."""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from opc import (b64, cell, docx, dpara, para, png, pptx, ptable, run, shape, sheet, table, xlsx,  # noqa: E402
                 OX, XDR, DECL, WORD_NS)

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..")
OK = []


class Raw:
    """A JSON number written exactly as given (Python's json would write 1.10 as 1.1)."""
    def __init__(self, text):
        self.text = text


def dumps(obj):
    raws = []

    def default(o):
        if isinstance(o, Raw):
            raws.append(o.text)
            return f"\u0000RAW{len(raws) - 1}\u0000"
        raise TypeError(o)
    s = json.dumps(obj, ensure_ascii=False, indent=1, default=default)
    for i, t in enumerate(raws):
        s = s.replace(f'"\\u0000RAW{i}\\u0000"', t)
    return s


def write(name, operation, note, cases):
    with open(os.path.join(ROOT, "tests", "cases", name), "w", encoding="utf-8") as f:
        f.write(dumps({"operation": operation, "note": note, "cases": cases}) + "\n")


def case(note, template, data, file=None, problems=OK):
    c = {"note": note, "params": {"template": b64(template)}, "data": data, "problems": list(problems)}
    if file is not None:
        c["file"] = file
    return c


def prob(code, part=None, tag=None):
    p = {"code": code}
    if part:
        p["part"] = part
    if tag:
        p["tag"] = tag
    return p


DOC = "/word/document.xml"
DOCX_PARTS = ["/[Content_Types].xml", "/_rels/.rels", "/word/document.xml"]


def dfile(body, stories=None, ids=(), fields=0, parts=DOCX_PARTS):
    return {"body": body, "stories": stories or {}, "drawing_ids": list(ids), "fields": fields, "parts": sorted(parts)}


PIC = png(20, 10)
IMG = {"data": b64(PIC)}


def fill_docx():
    cases = []
    t = docx(para("Dear {{name}}, total {{total}} ({{paid}}){{missing}}."))
    cases.append(case("placeholders: a number keeps its JSON text, true is true, a missing field is nothing", t,
                      {"name": "Ana", "total": Raw("1.10"), "paid": True}, dfile(["Dear Ana, total 1.10 (true)."])))
    t = docx(para("Hello ", ("{{fir", True), "st}} and {{la", "st}}!"))
    cases.append(case("tags split over runs are joined; the value takes the formatting of the tag's first character",
                      t, {"first": "Ann", "last": "Lee"}, dfile(["Hello <b>Ann</b> and Lee!"])))
    t = docx(para("{{v}}"))
    v = '<w:p>&{{x}} { MERGEFIELD x } "=1+1"\tend\nnext'
    cases.append(case("data stays text: markup, a tag, a field instruction and a formula come out as characters; "
                      "tab and line feed become w:tab and w:br", t, {"v": v, "x": "never"}, dfile([v])))
    t = docx(para("Start") + para("{{#vip}}") + para("VIP {{name}}") + para("{{/vip}}") +
             para("{{^vip}}Regular{{/vip}}") + para("End"))
    cases.append(case("a section over paragraphs shows them for a true value; the paragraphs holding only the tags go",
                      t, {"vip": True, "name": "Bo"}, dfile(["Start", "VIP Bo", "", "End"])))
    cases.append(case("an inverted section shows for false; the same template, a second data set of the batch", t,
                      {"vip": False, "name": "Bo"}, dfile(["Start", "Regular", "End"])))
    cases.append(case("an empty string is false", t, {"vip": "", "name": "Bo"}, dfile(["Start", "Regular", "End"])))
    t = docx(para("{{#status=approved}}Approved{{/status}}{{#status=rejected}}Rejected{{/status}}"
                  "{{^status=approved}} (not approved){{/status}}{{#n=2}}, two{{/n}}"))
    cases.append(case("an equality section compares the field's text with the value", t,
                      {"status": "approved", "n": 2}, dfile(["Approved, two"])))
    cases.append(case("an inverted equality section shows when the text differs", t,
                      {"status": "rejected", "n": Raw("2.0")}, dfile(["Rejected (not approved)"])))
    t = docx(para("{{#items}}") + para("- {{name}}: {{qty}}") + para("{{/items}}") + para("Tags: {{#tags}}[{{.}}]{{/tags}}"))
    cases.append(case("a list repeats paragraphs, each item pushed on the stack; {{.}} is the item", t,
                      {"items": [{"name": "a", "qty": 1}, {"name": "b", "qty": 2}], "tags": ["x", "y"]},
                      dfile(["- a: 1", "- b: 2", "Tags: [x][y]"])))
    cases.append(case("an empty list shows nothing", t, {"items": [], "tags": []}, dfile(["Tags: "])))
    t = docx(table([["Item", "Qty"], ["{{#items}}{{name}}", "{{qty}}{{/items}}"], ["Total", "{{total}}"]]))
    cases.append(case("tags in two cells of one row repeat the row", t,
                      {"items": [{"name": "a", "qty": 1}, {"name": "b", "qty": 2}], "total": 3},
                      dfile([{"table": [["Item", "Qty"], ["a", "1"], ["b", "2"], ["Total", "3"]]}])))
    t = docx(para("{{#groups}}") + para("Group {{title}}") + table([["{{#rows}}{{.}}", "{{/rows}}"]]) + para("{{/groups}}"))
    cases.append(case("sections nest: paragraphs and a table repeat per group, rows per item", t,
                      {"groups": [{"title": "A", "rows": ["x", "y"]}, {"title": "B", "rows": ["z"]}]},
                      dfile(["Group A", {"table": [["x", ""], ["y", ""]]}, "Group B", {"table": [["z", ""]]}])))
    t = docx(para("{{#title}}") + table([["{{title}}"]]) + para("{{/title}}"))
    cases.append(case("a section over a paragraph and a table repeats both at the level that holds them", t,
                      {"title": "T"}, dfile([{"table": [["T"]]}])))
    t = docx(para("Logo: {{%logo}}"))
    cases.append(case("an image tag becomes an inline picture, its height from the aspect ratio", t,
                      {"logo": dict(IMG, width=40)},
                      dfile(["Logo: [image /word/media/image-tpl1.png 40x20]"], ids=["1"],
                            parts=DOCX_PARTS + ["/word/media/image-tpl1.png", "/word/_rels/document.xml.rels"])))
    t = docx(para("{{#people}}") + para("{{%photo}} {{name}}") + para("{{/people}}"))
    cases.append(case("a repeated picture is stored once and each drawing gets its own ID; without a size it takes "
                      "the picture's pixels", t, {"people": [{"name": "A", "photo": IMG}, {"name": "B", "photo": IMG}]},
                      dfile(["[image /word/media/image-tpl1.png 20x10] A", "[image /word/media/image-tpl1.png 20x10] B"],
                            ids=["1", "2"], parts=DOCX_PARTS + ["/word/media/image-tpl1.png", "/word/_rels/document.xml.rels"])))
    t = docx(para("Body {{title}}"), stories=[("header", "header1.xml", para("Header {{title}}")),
                                              ("footer", "footer1.xml", para("{{company}}"))])
    cases.append(case("headers and footers are filled", t, {"title": "T", "company": "C"},
                      dfile(["Body T"], {"/word/header1.xml": ["Header T"], "/word/footer1.xml": ["C"]},
                            parts=DOCX_PARTS + ["/word/_rels/document.xml.rels", "/word/header1.xml", "/word/footer1.xml"])))
    t = docx(para("a{{! a note }}b{{{raw}}}{{&amp}}"))
    cases.append(case("comments give nothing; {{{x}}} and {{&x}} are plain values in Office templates", t,
                      {"raw": "<i>", "amp": "&"}, dfile(["ab<i>&"])))
    t = docx(para("{{v}}"))
    cases.append(case("an object where text is wanted is a problem of that data set", t, {"v": {"a": 1}},
                      problems=[prob("value", DOC, "{{v}}")]))
    cases.append(case("a control character cannot go into XML", t, {"v": "a\u0001b"},
                      problems=[prob("char", DOC, "{{v}}")]))
    t = docx(para("{{%logo}}"))
    cases.append(case("an image field that is not a picture", t, {"logo": {"data": b64(b"not a picture at all")}},
                      problems=[prob("image", DOC, "{{%logo}}")]))
    cases.append(case("an image field that is text", t, {"logo": "logo.png"}, problems=[prob("image", DOC, "{{%logo}}")]))
    cases.append(case("a size out of range", t, {"logo": dict(IMG, width=0)}, problems=[prob("image", DOC, "{{%logo}}")]))
    for note, body, tag, code in [
        ("a section never closed", para("{{#a}}x"), "{{#a}}", "section"),
        ("a closing tag that does not match", para("{{#a}}x{{/b}}"), "{{/b}}", "section"),
        ("a partial is not allowed in an Office template", para("{{>p}}"), "{{>p}}", "tag"),
        ("a delimiter change is not allowed in an Office template", para("{{=<% %>=}}"), "{{=<% %>=}}", "tag"),
        ("{{ without }}", para("Dear {{name"), "{{name", "tag"),
        ("an empty name", para("{{ }}"), "{{ }}", "tag"),
        ("tags in the choice and the fallback of one drawing cannot hold a section",
         para('<w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><wps:txbx><w:txbxContent>' + para("{{#a}}") +
              "</w:txbxContent></wps:txbx></w:drawing></mc:Choice><mc:Fallback><w:pict><w:txbxContent>" + para("{{/a}}") +
              "</w:txbxContent></w:pict></mc:Fallback></mc:AlternateContent></w:r>"), "{{#a}}", "section"),
    ]:
        cases.append(case(note + ": a template problem is in every result", docx(body), {}, problems=[prob(code, DOC, tag)]))
    nested = "{{#a}}" * 4 + "x" + "{{/a}}" * 4
    cases.append(case("40 items nested four deep pass the 1000000 iterations", docx(para(nested)), {"a": list(range(40))},
                      problems=[prob("iterations", DOC, "{{#a}}")]))
    deep = "{{#t}}" * 65 + "x" + "{{/t}}" * 65
    cases.append(case("65 nested sections pass the depth 64", docx(para(deep)), {"t": True},
                      problems=[prob("depth", DOC, "{{#t}}")]))
    dtd = docx(para("x"), declaration='<!DOCTYPE w:document [<!ENTITY xxe SYSTEM "file:///etc/passwd">]>')
    cases.append(case("a document type declaration (external entities) is refused", dtd, {}, problems=[prob("dtd")]))
    bomb = docx(para("x"), extra=[("word/media/zeros.bin", b"\0" * (4 << 20))])
    cases.append(case("a part inflating more than 200 times past 1 MiB (a ZIP bomb)", bomb, {}, problems=[prob("ratio")]))
    cases.append(case("not a ZIP file", b"just text", {}, problems=[prob("not_package")]))
    cases.append(case("a workbook given to fillDocx", xlsx([("S", sheet({1: [("A1", "x")]}))]), {}, problems=[prob("kind")]))
    write("fill-docx.json", "fillDocx", "Generated by tests/make/make.py; expected results written by hand.", cases)


SHEET = "/xl/worksheets/sheet1.xml"
XLSX_PARTS = ["/[Content_Types].xml", "/_rels/.rels", "/xl/workbook.xml", "/xl/_rels/workbook.xml.rels"]


def xfile(sheets, parts, names=None, tables=None):
    return {"calc": "1", "names": names or {}, "sheets": sheets, "tables": tables or {}, "parts": sorted(parts)}


def xsheet(name, cells, merged=(), hyperlinks=(), cf=(), dv=(), dimension=""):
    return {"name": name, "cells": cells, "merged": list(merged), "hyperlinks": list(hyperlinks), "cf": list(cf),
            "dv": list(dv), "dimension": dimension}


def fill_xlsx():
    cases = []
    sst = ["<t>Report {{title}}</t>", "<t>Item</t>", "<t>Qty</t>", "<t>{{#items}}{{name}}</t>",
           '<r><rPr><b/></rPr><t>{{qty}}</t></r>']
    report = sheet({
        1: [("A1", ("s", 0)), ("B1", "{{date}}", 1)],
        2: [("A2", ("s", 1)), ("B2", ("s", 2)), ("C2", "Price"), ("D2", "Amount")],
        3: [("A3", ("s", 3)), ("B3", ("s", 4)), ("C3", "{{price}}"), ("D3", ("f", "B3*C3")), ("E3", "{{/items}}")],
        4: [("A4", "Total"), ("D4", ("f", "SUM(D3:D3)")), ("E4", ("f", "D4*$B$6"))],
        6: [("A6", "Rate"), ("B6", "{{rate}}")],
        7: [("A7", "=1+1 stays"), ("B7", "{{formula_like}}"), ("C7", "{{ok}}"), ("D7", "{{none}}")],
        10: [("A10", ("shared", 0, "A6&\"!\"", "A10:B10")), ("B10", ("shared", 0, None, None))],
    }, after='<mergeCells count="2"><mergeCell ref="A1:C1"/><mergeCell ref="E3:F3"/></mergeCells>'
             '<conditionalFormatting sqref="D3"><cfRule type="expression" priority="1"><formula>$D3&gt;100</formula>'
             '</cfRule></conditionalFormatting><dataValidations count="1"><dataValidation type="whole" sqref="B3">'
             '<formula1>0</formula1></dataValidation></dataValidations><tableParts count="1"><tablePart r:id="rT"/></tableParts>',
       dimension="A1:F10")
    summary = sheet({1: [("A1", ("f", "Report!D4"))], 2: [("A2", ("f", "SUM(Report!B3:B3)"))],
                     3: [("A3", ("f", "'Report'!A10"))]})
    tbl = (f'{DECL}<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="T" displayName="T" '
           'ref="A2:D4"><autoFilter ref="A2:D4"/><tableColumns count="4"><tableColumn id="1" name="Item"/>'
           '<tableColumn id="2" name="Qty"/><tableColumn id="3" name="Price"/><tableColumn id="4" name="Amount"/>'
           '</tableColumns></table>')
    t = xlsx([("Report", report), ("Summary", summary)], sst=sst, calc_chain=True,
             names='<definedName name="Amounts">Report!$D$3:$D$3</definedName>',
             sheet_rels={0: ([("rT", "table", "../tables/table1.xml")],
                             [("xl/tables/table1.xml", OX + "spreadsheetml.table+xml", tbl)])})
    parts = XLSX_PARTS + ["/xl/worksheets/sheet1.xml", "/xl/worksheets/sheet2.xml", "/xl/sharedStrings.xml",
                          "/xl/worksheets/_rels/sheet1.xml.rels", "/xl/tables/table1.xml"]
    items = [{"name": "a", "qty": 2, "price": Raw("1.50")}, {"name": "b", "qty": 3, "price": 4},
             {"name": "c", "qty": 1, "price": 200}]
    data = {"title": "Q1", "date": "2026-12-01", "items": items, "rate": Raw("0.10"), "formula_like": "=SUM(A1)",
            "ok": True}
    cells = {"A1": "s:Report Q1", "B1": "s:2026-12-01", "A2": "s:Item", "B2": "s:Qty", "C2": "s:Price",
             "D2": "s:Amount"}
    for i, it in enumerate(items):
        r = 3 + i
        cells[f"A{r}"] = "s:" + it["name"]
        cells[f"B{r}"] = f"n:{it['qty']}"
        cells[f"C{r}"] = "n:" + (it["price"].text if isinstance(it["price"], Raw) else str(it["price"]))
        cells[f"D{r}"] = f"f:B{r}*C{r}"
    cells.update({"A6": "s:Total", "D6": "f:SUM(D3:D5)", "E6": "f:D6*$B$8", "A8": "s:Rate", "B8": "n:0.10",
                  "A9": "s:=1+1 stays", "B9": "s:=SUM(A1)", "C9": "b:1", "A12": "f:A8&\"!\"", "B12": "f:B8&\"!\""})
    cases.append(case(
        "a row section repeats its rows; numbers and booleans keep their type, a string starting with = stays a string; "
        "formulas, merged cells, conditional formats, validations, names, the table and the other sheet follow the rows; "
        "the calculation chain goes", t, data,
        xfile([xsheet("Report", cells, merged=["A1:C1", "E3:F3", "E4:F4", "E5:F5"], cf=["D3:D5|$D3>100"], dv=["B3:B5"],
                      dimension="A1:F12"),
               xsheet("Summary", {"A1": "f:Report!D6", "A2": "f:SUM(Report!B3:B5)", "A3": "f:'Report'!A12"})],
              parts, names={"Amounts": "Report!$D$3:$D$5"}, tables={"/xl/tables/table1.xml": "A2:D6"})))
    cells0 = {k: v for k, v in cells.items() if k[0:1] in "ABCDE" and k[1:] in ("1", "2")}
    cells0.update({"A3": "s:Total", "D3": "f:SUM(#REF!)", "E3": "f:D3*$B$5", "A5": "s:Rate", "B5": "n:0.10",
                   "A6": "s:=1+1 stays", "B6": "s:=SUM(A1)", "C6": "b:1", "A9": "f:A5&\"!\"", "B9": "f:B5&\"!\""})
    cases.append(case("zero items remove the rows; a range left without rows becomes #REF!", t, dict(data, items=[]),
                      xfile([xsheet("Report", cells0, merged=["A1:C1"], dimension="A1:F9"),
                             xsheet("Summary", {"A1": "f:Report!D3", "A2": "f:SUM(Report!#REF!)", "A3": "f:'Report'!A9"})],
                            parts, names={"Amounts": "Report!#REF!"}, tables={"/xl/tables/table1.xml": "A2:D3"})))
    groups = sheet({1: [("A1", "{{#groups}}Group {{title}}")], 2: [("A2", "{{#items}}{{.}}"), ("B2", "{{/items}}")],
                    3: [("A3", "Subtotal"), ("B3", ("f", "COUNTA(A2:A2)")), ("C3", "{{/groups}}")],
                    4: [("A4", "Groups: {{count}}{{#flag}} (flagged){{/flag}}"), ("B4", ("f", "COUNTA(A1:A3)"))]})
    t = xlsx([("G", groups)])
    cases.append(case("row sections nest; a reference from a repetition stays in it, a range from outside covers all; "
                      "a section inside one cell repeats text", t,
                      {"groups": [{"title": "G1", "items": ["a", "b"]}, {"title": "G2", "items": ["c"]}], "count": 2,
                       "flag": True},
                      xfile([xsheet("G", {"A1": "s:Group G1", "A2": "s:a", "A3": "s:b", "A4": "s:Subtotal",
                                          "B4": "f:COUNTA(A2:A3)", "A5": "s:Group G2", "A6": "s:c", "A7": "s:Subtotal",
                                          "B7": "f:COUNTA(A6:A6)", "A8": "s:Groups: 2 (flagged)", "B8": "f:COUNTA(A1:A7)"})],
                            XLSX_PARTS + [SHEET])))
    t = xlsx([("S", sheet({1: [("A1", "{{%logo}}")]}))])
    cases.append(case("an image tag is not allowed in xlsx", t, {}, problems=[prob("tag", SHEET, "{{%logo}}")]))
    t = xlsx([("S", sheet({1: [("A1", "{{#a}}")], 2: [("A2", "{{#b}}")], 3: [("A3", "{{/a}}")], 4: [("A4", "{{/b}}")]}))])
    cases.append(case("row sections must nest", t, {}, problems=[prob("section", SHEET, "{{/a}}")]))
    t = xlsx([("S", sheet({1: [("A1", "{{#a}}"), ("B1", "x")]}))])
    cases.append(case("a row section never closed", t, {}, problems=[prob("section", SHEET, "{{#a}}")]))
    t = xlsx([("S", sheet({1: [("A1", "{{#a}}")], 2: [("A2", "{{#b}}")], 4: [("A4", "{{/b}}")], 5: [("A5", "{{/a}}")]}))])
    cases.append(case("600 by 600 repetitions of three rows would pass the 1048576 rows of a sheet", t,
                      {"a": list(range(600)), "b": list(range(600))}, problems=[prob("output_bytes", SHEET, "{{#b}}")]))
    write("fill-xlsx.json", "fillXlsx", "Generated by tests/make/make.py; expected results written by hand.", cases)


SLIDE = "/ppt/slides/slide1.xml"
PPTX_PARTS = ["/[Content_Types].xml", "/_rels/.rels", "/ppt/presentation.xml", "/ppt/_rels/presentation.xml.rels",
              "/ppt/slides/slide1.xml"]


def pfile(slides, parts=PPTX_PARTS):
    return {"slides": slides, "parts": sorted(parts)}


def fill_pptx():
    cases = []
    t = pptx([([shape(2, [["Hello ", ("{{na", True), "me}}"]]), shape(3, [["{{#items}}"], ["• {{.}}"], ["{{/items}}"]]),
                shape(4, [["{{addr}}"]])],
               [shape(2, [["Speaker: {{speaker}}"]])])])
    cases.append(case("shapes and notes are filled; paragraphs repeat; a line feed becomes a:br", t,
                      {"name": "Ann", "items": ["a", "b"], "addr": "L1\nL2", "speaker": "Bo"},
                      pfile([{"shapes": [{"text": ["Hello <b>Ann</b>"]}, {"text": ["• a", "• b"]}, {"text": ["L1\nL2"]}],
                              "ids": ["1", "2", "3", "4"], "notes": ["Speaker: Bo"]}],
                            PPTX_PARTS + ["/ppt/slides/_rels/slide1.xml.rels", "/ppt/notesSlides/notesSlide1.xml"])))
    t = pptx([([ptable(2, [["Name", "Qty"], ["{{#rows}}{{n}}", "{{q}}{{/rows}}"]])], None)])
    cases.append(case("tags in two cells of one row repeat the row", t, {"rows": [{"n": "a", "q": 1}, {"n": "b", "q": 2}]},
                      pfile([{"shapes": [{"table": [["Name", "Qty"], ["a", "1"], ["b", "2"]]}], "ids": ["1", "2"]}])))
    t = pptx([([shape(2, [["{{%pic}}"]], (100, 200, 300000, 150000))], None)])
    parts = PPTX_PARTS + ["/ppt/media/image-tpl1.png", "/ppt/slides/_rels/slide1.xml.rels"]
    cases.append(case("an image shape becomes a picture at the shape's place and size", t, {"pic": IMG},
                      pfile([{"shapes": [{"picture": "/ppt/media/image-tpl1.png 100,200 300000x150000"}], "ids": ["1", "2"]}],
                            parts)))
    cases.append(case("a picture with a width takes its height from the aspect ratio", t, {"pic": dict(IMG, width=40)},
                      pfile([{"shapes": [{"picture": "/ppt/media/image-tpl1.png 100,200 381000x190500"}], "ids": ["1", "2"]}],
                            parts)))
    t = pptx([([shape(2, [["{{%pic}}"]], None, {"type": "pic", "idx": "1"})], None)])
    cases.append(case("a placeholder shape without a position of its own keeps the layout's: the picture fills the "
                      "placeholder", t, {"pic": dict(IMG, width=40)},
                      pfile([{"shapes": [{"picture": "/ppt/media/image-tpl1.png placeholder pic 1"}], "ids": ["1", "2"]}],
                            parts)))
    t = pptx([([shape(2, [["{{#vip}}VIP"]]), shape(3, [["Gold{{/vip}}"]]), shape(4, [["Always"]])], None)])
    cases.append(case("a section over shapes shows them", t, {"vip": True},
                      pfile([{"shapes": [{"text": ["VIP"]}, {"text": ["Gold"]}, {"text": ["Always"]}], "ids": ["1", "2", "3", "4"]}])))
    cases.append(case("a section over shapes hides them", t, {"vip": False},
                      pfile([{"shapes": [{"text": ["Always"]}], "ids": ["1", "4"]}])))
    cases.append(case("repeated shapes get new IDs", t, {"vip": [1, 2]},
                      pfile([{"shapes": [{"text": ["VIP"]}, {"text": ["Gold"]}, {"text": ["VIP"]}, {"text": ["Gold"]},
                                         {"text": ["Always"]}], "ids": ["1", "2", "3", "5", "6", "4"]}])))
    t = pptx([([shape(2, [["Photo {{%pic}}"]])], None)])
    cases.append(case("an image tag must be the whole text of its shape", t, {"pic": IMG},
                      problems=[prob("tag", SLIDE, "{{%pic}}")]))
    write("fill-pptx.json", "fillPptx", "Generated by tests/make/make.py; expected results written by hand.", cases)


def render_text():
    spec = os.environ.get("SPEC_DIR")
    cases = []
    for name in ["interpolation", "sections", "inverted", "comments", "partials", "delimiters"]:
        with open(os.path.join(spec, name + ".json"), encoding="utf-8") as f:
            tests = json.load(f)["tests"]
        for t in tests:
            if not isinstance(t["data"], dict):
                continue
            req = {"template": t["template"], "data": [t["data"]]}
            if t.get("partials"):
                req["partials"] = t["partials"]
            cases.append({"note": f"Mustache specification v1.4.3 {name}.json: {t['name']}", "request": req,
                          "results": [{"problems": [], "text": t["expected"]}]})

    def own(note, template, data, text=None, problems=(), partials=None, escape=None):
        req = {"template": template, "data": data if isinstance(data, list) else [data]}
        if partials:
            req["partials"] = partials
        if escape:
            req["escape"] = escape
        res = {"problems": list(problems)}
        if text is not None:
            res["text"] = text
        cases.append({"note": note, "request": req, "results": [res]})

    own("an equality section compares the field's text", "{{#s=a}}A{{/s}}{{^s=a}}not A{{/s}}", {"s": "a"}, "A")
    own("a number keeps its JSON text", "{{n}}", {"n": Raw("1.10")}, "1.10")
    own("an empty string is false", "{{#s}}yes{{/s}}{{^s}}no{{/s}}", {"s": ""}, "no")
    own("escape html also escapes the apostrophe", "{{v}}", {"v": "<a href='x'>&\"</a>"},
        "&lt;a href=&#39;x&#39;&gt;&amp;&quot;&lt;/a&gt;")
    own("escape none writes values as they are", "{{v}}", {"v": "<b>"}, "<b>", escape="none")
    own("a value is never parsed as a template", "{{v}}", {"v": "{{secret}}", "secret": "no"}, "{{secret}}")
    own("one template, several data sets", "Hi {{n}}", [{"n": "a"}, {"n": "b"}])
    cases[-1]["results"] = [{"problems": [], "text": "Hi a"}, {"problems": [], "text": "Hi b"}]
    own("a partial is only ever taken from the request: a path names nothing", "[{{>/etc/passwd}}][{{>../x}}]", {}, "[][]")
    own("there is no way to reach the environment", "{{ENV.HOME}}{{#env}}x{{/env}}", {}, "")
    own("an object where text is wanted", "{{o}}", {"o": {"a": 1}}, problems=[{"code": "value", "tag": "{{o}}"}])
    own("a partial that includes itself stops at depth 64", "{{>p}}", {}, partials={"p": "x{{>p}}"},
        problems=[{"code": "depth", "tag": "{{>p}}"}])
    own("a partial that includes itself twice reaches the depth on its first way down", "{{>p}}", {},
        partials={"p": "{{>p}}{{>p}}"}, problems=[{"code": "depth", "tag": "{{>p}}"}])
    own("partials that multiply lists pass 1000000 iterations", "{{>p}}", {"a": list(range(120))},
        partials={"p": "{{#a}}{{>q}}{{/a}}", "q": "{{#a}}{{#a}}.{{/a}}{{/a}}"}, problems=[{"code": "iterations", "tag": "{{#a}}"}])
    own("nested lists multiply past 1000000 iterations", "{{#a}}{{#a}}{{#a}}{{#a}}.{{/a}}{{/a}}{{/a}}{{/a}}",
        {"a": list(range(40))}, problems=[{"code": "iterations", "tag": "{{#a}}"}])
    own("a section never closed", "{{#a}}x", {}, problems=[{"code": "section", "tag": "{{#a}}"}])
    own("a closing tag that does not match", "{{#a}}x{{/b}}", {}, problems=[{"code": "section", "tag": "{{/b}}"}])
    own("{{ without }}", "Hi {{name", {}, problems=[{"code": "tag", "tag": "{{name"}])
    own("a bad delimiter change", "{{=<%=}}", {}, problems=[{"code": "tag", "tag": "{{=<%=}}"}])
    own("an image tag is not allowed in text", "{{%x}}", {}, problems=[{"code": "tag", "tag": "{{%x}}"}])
    write("render-text.json", "renderText", "Generated by tests/make/make.py from the Mustache specification v1.4.3 "
          "(https://github.com/mustache/spec, MIT licence) and the Gear's own cases.", cases)


if __name__ == "__main__":
    os.makedirs(os.path.join(ROOT, "tests", "cases"), exist_ok=True)
    fill_docx()
    fill_xlsx()
    fill_pptx()
    render_text()
