// easy-template-x 8.1.1 on the docx part: node --expose-gc easy_template_x.mjs <part>. Delimiters are set to
// {{ }} with # and / for containers and paragraph loops are preferred, so the cases' sections and placeholders are its tags. It has no limits: the case
// built to pass 1000000 iterations exhausts Node.js 24's default 2 GB heap, a fatal error, so it counts as failed
// without running.
import { main } from "./harness.mjs";

let handler;

const [part] = process.argv.slice(2);
await main({
  part,
  kind: "fill",
  text: true,
  setup: async () => {
    const { TemplateHandler } = await import("easy-template-x");
    handler = new TemplateHandler({
      delimiters: { tagStart: "{{", tagEnd: "}}", containerTagOpen: "#", containerTagClose: "/" },
      preferParagraphLoops: true,
    });
  },
  prepare: (c) => {
    if (c.note.includes("pass the 1000000 iterations")) return () => null;
    const t = Buffer.from(c.params.template, "base64");
    return async () => {
      try {
        return { problems: [], file: Buffer.from(await handler.process(t, c.data)) };
      } catch {
        return { problems: [{ code: "tag" }] };
      }
    };
  },
});
