// xlsx-template 1.4.7 on one xlsx part: node --expose-gc xlsx_template.mjs <part> <fill|stream>. Its placeholders
// are ${field} and, for a row repeated per item, ${table:list.field} (README of 1.4.7); before the timing each
// template's shared strings are rewritten into that syntax: a row whose first cell opens {{#list}} and whose last
// cell closes {{/list}} becomes a table row, every other {{field}} a ${field}. What it cannot say (row blocks over
// several rows, inverted and equality sections, sections inside a cell) stays as written, and those cases fail.
// Data keeps JSON numbers as numbers, so a number cell is written as a number.
import PizZip from "pizzip";
import { main } from "./harness.mjs";

let XlsxTemplate;

const tag = /\{\{\s*([#^/]?)([^{}]*?)\s*\}\}/g;

function sharedStrings(xml) {
  return [...xml.matchAll(/<si>([\s\S]*?)<\/si>/g)].map((m) => [...m[1].matchAll(/<t[^>]*>([\s\S]*?)<\/t>/g)].map((t) => t[1]).join(""));
}

function rewrite(template) {
  const zip = new PizZip(template);
  const sstFile = zip.file("xl/sharedStrings.xml");
  if (!sstFile) return template;
  const sst = sharedStrings(sstFile.asText());
  const added = [];
  const index = (text) => {
    added.push(text);
    return sst.length + added.length - 1;
  };
  for (const name of Object.keys(zip.files).filter((n) => /^xl\/worksheets\/[^/]+\.xml$/.test(n))) {
    const xml = zip.file(name).asText().replace(/<row\b[^>]*>[\s\S]*?<\/row>/g, (row) => {
      const cells = [...row.matchAll(/<c\b[^>]*t="s"[^>]*>\s*<v>(\d+)<\/v>\s*<\/c>/g)];
      const texts = cells.map((c) => sst[Number(c[1])]);
      const open = texts.length ? /^\{\{#([^{}=]+)\}\}/.exec(texts[0]) : null;
      const list = open && texts[texts.length - 1].endsWith(`{{/${open[1]}}}`) ? open[1] : null;
      let i = 0;
      return row.replace(/(<c\b[^>]*t="s"[^>]*>\s*<v>)(\d+)(<\/v>)/g, (m, a, v, b) => {
        let text = texts[i++];
        if (list) text = text.replace(`{{#${list}}}`, "").replace(`{{/${list}}}`, "");
        if (/\{\{\s*[#^/]/.test(text)) return m;
        const out = text.replace(tag, (t, kind, field) => (list ? `\${table:${list}.${field}}` : `\${${field}}`));
        return out === text ? m : a + index(out) + b;
      });
    });
    zip.file(name, xml);
  }
  const esc = (s) => s.replace(/&(?!(amp|lt|gt|quot|apos);)/g, "&amp;");
  const sstXML = sstFile.asText().replace(/<\/sst>\s*$/, added.map((t) => `<si><t xml:space="preserve">${esc(t)}</t></si>`).join("") + "</sst>");
  zip.file("xl/sharedStrings.xml", sstXML.replace(/uniqueCount="\d+"/, `uniqueCount="${sst.length + added.length}"`));
  return zip.generate({ type: "nodebuffer", compression: "DEFLATE" });
}

function sheets(template) {
  const wb = new PizZip(template).file("xl/workbook.xml").asText();
  return [...wb.matchAll(/<sheet\b/g)].map((_, i) => i + 1);
}

const [part, kind] = process.argv.slice(2);
await main({
  part,
  kind,
  text: false,
  setup: async () => {
    XlsxTemplate = (await import("xlsx-template")).default;
  },
  prepare: (c) => {
    let t, n;
    try {
      t = rewrite(Buffer.from(c.params.template, "base64"));
      n = sheets(t);
    } catch {
      return () => ({ problems: [{ code: "malformed" }] });
    }
    return () => {
      const x = new XlsxTemplate(t);
      for (const s of n) x.substitute(s, c.data);
      return { problems: [], file: x.generate({ type: "nodebuffer", compression: "DEFLATE" }) };
    };
  },
});
