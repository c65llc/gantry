// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// The lint panel on the real core's results: findings by severity, each
// with its rule, file, message and docs link, a finding in a ruling's file
// linking to the ruling, and the history rules (core.rules' history rung)
// named as skipped, as the CLI skips them without --base.

import type { Files, GantryCore, LintResult, Model, RuleInfo } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import { blobPath, kbProject, PNG, PULLED_SHA } from "../../e2e/fixtures/kb-project.ts";
import { MemoryHost } from "../../src/host/memory.ts";
import type { Bridge } from "../../src/host/tauri.ts";
import { TauriHost } from "../../src/host/tauri.ts";
import { app, closeCliRun } from "../../src/store.ts";
import { historyRules, LintPanel } from "../../src/views/LintPanel.tsx";
import { realCore } from "./real-core.ts";

let core: GantryCore;
let rules: RuleInfo[];

beforeAll(async () => {
  core = realCore();
  rules = await core.rules();
});
afterAll(() => core.close());
afterEach(() => render(null, document.body));

/** kb is the fixture as a host reads it: the pulled image as its first 1024 bytes. */
function kb(): Files {
  return { ...kbProject().files, [blobPath(PULLED_SHA)]: new TextDecoder().decode(PNG.slice(0, 1024)) };
}

async function show(files: Files): Promise<{ lint: LintResult; model: Model }> {
  const [lint, model] = await Promise.all([core.lint(files), core.model(files)]);
  render(h(LintPanel, { lint, model, rules }), document.body);
  return { lint, model };
}

function section(name: RegExp): HTMLElement {
  const heading = [...document.querySelectorAll("h2")].find((el) => name.test(el.textContent ?? ""));
  const found = heading?.closest("section");
  if (!found) throw new Error(`no section ${String(name)}`);
  return found;
}

describe("LintPanel", () => {
  it("offers to regenerate old pages where the app writes them, and not in an editor's panel", () => {
    const lint = { diagnostics: [{ rule: "generated-stale", severity: "error", path: "docs/rulings.md", line: 1, message: "old", docs: "https://example.com/" }] } as unknown as LintResult;
    const offered = (host: MemoryHost): boolean => {
      app.host.value = host;
      render(null, document.body);
      render(h(LintPanel, { lint, model: null, rules: null }), document.body);
      return [...document.querySelectorAll("button")].some((button) => button.textContent === "Regenerate pages");
    };
    const before = app.host.value;
    try {
      expect(offered(new MemoryHost({}, { name: "One" }))).toBe(true);
      const panel = new MemoryHost({}, { name: "One" });
      Object.defineProperty(panel, "kind", { value: "vscode" });
      expect(offered(panel)).toBe(false);
    } finally {
      app.host.value = before;
    }
  });

  it("lists the history rules as skipped, by name, with their docs", async () => {
    const history = historyRules(rules).map((r) => r.id);
    // Not vacuous: these are the rules `gantry lint` skips without --base.
    expect(history).toEqual([
      "baseline-grew",
      "defect-id-collision",
      "defect-id-removed",
      "defect-id-suffix-new",
      "ruling-edited-without-amendment",
      "shipped-unseen",
    ]);
    // The CLI's own --base findings are listed with the history rung, but never run, so never skipped.
    expect(rules.filter((r) => r.cli).map((r) => r.id)).toEqual(["base-empty", "base-unavailable"]);
    const { lint } = await show(kb());
    const skippedInTally = lint.tally.filter((t) => t.skipped === "no --base").map((t) => t.rule);
    expect(skippedInTally).toEqual(history);

    const skipped = section(/^Skipped \(needs git\)$/);
    expect([...skipped.querySelectorAll(".finding__rule")].map((el) => el.textContent)).toEqual(history);
    expect(skipped.textContent).toContain("gantry lint --base <ref>");
    const docs = [...skipped.querySelectorAll<HTMLAnchorElement>("a.finding__docs")].map((a) => a.href);
    expect(docs).toEqual(history.map((id) => `https://gantry.uijig.com/rules/${id}/`));
  });

  it("groups the findings by severity, each with rule, file, message and docs link", async () => {
    await show(kb());
    expect(section(/^Errors \(1\)$/).textContent).toContain("evidence-blob-missing");
    const warnings = section(/^Warnings \(3\)$/);
    expect(warnings.querySelectorAll("li.finding")).toHaveLength(3);
    const info = section(/^Info \(1\)$/);
    const row = info.querySelector("li.finding");
    expect(row?.querySelector(".finding__rule")?.textContent).toBe("evidence-not-pulled");
    expect(row?.querySelector(".finding__where")?.textContent).toBe("kb/evidence/manifest.yaml:1");
    expect(row?.querySelector(".finding__message")?.textContent).toContain("f-pointer");
    const docs = row?.querySelector<HTMLAnchorElement>("a.finding__docs");
    expect(docs?.href).toBe("https://gantry.uijig.com/rules/evidence-not-pulled/");
    expect(docs?.target).toBe("_blank");
    expect(docs?.rel).toBe("noopener noreferrer");
  });

  it("links a finding in a ruling's file to the ruling", async () => {
    const files = kb();
    files["kb/rulings/tabs.md"] = `${files["kb/rulings/tabs.md"] ?? ""}\n\n\n`; // not in canonical form
    await show(files);
    const link = section(/^Errors/).querySelector<HTMLAnchorElement>("a.finding__row");
    expect(link?.textContent).toContain("not-formatted");
    expect(link?.getAttribute("href")).toBe("#/ruling/tabs");
  });

  it("says when the project lints clean, and still names the skipped rules", async () => {
    const lint: LintResult = { diagnostics: [], tally: [], errors: 0, warnings: 0, infos: 0, passed: true };
    render(h(LintPanel, { lint, model: null, rules }), document.body);
    expect(document.body.textContent).toContain("No findings from the checks that ran.");
    expect(section(/^Skipped/).querySelectorAll("li")).toHaveLength(6);
  });

  it("offers to run the skipped rules against main in the desktop app, which asks first", async () => {
    const asked: unknown[] = [];
    const bridge: Bridge = {
      invoke: (cmd, args) => {
        if (cmd === "cli_run") asked.push(args);
        return Promise.resolve(null);
      },
      listen: () => Promise.resolve(() => {}),
    };
    app.host.value = new TauriHost(bridge, { rootId: 0, name: "proj" }, { core: {} as never });
    try {
      const lint: LintResult = { diagnostics: [], tally: [], errors: 0, warnings: 0, infos: 0, passed: true };
      render(h(LintPanel, { lint, model: null, rules }), document.body);
      const skipped = section(/^Skipped/);
      expect(skipped.textContent).not.toContain("Copy gantry lint");
      const run = [...skipped.querySelectorAll("button")].find((b) => b.textContent === "Lint Against main…");
      run?.click();
      await Promise.resolve();
      expect(asked).toEqual([{ rootId: 0, action: "lint-base" }]);
    } finally {
      closeCliRun();
      app.host.value = null;
    }
  });

  it("says it is linting before the first result", () => {
    render(h(LintPanel, { lint: null, model: null, rules: null }), document.body);
    expect(document.body.textContent).toContain("Linting…");
  });
});
