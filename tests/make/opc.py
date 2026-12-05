"""Builders of small Office Open XML templates for tests/make/make.py: every part written as XML text and packed
by the zipfile module with fixed entry dates, so the same script gives the same bytes."""
import base64
import struct
import zipfile
import zlib
from io import BytesIO
from xml.sax.saxutils import escape

W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
R = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
A = "http://schemas.openxmlformats.org/drawingml/2006/main"
P = "http://schemas.openxmlformats.org/presentationml/2006/main"
S = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
WP = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
MC = "http://schemas.openxmlformats.org/markup-compatibility/2006"
WPS = "http://schemas.microsoft.com/office/word/2010/wordprocessingShape"
XDR = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"
RT = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
OX = "application/vnd.openxmlformats-officedocument."
DECL = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'
DATE = (1980, 1, 1, 0, 0, 0)


def png(width, height):
    """A grey RGB PNG of the given size."""
    def chunk(t, d):
        c = t + d
        return struct.pack(">I", len(d)) + c + struct.pack(">I", zlib.crc32(c) & 0xFFFFFFFF)
    raw = zlib.compress(b"".join(b"\x00" + b"\x80\x80\x80" * width for _ in range(height)), 9)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)) +
            chunk(b"IDAT", raw) + chunk(b"IEND", b""))


def b64(b):
    return base64.b64encode(b).decode()


def pack(parts):
    """A ZIP of the parts in the order given; bytes values are stored as they are, text as UTF-8."""
    buf = BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data in parts:
            info = zipfile.ZipInfo(name, DATE)
            info.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(info, data.encode() if isinstance(data, str) else data)
    return buf.getvalue()


def rels(items):
    out = [DECL, '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">']
    for rid, typ, target in items:
        out.append(f'<Relationship Id="{rid}" Type="{RT}{typ}" Target="{target}"/>')
    out.append("</Relationships>")
    return "".join(out)


def types(overrides, defaults=()):
    out = [DECL, '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">',
           '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>',
           '<Default Extension="xml" ContentType="application/xml"/>']
    for ext, ct in defaults:
        out.append(f'<Default Extension="{ext}" ContentType="{ct}"/>')
    for name, ct in overrides:
        out.append(f'<Override PartName="{name}" ContentType="{ct}"/>')
    out.append("</Types>")
    return "".join(out)



WORD_NS = f'xmlns:w="{W}" xmlns:r="{R}" xmlns:wp="{WP}" xmlns:a="{A}" xmlns:mc="{MC}" xmlns:wps="{WPS}"'


def run(text, bold=False):
    rpr = "<w:rPr><w:b/></w:rPr>" if bold else ""
    return f'<w:r>{rpr}<w:t xml:space="preserve">{escape(text)}</w:t></w:r>'


def para(*runs):
    """A paragraph of runs: a str is one plain run, a (text, True) tuple a bold run, other markup as it is."""
    out = []
    for r in runs:
        if isinstance(r, tuple):
            out.append(run(*r))
        elif r.startswith("<"):
            out.append(r)
        else:
            out.append(run(r))
    return "<w:p>" + "".join(out) + "</w:p>"


def table(rows):
    """A table whose cells hold one paragraph of text each."""
    out = ["<w:tbl><w:tblPr/><w:tblGrid>", "<w:gridCol/>" * max(len(r) for r in rows), "</w:tblGrid>"]
    for r in rows:
        out.append("<w:tr>" + "".join(f"<w:tc>{para(c)}</w:tc>" for c in r) + "</w:tr>")
    out.append("</w:tbl>")
    return "".join(out)


def docx(body, stories=(), extra=(), declaration=""):
    """A Word document: body is the markup inside w:body; stories are (kind, name, markup inside the root) for
    headers (hdr), footers (ftr)."""
    overrides = [("/word/document.xml", OX + "wordprocessingml.document.main+xml")]
    doc_rels, parts = [], []
    for i, (kind, name, inner) in enumerate(stories):
        root, typ = {"header": ("hdr", "header"), "footer": ("ftr", "footer")}[kind]
        overrides.append((f"/word/{name}", OX + f"wordprocessingml.{typ}+xml"))
        doc_rels.append((f"rId{i + 1}", kind, name))
        parts.append((f"word/{name}", f"{DECL}<w:{root} {WORD_NS}>{inner}</w:{root}>"))
    out = [("[Content_Types].xml", types(overrides)),
           ("_rels/.rels", rels([("rId1", "officeDocument", "word/document.xml")])),
           ("word/document.xml", f"{DECL}{declaration}<w:document {WORD_NS}><w:body>{body}<w:sectPr/></w:body></w:document>")]
    if doc_rels:
        out.append(("word/_rels/document.xml.rels", rels(doc_rels)))
    return pack(out + parts + list(extra))



def cell(ref, value, style=None):
    """A cell: a str is an inline string, a ("f", text) tuple a formula, ("s", n) a shared string, ("shared", si,
    text or None, ref or None) a shared formula, an int or float a number."""
    s = f' s="{style}"' if style is not None else ""
    if isinstance(value, str):
        return f'<c r="{ref}"{s} t="inlineStr"><is><t xml:space="preserve">{escape(value)}</t></is></c>'
    if isinstance(value, tuple) and value[0] == "f":
        return f'<c r="{ref}"{s}><f>{escape(value[1])}</f><v>0</v></c>'
    if isinstance(value, tuple) and value[0] == "s":
        return f'<c r="{ref}"{s} t="s"><v>{value[1]}</v></c>'
    if isinstance(value, tuple) and value[0] == "shared":
        _, si, text, rng = value
        r = f' ref="{rng}"' if rng else ""
        return f'<c r="{ref}"{s}><f t="shared" si="{si}"{r}>{escape(text or "")}</f><v>0</v></c>'
    return f'<c r="{ref}"{s}><v>{value}</v></c>'


def sheet(rows, after="", dimension=None):
    """A worksheet: rows maps a row number to its cells as (ref, value[, style]) tuples; after is the markup that
    follows sheetData (mergeCells, conditionalFormatting, dataValidations, tableParts...)."""
    dim = f'<dimension ref="{dimension}"/>' if dimension else ""
    body = "".join(f'<row r="{n}">' + "".join(cell(*c) for c in cells) + "</row>" for n, cells in sorted(rows.items()))
    return f'{DECL}<worksheet xmlns="{S}" xmlns:r="{R}">{dim}<sheetData>{body}</sheetData>{after}</worksheet>'


def xlsx(sheets, sst=(), names="", calc_chain=False, extra=(), sheet_rels=None):
    """A workbook of (name, sheet XML) in order; sst the shared strings as rich-string markup inside si; names the
    definedNames markup; sheet_rels maps a sheet index to its relationships (rId, type, target) and parts."""
    overrides = [("/xl/workbook.xml", OX + "spreadsheetml.sheet.main+xml")]
    wb_rels, parts, entries = [], [], []
    for i, (name, xml) in enumerate(sheets):
        overrides.append((f"/xl/worksheets/sheet{i + 1}.xml", OX + "spreadsheetml.worksheet+xml"))
        wb_rels.append((f"rId{i + 1}", "worksheet", f"worksheets/sheet{i + 1}.xml"))
        entries.append(f'<sheet name="{escape(name)}" sheetId="{i + 1}" r:id="rId{i + 1}"/>')
        parts.append((f"xl/worksheets/sheet{i + 1}.xml", xml))
        if sheet_rels and i in sheet_rels:
            rs, more = sheet_rels[i]
            parts.append((f"xl/worksheets/_rels/sheet{i + 1}.xml.rels", rels(rs)))
            for pname, ct, data in more:
                overrides.append(("/" + pname, ct))
                parts.append((pname, data))
    if sst:
        overrides.append(("/xl/sharedStrings.xml", OX + "spreadsheetml.sharedStrings+xml"))
        wb_rels.append(("rIdS", "sharedStrings", "sharedStrings.xml"))
        parts.append(("xl/sharedStrings.xml", f'{DECL}<sst xmlns="{S}" count="{len(sst)}" uniqueCount="{len(sst)}">' +
                      "".join(f"<si>{s}</si>" for s in sst) + "</sst>"))
    if calc_chain:
        overrides.append(("/xl/calcChain.xml", OX + "spreadsheetml.calcChain+xml"))
        wb_rels.append(("rIdC", "calcChain", "calcChain.xml"))
        parts.append(("xl/calcChain.xml", f'{DECL}<calcChain xmlns="{S}"><c r="D3" i="1"/></calcChain>'))
    dn = f"<definedNames>{names}</definedNames>" if names else ""
    wb = f'{DECL}<workbook xmlns="{S}" xmlns:r="{R}"><sheets>{"".join(entries)}</sheets>{dn}<calcPr calcId="191029"/></workbook>'
    return pack([("[Content_Types].xml", types(overrides)),
                 ("_rels/.rels", rels([("rId1", "officeDocument", "xl/workbook.xml")])),
                 ("xl/workbook.xml", wb), ("xl/_rels/workbook.xml.rels", rels(wb_rels))] + parts + list(extra))



PPT_NS = f'xmlns:a="{A}" xmlns:r="{R}" xmlns:p="{P}"'


def dpara(*runs):
    out = []
    for r in runs:
        text, bold = (r, False) if isinstance(r, str) else r
        b = ' b="1"' if bold else ""
        out.append(f'<a:r><a:rPr lang="en-US"{b}/><a:t>{escape(text)}</a:t></a:r>')
    return "<a:p>" + "".join(out) + "</a:p>"


def shape(sid, paras, xfrm=(0, 0, 100, 100), ph=None):
    """A text shape: paras are DrawingML paragraphs, each a list of runs for dpara; xfrm None leaves the position to
    the layout, as a placeholder (ph, the attributes of p:ph) does."""
    body = "".join(dpara(*p) for p in paras)
    nv = "<p:nvPr/>" if ph is None else "<p:nvPr><p:ph " + " ".join(f'{k}="{v}"' for k, v in ph.items()) + "/></p:nvPr>"
    sp = "<p:spPr/>"
    if xfrm is not None:
        x, y, cx, cy = xfrm
        sp = f'<p:spPr><a:xfrm><a:off x="{x}" y="{y}"/><a:ext cx="{cx}" cy="{cy}"/></a:xfrm></p:spPr>'
    return (f'<p:sp><p:nvSpPr><p:cNvPr id="{sid}" name="Shape {sid}"/><p:cNvSpPr/>{nv}</p:nvSpPr>'
            f'{sp}<p:txBody><a:bodyPr/><a:lstStyle/>{body}</p:txBody></p:sp>')


def ptable(sid, rows):
    out = [f'<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="{sid}" name="Table {sid}"/><p:cNvGraphicFramePr/><p:nvPr/>'
           '</p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="100" cy="100"/></p:xfrm><a:graphic>'
           '<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblGrid>',
           '<a:gridCol w="50"/>' * max(len(r) for r in rows), "</a:tblGrid>"]
    for r in rows:
        out.append('<a:tr h="10">' + "".join(f"<a:tc><a:txBody><a:bodyPr/>{dpara(c)}</a:txBody></a:tc>" for c in r) + "</a:tr>")
    out.append("</a:tbl></a:graphicData></a:graphic></p:graphicFrame>")
    return "".join(out)


def slide_xml(shapes):
    return (f'{DECL}<p:sld {PPT_NS}><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/>'
            f'</p:nvGrpSpPr><p:grpSpPr/>{"".join(shapes)}</p:spTree></p:cSld></p:sld>')


def pptx(slides):
    """A presentation of slides, each (shapes, notes shapes or None)."""
    overrides = [("/ppt/presentation.xml", OX + "presentationml.presentation.main+xml")]
    pres_rels, parts, ids = [], [], []
    for i, (shapes, notes) in enumerate(slides):
        n = i + 1
        overrides.append((f"/ppt/slides/slide{n}.xml", OX + "presentationml.slide+xml"))
        pres_rels.append((f"rId{n}", "slide", f"slides/slide{n}.xml"))
        ids.append(f'<p:sldId id="{255 + n}" r:id="rId{n}"/>')
        parts.append((f"ppt/slides/slide{n}.xml", slide_xml(shapes)))
        if notes is not None:
            overrides.append((f"/ppt/notesSlides/notesSlide{n}.xml", OX + "presentationml.notesSlide+xml"))
            parts.append((f"ppt/slides/_rels/slide{n}.xml.rels", rels([("rId1", "notesSlide", f"../notesSlides/notesSlide{n}.xml")])))
            parts.append((f"ppt/notesSlides/notesSlide{n}.xml",
                          slide_xml(notes).replace("<p:sld ", "<p:notes ").replace("</p:sld>", "</p:notes>")))
    pres = f'{DECL}<p:presentation {PPT_NS}><p:sldIdLst>{"".join(ids)}</p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>'
    return pack([("[Content_Types].xml", types(overrides)),
                 ("_rels/.rels", rels([("rId1", "officeDocument", "ppt/presentation.xml")])),
                 ("ppt/presentation.xml", pres), ("ppt/_rels/presentation.xml.rels", rels(pres_rels))] + parts)
