// Native benchmark loop for devkit v0.12.9 gearbench (bench/native.yaml), run with node --expose-gc from bench/native:
// prints "value <ns> <cpu-ns> <B>" per sample, "mem <bytes>" when GEARBENCH_MEM=1 and "cases <passed>/<total>".
// mem and B are printed as the raw differences, negative below the baseline, for gearbench to clamp and report
// (devkit v0.12.9 README, bench/native.yaml). The cases come from bench/cases (file and generated cases as
// bench/compare runs them); outputs are compared after bench/describe reads them back, as bench/compare does. Node.js 24 has no allocation counter: B/value is the
// heap growth across one call after a forced GC (process.memoryUsage, heapUsed + external), so a GC inside a call
// makes it an undercount. Time and allocations are over the cases the candidate passes (all of them when it passes
// none), as gearbench's same-case readings are (devkit v0.12.4 README); the indexes go to stderr as "passed 3,7" for
// bench/subset, which times our own on them. The resident memory runs the cases 100 times like devkit's Footprint, or as many times
// as fit in 30 s when one pass is slow (docxtemplater spends 13 s on the docx cases that pass the limits).
import { execFileSync } from "node:child_process";
import { isDeepStrictEqual } from "node:util";

function goRun(args, input) {
  return execFileSync("go", ["run", ...args], { input, maxBuffer: 1 << 30, encoding: "utf8" });
}

function load(part, text) {
  const raw = goRun(["../cases/print", part]);
  const inputs = text ? JSON.parse(raw, (k, v, c) => (typeof v === "number" ? c.source : v)) : JSON.parse(raw);
  return { inputs: inputs.cases, wants: JSON.parse(raw).cases };
}

function described(files) {
  const lines = goRun(["../describe"], files.map((f) => f.toString("base64")).join("\n") + "\n").trim().split("\n");
  return lines.map((l) => JSON.parse(l));
}

function passed(kind, results, wants) {
  const files = [];
  const collect = (r) => {
    if (r && r.file) {
      r.index = files.length;
      files.push(r.file);
    }
  };
  for (const r of results) (r && r.results ? r.results.forEach(collect) : collect(r));
  const ds = files.length ? described(files) : [];
  const shown = (r) => {
    if (!r) return null;
    const out = { problems: r.problems };
    if (r.file) out.file = ds[r.index];
    return out;
  };
  const passing = [];
  results.forEach((r, i) => {
    const w = wants[i];
    let ok = false;
    if (kind === "stream") {
      ok = !!(r && r.file) && isDeepStrictEqual(ds[r.index].sheets?.[0]?.cells, w.cells);
    } else if (kind === "batch") {
      ok = !!(r && r.results) && isDeepStrictEqual(r.results.map(shown), w.results);
    } else {
      const want = { problems: w.problems };
      if ("file" in w) want.file = w.file;
      ok = isDeepStrictEqual(shown(r), want);
    }
    if (ok) passing.push(i);
  });
  return passing;
}

// settle collects twice around a turn of the event loop: V8 frees the backing stores of dead ArrayBuffers after the
// collection, so measuring right after one gc() let earlier results' buffers vanish inside the next call and read as
// negative growth (easy-template-x 8.1.1 read 0 B/value in bench/results/2026-12-06-7cdcc17).
async function settle() {
  globalThis.gc();
  await new Promise((r) => setImmediate(r));
  globalThis.gc();
}

function heap() {
  const m = process.memoryUsage();
  return m.heapUsed + m.external;
}

async function safe(run) {
  try {
    return await run();
  } catch {
    return null;
  }
}

export async function main({ part, kind, text, setup, prepare }) {
  const mem = process.env.GEARBENCH_MEM === "1";
  globalThis.gc();
  const before = heap();
  await setup();
  if (mem) {
    let { inputs } = load(part, text);
    let calls = inputs.map(prepare);
    const start = Date.now();
    for (let i = 0; i < 100 && Date.now() - start < 30_000; i++) for (const c of calls) await safe(c);
    inputs = calls = null;
    globalThis.gc();
    console.log(`mem ${heap() - before}`);
  }
  const { inputs, wants } = load(part, text);
  const all = inputs.map(prepare);
  const results = [];
  for (const c of all) results.push(await safe(c));
  const ok = passed(kind, results, wants);
  console.log(`cases ${ok.length}/${all.length}`);
  console.error(`passed ${ok.join(",")}`);
  const calls = ok.length ? ok.map((i) => all[i]) : all;
  let allocated = 0;
  for (const c of calls) {
    await settle();
    const h = heap();
    await safe(c);
    allocated += heap() - h;
  }
  const count = Number(process.env.GEARBENCH_COUNT || "5");
  for (let s = 0; s < count; s++) {
    let n = 0;
    const wall0 = process.hrtime.bigint();
    const cpu0 = process.cpuUsage();
    while (process.hrtime.bigint() - wall0 < 1_000_000_000n) {
      for (const c of calls) await safe(c);
      n += calls.length;
    }
    const wall = Number(process.hrtime.bigint() - wall0);
    const cpu = process.cpuUsage(cpu0);
    console.log(`value ${Math.round(wall / n)} ${Math.round(((cpu.user + cpu.system) * 1000) / n)} ${Math.round(allocated / calls.length)}`);
  }
}
