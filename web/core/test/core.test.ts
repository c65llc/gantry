// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The real gantry.wasm, run in a worker thread through the same client
// the browser uses, against the CLI built from the same source. Needs
// `make build wasm` (web/core/dist/ and bin/gantry).

import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { brotliCompressSync } from "node:zlib";
import type { Worker } from "node:worker_threads";

import { afterAll, beforeAll, describe, expect, it } from "vitest";

import { createClient, GantryCrashError, GantryError } from "../src/client.ts";
import type { GantryCore } from "../src/client.ts";
import { selectFiles } from "../src/select.ts";
import type { Diagnostic, Files, RuleInfo, TallyRow } from "../src/types.ts";
import {
  AMENDMENT,
  ASSERTION,
  CELL,
  CLASS_OWES,
  DEFECT,
  DIAGNOSTIC,
  CAPTURE,
  EDIT,
  FIX,
  FRAME,
  FIGMA_PROVENANCE,
  GENERATE,
  keysMatch,
  LINT,
  MODEL,
  MODEL_CONFIG,
  EXEMPTION,
  EXTENDS,
  OWE,
  PASS,
  PRIMER,
  PRIMER_LINE,
  PRIMER_REF,
  REF,
  REPLACEMENT,
  REPLACES,
  RULE_INFO,
  RULING,
  SCOPE,
  TALLY_ROW,
  TEST_SYMBOL,
} from "./keys.ts";
import { dist, nodeTransport } from "./node-transport.ts";

const repo = fileURLToPath(new URL("../../../", import.meta.url));
const cli = join(repo, "bin", process.platform === "win32" ? "gantry.exe" : "gantry");
const wasm = fileURLToPath(new URL("gantry.wasm", dist));
const examples = join(repo, "examples");

beforeAll(() => {
  for (const [path, how] of [
    [wasm, "make wasm"],
    [cli, "make build"],
  ] as const) {
    if (!existsSync(path)) throw new Error(`${path} is missing: run ${how} first`);
  }
});

/** at is xs[i], failing the test when there is none. */
function at<T>(xs: T[], i: number): T {
  const x = xs[i];
  if (x === undefined) throw new Error(`no element ${i} of ${xs.length}`);
  return x;
}

/** readAll loads every file under dir as Files, keyed by slash path. */
function readAll(dir: string): Files {
  const out: Files = {};
  for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (entry.isFile()) {
      const abs = join(entry.parentPath, entry.name);
      out[relative(dir, abs).split(sep).join("/")] = readFileSync(abs, "utf8");
    }
  }
  return out;
}

/**
 * scoped reads dir as a host does, in the two steps docs/reference/core.md
 * gives: it lists every file with only gantry.yaml, starboard.yaml and airframe.yaml
 * read and asks scope; when <content>/evidence/manifest.yaml is listed it reads
 * that into the listing and asks again. It reads read in full and only the
 * first 1024 bytes of each of heads.
 */
async function scoped(core: GantryCore, dir: string): Promise<Files> {
  const all = readAll(dir);
  const listing: Files = {};
  for (const name of Object.keys(all)) listing[name] = "";
  for (const name of ["gantry.yaml", "starboard.yaml", "airframe.yaml"]) {
    const data = all[name];
    if (data !== undefined) listing[name] = data;
  }
  let scope = await core.scope(listing);
  const manifest = `${scope.content}/evidence/manifest.yaml`;
  if (manifest in listing) {
    listing[manifest] = all[manifest] ?? "";
    scope = await core.scope(listing);
  }
  const out: Files = {};
  for (const name of scope.read) out[name] = all[name] ?? "";
  for (const name of scope.heads) out[name] = (all[name] ?? "").slice(0, 1024);
  return out;
}

interface CLIReport {
  version: number;
  errors: Diagnostic[];
  warnings: Diagnostic[];
  infos: Diagnostic[];
  tally: TallyRow[];
}

/** lintCLI runs `gantry lint --json` on dir, as a user would. */
function lintCLI(dir: string, strict: boolean): { report: CLIReport; passed: boolean } {
  const args = ["--dir", dir, "lint", "--json", ...(strict ? ["--strict"] : [])];
  try {
    return { report: JSON.parse(execFileSync(cli, args, { encoding: "utf8" })) as CLIReport, passed: true };
  } catch (err) {
    const { status, stdout } = err as { status: number; stdout: string };
    if (status !== 1) throw err;
    return { report: JSON.parse(stdout) as CLIReport, passed: false };
  }
}

/**
 * broken is examples/reference-slice without one of its rulings, so lint
 * has findings to compare: the defect, pass and primer citing it no
 * longer resolve.
 */
function broken(): string {
  const dir = mkdtempSync(join(tmpdir(), "gantry-core-"));
  cpSync(join(examples, "reference-slice"), dir, { recursive: true });
  rmSync(join(dir, "docs", "design", "rulings", "mobile-tab-bar.md"));
  return dir;
}

const brokenDir = broken();
afterAll(() => rmSync(brokenDir, { recursive: true, force: true }));

const projects: [string, string][] = [
  ["examples/minimal", join(examples, "minimal")],
  ["examples/reference-slice", join(examples, "reference-slice")],
  ["reference-slice without a ruling", brokenDir],
];

describe("gantry.wasm", () => {
  let core: GantryCore;

  beforeAll(() => {
    core = createClient(nodeTransport());
  });
  afterAll(() => core.close());

  for (const [name, dir] of projects) {
    for (const strict of [false, true]) {
      it(`lint matches the CLI: ${name} (strict: ${strict})`, async () => {
        const { report, passed } = lintCLI(dir, strict);
        const res = await core.lint(await scoped(core, dir), { strict });
        expect(report.tally.length).toBeGreaterThan(0); // the comparison is not vacuous
        expect(res.diagnostics.filter((d) => d.severity === "error")).toEqual(report.errors);
        expect(res.diagnostics.filter((d) => d.severity === "warn")).toEqual(report.warnings);
        expect(res.diagnostics.filter((d) => d.severity === "info")).toEqual(report.infos);
        expect(res.diagnostics).toHaveLength(report.errors.length + report.warnings.length + report.infos.length);
        expect(res.tally).toEqual(report.tally);
        expect([res.errors, res.warnings, res.infos]).toEqual([
          report.errors.length,
          report.warnings.length,
          report.infos.length,
        ]);
        expect(res.passed).toBe(passed);
      });
    }
  }

  it("lint finds what the CLI finds in a broken project (the comparison is not vacuous)", async () => {
    const res = await core.lint(await scoped(core, brokenDir));
    expect(res.errors).toBeGreaterThan(0);
    expect(res.passed).toBe(false);
  });

  it("generate is empty for a current example", async () => {
    for (const ex of ["minimal", "reference-slice"]) {
      expect(await core.generate(await scoped(core, join(examples, ex)))).toEqual({ write: {}, remove: [] });
    }
  });

  it("init writes what gantry init writes, through the real worker", async () => {
    for (const profile of ["minimal", "reference"]) {
      const dir = mkdtempSync(join(tmpdir(), "gantry-init-"));
      try {
        execFileSync(cli, ["--dir", dir, "init", "--profile", profile]);
        const files = await core.init(profile);
        expect(files).toEqual(readAll(dir));
        expect((await core.lint(files, { strict: true })).diagnostics.filter((d) => d.severity !== "info")).toEqual([]);
      } finally {
        rmSync(dir, { recursive: true, force: true });
      }
    }
    expect(await core.init()).toEqual(await core.init("minimal"));
    await expect(core.init("nope")).rejects.toThrow(/unknown profile/);
  });

  it("format is empty for a formatted example", async () => {
    expect(await core.format(await scoped(core, join(examples, "reference-slice")))).toEqual({});
  });

  it("rules matches the CLI", async () => {
    const { rules } = JSON.parse(execFileSync(cli, ["rules", "--json"], { encoding: "utf8" })) as {
      rules: (RuleInfo & { skip?: string })[];
    };
    // skip, why the CLI does not run a rule yet, is the CLI's alone, as in
    // Go's TestRulesMatchesCLI.
    const want = rules.map((r) => {
      const { skip, ...rest } = r;
      void skip;
      return rest;
    });
    const got = await core.rules();
    expect(got.length).toBeGreaterThan(0);
    expect(got).toEqual(want);
  });

  it("query matches the CLI", async () => {
    const dir = join(examples, "reference-slice");
    const want = JSON.parse(execFileSync(cli, ["--dir", dir, "query", "--json", "rulings"], { encoding: "utf8" })) as unknown[];
    const got = await core.query(await scoped(core, dir), "rulings");
    expect(got.length).toBeGreaterThan(0);
    expect(got).toEqual(want);
  });

  it("refs gives UTF-16 offsets a JavaScript string slices with", async () => {
    const text = "🚀 é see @ruling:tabs#top and D-42, not `@pass:037`.";
    const got = await core.refs(text, "D-", true);
    expect(got).toEqual([
      { kind: "ruling", id: "tabs", state: "", fragment: "top", offset: 9, length: 16 },
      { kind: "defect", id: "D-42", state: "", fragment: "", offset: 30, length: 4 },
    ]);
    expect(got.map((r) => text.slice(r.offset, r.offset + r.length))).toEqual(["@ruling:tabs#top", "D-42"]);
    // A source file's backticks are not Markdown.
    expect((await core.refs(text, "D-", false)).map((r) => r.id)).toEqual(["tabs", "D-42", "037"]);
    expect(await core.refs("nothing", "", false)).toEqual([]);
  });

  it("refs counts a CRLF file's \\r as the editor does, and masks its fences", async () => {
    const text = "see D-1\r\n```\r\n@ruling:hidden\r\n```\r\n@pass:037 ok\r\n";
    const got = await core.refs(text, "D-", true);
    expect(got.map((r) => text.slice(r.offset, r.offset + r.length))).toEqual(["D-1", "@pass:037"]);
    expect((await core.refs(text, "D-", false)).map((r) => r.id)).toEqual(["D-1", "hidden", "037"]);
  });

  it("symbols gives each test of the example projects, scoped as lint names it, on its line", async () => {
    const swift = "reference-slice/tests/ios/TabBarIOSTests.swift";
    const text = readFileSync(join(examples, swift), "utf8");
    const got = await core.symbols(swift, text, "ios");
    expect(got.length).toBeGreaterThan(0);
    const lines = text.split("\n");
    for (const s of got) expect(lines[s.line]).toContain(s.name.split(".").at(-1));
    // The ruling's assertion names one of them.
    expect(got.map((s) => s.name)).toContain("TabBarIOSTests.testFiveDestinationsInOrder");
    const ts = "minimal/tests/web/tabs.test.ts";
    expect(await core.symbols(ts, readFileSync(join(examples, ts), "utf8"), "web")).toEqual([
      { name: "tabs › shows the selected tab", bare: "shows the selected tab", line: 4 },
    ]);
    expect(await core.symbols(swift, text, "")).toEqual([]);
    expect(await core.symbols("README.md", text, "ios")).toEqual([]);
  });

  it("refs and symbols keys match src/types.ts (Go to TypeScript drift)", async () => {
    const none = { unknown: [], missing: [] };
    const refs = await core.refs("@ruling:a#b and D-1", "D-", true);
    expect(refs).toHaveLength(2); // not vacuous
    for (const r of refs) expect(keysMatch(r, REF)).toEqual(none);
    const syms = await core.symbols("a.test.ts", "describe('s', () => { it('x', f) })", "web");
    expect(syms).toHaveLength(1); // not vacuous
    for (const s of syms) expect(keysMatch(s, TEST_SYMBOL)).toEqual(none);
  });

  it("reads a base from its vendored copy, and its keys match src/types.ts (Go to TypeScript drift)", async () => {
    const none = { unknown: [], missing: [] };
    const pin = "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6";
    const base: Files = {
      "gantry.yaml": "version: 1\nplatforms: {web: {}, ios: {}}\n",
      "docs/design/rulings/no-accent.md": "---\nid: no-accent\nnoun: No accent\nstatus: proposed\n---\n",
    };
    // project.BaseDigest: the SHA-256 of a sha256sum listing of the files.
    const sha = (text: string) => createHash("sha256").update(text).digest("hex");
    const listing = Object.keys(base)
      .sort()
      .map((name) => `${sha(base[name] ?? "")}  ${name}\n`)
      .join("");
    const lock = { version: 1, extends: { name: "suite", repo: "https://example.com/suite.git", commit: pin, digest: `sha256:${sha(listing)}` } };
    const files: Files = {
      "gantry.yaml":
        `version: 1\nextends:\n  name: suite\n  repo: https://example.com/suite.git\n  commit: ${pin}\n` +
        "  exempt:\n    - {ruling: no-accent, platforms: [ios], reason: The system draws it.}\nplatforms: {web: {}, ios: {}}\n",
      "docs/design/rulings/own.md": "---\nid: own\nnoun: Own\nstatus: proposed\n---\n",
      "gantry.lock.json": `${JSON.stringify(lock, null, 2)}\n`,
    };
    for (const [name, text] of Object.entries(base)) files[`.gantry/base/suite/${name}`] = text;
    const scope = await core.scope(Object.fromEntries(Object.keys(files).map((n) => [n, n === "gantry.yaml" ? (files[n] ?? "") : ""])));
    expect(scope.read).toEqual(expect.arrayContaining([".gantry/base/suite/gantry.yaml", ".gantry/base/suite/docs/design/rulings/no-accent.md", "gantry.lock.json"]));
    const model = await core.model(files);
    expect(model.loadErrors).toBe(0);
    expect(keysMatch(model.config, MODEL_CONFIG)).toEqual(none);
    expect(model.config.extends).toBeDefined();
    expect(keysMatch(model.config.extends ?? {}, EXTENDS)).toEqual(none);
    const r = model.rulings.find((x) => x.id === "no-accent");
    expect(r).toBeDefined();
    expect(keysMatch(r ?? {}, RULING)).toEqual(none);
    expect(r?.base).toBe("suite");
    expect(r?.source).toBe(".gantry/base/suite/docs/design/rulings/no-accent.md");
    expect(r?.exempt).toEqual({ platforms: ["ios"], reason: "The system draws it." });
    expect(keysMatch(r?.exempt ?? {}, EXEMPTION)).toEqual(none);
    const lint = await core.lint(files);
    expect(lint.diagnostics.filter((d) => d.rule.startsWith("extends-"))).toEqual([]);
  });

  it("model keys match: results carry exactly the fields src/types.ts declares (Go to TypeScript drift)", async () => {
    const none = { unknown: [], missing: [] };
    const files = await scoped(core, join(examples, "reference-slice"));
    const model = await core.model(files);
    expect(keysMatch(model, MODEL)).toEqual(none);
    expect(keysMatch(model.config, MODEL_CONFIG)).toEqual(none);
    expect(Object.keys(model.config.classOwes).sort()).toEqual([...model.config.classes].sort()); // not vacuous
    for (const o of Object.values(model.config.classOwes)) expect(keysMatch(o, CLASS_OWES)).toEqual(none);
    expect(model.config.testGlobs).toEqual({
      web: [],
      macos: ["tests/macos/**/*.swift"],
      ios: ["tests/ios/**/*.swift"],
      android: [],
      windows: [],
    });
    expect(model.config.classOwes["unseen"]).toEqual({ anyOf: ["gate", "assertion"], allOf: [], assertionKinds: ["ui-test"] });
    expect(model.rulings.length).toBeGreaterThan(0); // not vacuous
    for (const r of model.rulings) {
      expect(keysMatch(r, RULING)).toEqual(none);
      for (const a of r.assertions) expect(keysMatch(a, ASSERTION)).toEqual(none);
      for (const c of Object.values(r.cells)) expect(keysMatch(c, CELL)).toEqual(none);
      for (const a of r.amendments) {
        expect(keysMatch(a, AMENDMENT)).toEqual(none);
        expect(keysMatch(a.replaces, REPLACES)).toEqual(none);
        for (const as of a.assertions) expect(keysMatch(as, ASSERTION)).toEqual(none);
      }
    }
    // not vacuous: the example has each nested type at least once
    expect(model.rulings.flatMap((r) => r.assertions).length).toBeGreaterThan(0);
    expect(model.rulings.flatMap((r) => Object.values(r.cells)).length).toBeGreaterThan(0);
    expect(model.rulings.flatMap((r) => r.amendments).length).toBeGreaterThan(0);
    expect(model.defects.length).toBeGreaterThan(0);
    const owes = model.defects.flatMap((d) => d.owes);
    for (const d of model.defects) expect(keysMatch(d, DEFECT)).toEqual(none);
    for (const o of owes) {
      expect(keysMatch(o, OWE)).toEqual(none);
      if (o.assertion) expect(keysMatch(o.assertion, ASSERTION)).toEqual(none);
      if (o.primer) expect(keysMatch(o.primer, PRIMER_REF)).toEqual(none);
    }
    expect(owes.some((o) => o.assertion)).toBe(true);
    expect(owes.some((o) => o.primer)).toBe(true);
    expect(model.passes.length).toBeGreaterThan(0);
    for (const p of model.passes) expect(keysMatch(p, PASS)).toEqual(none);
    expect(model.primers.length).toBeGreaterThan(0);
    for (const p of model.primers) {
      expect(keysMatch(p, PRIMER)).toEqual(none);
      for (const l of p.lines) expect(keysMatch(l, PRIMER_LINE)).toEqual(none);
    }

    // citedBy keys are cited rulings, defects and passes; its values are
    // any record kind.
    const cited = Object.entries(model.citedBy);
    expect(cited.length).toBeGreaterThan(0);
    for (const [ref, citers] of cited) {
      expect(ref).toMatch(/^(ruling|defect|pass):./);
      for (const c of citers ?? []) expect(c).toMatch(/^(ruling|defect|pass|primer|frame):./);
    }

    const lint = await core.lint(files);
    expect(keysMatch(lint, LINT)).toEqual(none);
    for (const row of lint.tally) expect(keysMatch(row, TALLY_ROW)).toEqual(none);
    const findings = (await core.lint(await scoped(core, brokenDir))).diagnostics;
    expect(findings.length).toBeGreaterThan(0); // not vacuous
    for (const d of findings) expect(keysMatch(d, DIAGNOSTIC)).toEqual(none);

    // A Fix with a Replacement: defect-id-collision, against a base whose
    // D-0001 has another title and an empty merge-base (the parallel-branch
    // race; with no ancestor the base is the fork point and a retitle is an
    // edit).
    const head = readAll(join(examples, "minimal"));
    const defect = "docs/design/defects/D-0001.md";
    const base = { ...head, [defect]: (head[defect] ?? "").replace(/^title: .*$/m, "title: Another branch's defect") };
    expect(base[defect]).not.toEqual(head[defect]); // the title changed
    const fixed = [...findings, ...(await core.lint(head, { base, ancestor: {} })).diagnostics].filter((d) => d.fix);
    expect(fixed.some((d) => d.fix?.replace)).toBe(true); // not vacuous
    for (const d of fixed) {
      expect(keysMatch(d, DIAGNOSTIC)).toEqual(none);
      if (d.fix) expect(keysMatch(d.fix, FIX)).toEqual(none);
      if (d.fix?.replace) expect(keysMatch(d.fix.replace, REPLACEMENT)).toEqual(none);
    }

    expect(keysMatch(await core.scope(files), SCOPE)).toEqual(none);
    expect(keysMatch(await core.generate(files), GENERATE)).toEqual(none);
    for (const r of await core.rules()) expect(keysMatch(r, RULE_INFO)).toEqual(none);
  });

  it("retains a Figma comment source identity in the shared worker report", async () => {
    const files = readAll(join(examples, "reference-slice"));
    const path = "docs/design/defects/D-042.md";
    const source = files[path];
    if (!source) throw new Error("defect fixture is missing");
    const model = await core.model({ ...files, [path]: source.replace("\n---\n", "\nsource: figma-comment:12345\n---\n") });
    expect(model.loadErrors).toBe(0);
    const defect = model.defects[0];
    if (!defect) throw new Error("defect is missing");
    expect(defect.source).toBe("figma-comment:12345");
    expect(keysMatch(defect, DEFECT)).toEqual({ unknown: [], missing: [] });
  });

  it("evidence frames match keys: each frame carries its state", async () => {
    const none = { unknown: [], missing: [] };
    const oid = "a".repeat(64);
    const manifest = "docs/design/evidence/manifest.yaml";
    const files: Files = {
      ...readAll(join(examples, "minimal")),
      [manifest]: `frames:\n  - {id: f-missing, sha256: ${"b".repeat(64)}, bytes: 3, mime: image/png}\n  - {id: f-pointer, sha256: ${oid}, bytes: 99, mime: image/png}\n`,
      [`docs/design/evidence/blobs/aa/${oid}.png`]: `version https://git-lfs.github.com/spec/v1\noid sha256:${oid}\nsize 99\n`,
    };
    const { heads } = await core.scope(files);
    expect(heads).toEqual([`docs/design/evidence/blobs/aa/${oid}.png`]);
    const model = await core.model(files);
    expect(model.frames.map((f) => [f.id, f.state])).toEqual([
      ["f-missing", "missing"],
      ["f-pointer", "pointer"],
    ]);
    for (const f of model.frames) expect(keysMatch(f, FRAME)).toEqual(none);
  });

  it("exposes pinned Figma provenance through the shared worker without capture-only fields", async () => {
    const fixture = { ...readAll(join(examples, "minimal")), "docs/design/evidence/manifest.yaml": `frames:\n  - {id: designed, sha256: "${"a".repeat(64)}", bytes: 1, mime: image/png, source: figma, figma: {file: ExampleKey, node: "1:2", version: "123", scale: 2}}\n` };
    const model = await core.model(fixture);
    expect(model.loadErrors).toBe(0);
    const frame = model.frames[0];
    if (!frame?.figma) throw new Error("Figma frame provenance is missing");
    expect(keysMatch(frame, FRAME)).toEqual({ unknown: [], missing: [] });
    expect(keysMatch(frame.figma, FIGMA_PROVENANCE)).toEqual({ unknown: [], missing: [] });
    expect(frame.source).toBe("figma");
    expect(frame.figma).toEqual({ file: "ExampleKey", node: "1:2", version: "123", scale: 2 });
    expect(frame.platform).toBe("");
    expect(frame.device).toBe("");
  });

  it("evidence matches the CLI when the content directory is not docs/design (two-step scope)", async () => {
    const dir = mkdtempSync(join(tmpdir(), "gantry-kb-"));
    try {
      const oid = "c".repeat(64);
      const blob = `kb/evidence/blobs/cc/${oid}.png`;
      const tree: Files = {
        "gantry.yaml": "version: 1\ncontent: kb\nplatforms:\n  web: {}\n",
        ".gitattributes": "kb/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n",
        "kb/evidence/manifest.yaml": `frames:\n  - {id: f-gone, sha256: "${"d".repeat(64)}", bytes: 3, mime: image/png}\n  - {id: f-pointer, sha256: "${oid}", bytes: 99, mime: image/png}\n`,
        [blob]: `version https://git-lfs.github.com/spec/v1\noid sha256:${oid}\nsize 99\n`,
      };
      for (const [name, data] of Object.entries(tree)) {
        mkdirSync(join(dir, ...name.split("/").slice(0, -1)), { recursive: true });
        writeFileSync(join(dir, ...name.split("/")), data);
      }
      const { report } = lintCLI(dir, false);
      const files = await scoped(core, dir);
      expect(Object.keys(files)).toContain(blob); // the second scope named it
      const res = await core.lint(files);
      // The evidence findings, in one order on both sides.
      const evidence = (ds: Diagnostic[]) =>
        ds
          .filter((d) => d.rule.startsWith("evidence-"))
          .map((d) => JSON.stringify(d))
          .sort()
          .map((d) => JSON.parse(d) as Diagnostic);
      const want = evidence([...report.errors, ...report.warnings, ...report.infos]);
      expect(want.map((d) => d.rule).sort()).toEqual([
        "evidence-blob-missing",
        "evidence-not-pulled",
        "evidence-unreferenced",
        "evidence-unreferenced",
      ]); // not vacuous
      expect(evidence(res.diagnostics)).toEqual(want);
      expect(res.tally.filter((r) => r.rung === "evidence")).toEqual(report.tally.filter((r) => r.rung === "evidence"));
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("edit then lint: a new defect, closed in the same batch, is one closed file", async () => {
    const files = readAll(join(examples, "minimal"));
    delete files["docs/design/defects/D-0001.md"]; // so new IDs start at 1
    const edit = await core.edit(files, [
      { op: "new-defect", title: "Bar clips", class: "unseen", severity: "polish", platforms: ["ios"], rulings: ["safe-area"] },
      { op: "close", defect: "D-0001", owes: ["assertion:ui-test:ios:T.a"] },
    ]);
    expect(keysMatch(edit, EDIT)).toEqual({ unknown: [], missing: [] });
    expect(edit.created).toEqual(["D-0001"]);
    expect(Object.keys(edit.files)).toEqual(["docs/design/defects/D-0001.md"]);
    expect(edit.files["docs/design/defects/D-0001.md"]).toContain("status: closed");

    // Edit's diagnostics are the lint of its result, in the changed files.
    const next = { ...files, ...edit.files };
    const lint = await core.lint(next);
    expect(lint.diagnostics.filter((d) => d.file in edit.files)).toEqual(edit.diagnostics);
    const model = await core.model(next);
    expect(model.defects.find((d) => d.id === "D-0001")?.status).toBe("closed");
  });

  it("capture records a PNG and a PDF as the CLI does, and what it returns lints clean", async () => {
    const files = readAll(join(examples, "minimal"));
    const png = Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg==",
      "base64",
    );
    const pdf = Buffer.from("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n");
    const options = { platform: "web", appearance: "dark", pass: "", device: "", app: "", label: "", note: "n" };
    const res = await core.capture(
      files,
      [
        { name: "shots/Home.png", data: png.toString("base64") },
        { name: "spec.pdf", data: pdf.toString("base64") },
      ],
      options,
      { commit: "0123456789abcdef0123456789abcdef01234567", dirty: false },
    );
    expect(keysMatch(res, CAPTURE)).toEqual({ unknown: [], missing: [] });
    expect(res.frames.map((f) => [f.id, f.mime, f.state])).toEqual([
      ["web-dark-home", "image/png", "pulled"],
      ["web-dark-spec", "application/pdf", "pulled"],
    ]);
    for (const f of res.frames) expect(keysMatch(f, FRAME)).toEqual({ unknown: [], missing: [] });
    expect(Object.keys(res.files)).toEqual(["docs/design/evidence/manifest.yaml"]);
    const blobs = Object.values(res.blobs).map((b) => Buffer.from(b, "base64"));
    expect(blobs.map((b) => b.length).sort()).toEqual([png.length, pdf.length].sort());
    expect(blobs.some((b) => b.equals(png))).toBe(true);

    // The host writes what came back; the model sees the frames, pulled.
    const blobsAsFiles = Object.fromEntries(Object.entries(res.blobs).map(([k, v]) => [k, Buffer.from(v, "base64").toString("latin1")]));
    const next = { ...files, ...res.files, ...blobsAsFiles };
    const model = await core.model(next);
    expect(model.frames.map((f) => [f.id, f.state])).toEqual([
      ["web-dark-home", "pulled"],
      ["web-dark-spec", "pulled"],
    ]);

    // A refusal is a GantryError with the CLI's finding text.
    await expect(core.capture(files, [{ name: "a.png", data: png.toString("base64") }], { ...options, platform: "beos" }, { commit: "", dirty: false })).rejects.toThrow(
      "capture: no platform beos in gantry.yaml",
    );
  });

  it("fidelity asks for the comps and captures, then scores them", async () => {
    const files = readAll(join(examples, "reference-slice"));
    const first = await core.fidelity(files, null);
    // The reference slice has no Starboard screens: nothing to read, and
    // the report says there are no comps.
    expect(first).toEqual({ pass: "037", sides: [], unpaired: [] });
    const res = await core.fidelity(files, {}, { pass: "037" });
    expect(res.report?.gate).toBe("fidelity");
    expect(res.report?.findings.map((f) => f.rule)).toEqual(["comps"]);
    await expect(core.fidelity(files, null, { pass: "999" })).rejects.toThrow("unknown pass");
  });

  it("errors are GantryError, and the worker carries on", async () => {
    const p = core.lint({ "/abs": "x" });
    await expect(p).rejects.toBeInstanceOf(GantryError);
    await expect(p).rejects.toThrow("project-relative");
    await expect(core.lint({ "README.md": "x" })).rejects.toThrow("gantry.yaml");
    expect((await core.lint(await scoped(core, join(examples, "minimal")))).passed).toBe(true);
  });
});

describe("a crashed worker", () => {
  it("rejects what was in flight and is restarted for the next call", async () => {
    const workers: Worker[] = [];
    const core = createClient(nodeTransport((w) => workers.push(w)));
    try {
      const files = readAll(join(examples, "minimal"));
      expect((await core.model(files)).rulings.length).toBeGreaterThan(0);
      const inFlight = core.lint(files);
      await at(workers, 0).terminate();
      await expect(inFlight).rejects.toBeInstanceOf(GantryCrashError);
      expect((await core.model(files)).rulings.length).toBeGreaterThan(0);
      expect(workers).toHaveLength(2);
    } finally {
      core.close();
    }
  });
});

describe("size budget", () => {
  // Go's js/wasm output for the core is about 10.94 MB raw since it carries
  // the MCP tools for the Agent panel, the fidelity scorer's image decoders
  // and the motion rules (trace and easing parsing, screen states, on:
  // interactions) and the reference cards (what each reference reads as in
  // Airframe or Starboard), so the raw limit is 11 MB; brotli, the size
  // users download (about 2.17 MB), is the gate that matters.
  it("gantry.wasm is at most 11 MB raw and 2.2 MB with brotli", () => {
    const bytes = readFileSync(wasm);
    expect(bytes.length).toBeLessThanOrEqual(11_000_000);
    expect(brotliCompressSync(bytes).length).toBeLessThanOrEqual(2_200_000);
  }, 120_000);
});

it("reads ignore files before selecting sources for an implicit retired-path scan", async () => {
  const core = createClient(nodeTransport());
  try {
    const sources: Files = {
      "gantry.yaml": "version: 1\nplatforms: {web: {}}\nlint:\n  retiredPaths: {old.md: new.md}\n",
      ".gitignore": "cache/\n.gitignore\n",
      "docs/design/rulings/tabs.md": "---\nid: tabs\nnoun: Tabs\nstatus: proposed\n---\n",
      "src/main.go": "// See old.md",
      "cache/copy.go": "// See old.md",
      "pkg/dist/copy.go": "// See old.md",
    };
    const reads: string[] = [];
    const selected = await selectFiles({
      list: async () => Object.keys(sources),
      read: async (path) => {
        reads.push(path);
        return sources[path] ?? "";
      },
      readHead: async () => { throw new Error("no evidence expected"); },
    }, (files) => core.scope(files));
    expect(reads).not.toContain("cache/copy.go");
    expect(reads).not.toContain("pkg/dist/copy.go");
    expect(reads.filter((path) => path === ".gitignore")).toHaveLength(1);
    const lint = await core.lint(selected.files);
    expect(lint.diagnostics.filter((d) => d.rule === "retired-path-cited").map((d) => d.file)).toEqual(["src/main.go"]);
  } finally {
    core.close();
  }
});
