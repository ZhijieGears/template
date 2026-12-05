// docxtemplater 3.71.1 (pizzip 3.3.0) on one part: node --expose-gc docxtemplater.mjs <part> <fill|batch>.
// Delimiters are set to {{ }}, so the cases' Mustache tags are its tags ({{#x}}, {{^x}}, {{/x}}, {{x}}); paragraph
// loops and line breaks are on, a missing value gives nothing. A template is opened and compiled for every data
// set, as its documentation does (one Docxtemplater instance renders once).
import { main } from "./harness.mjs";

let PizZip, Docxtemplater;

function render(template, data) {
  const doc = new Docxtemplater(new PizZip(template), {
    paragraphLoop: true,
    linebreaks: true,
    delimiters: { start: "{{", end: "}}" },
    nullGetter: () => "",
    errorLogging: false,
  });
  doc.render(data);
  return doc.getZip().generate({ type: "nodebuffer", compression: "DEFLATE" });
}

function one(template, data) {
  try {
    return { problems: [], file: render(template, data) };
  } catch {
    return { problems: [{ code: "tag" }] };
  }
}

const [part, kind] = process.argv.slice(2);
await main({
  part,
  kind,
  text: true,
  setup: async () => {
    PizZip = (await import("pizzip")).default;
    Docxtemplater = (await import("docxtemplater")).default;
  },
  prepare: (c) => {
    if (kind === "batch") {
      const t = Buffer.from(c.request.template, "base64");
      return () => ({ results: c.request.data.map((d) => one(t, d)) });
    }
    const t = Buffer.from(c.params.template, "base64");
    return () => one(t, c.data);
  },
});
