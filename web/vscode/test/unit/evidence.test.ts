// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The parts of Add evidence and the edit commands that need no editor:
// the CLI's arguments, the root checks (symbolic links resolved), the
// refusal in an untrusted workspace, and the preview's findings in words.

import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import * as vscode from "vscode";
import { afterAll, afterEach, describe, expect, it } from "vitest";

import type { Diagnostic } from "@c65llc/gantry-core";

import { describe as describeFindings } from "../../src/commands.ts";
import type { Diagnostics } from "../../src/diagnostics.ts";
import { Evidence, evidenceArgs, insideRoot, resolvesInside } from "../../src/evidence.ts";
import type { Projects } from "../../src/projects.ts";
import type { Ui } from "../../src/ui.ts";

describe("evidenceArgs", () => {
  it("is evidence add, the file, then the platform and appearance, and the pass when there is one", () => {
    expect(evidenceArgs("shots/a.png", { platform: "ios", appearance: "light", pass: "" })).toEqual([
      "evidence", "add", "shots/a.png", "--platform", "ios", "--appearance", "light",
    ]);
    expect(evidenceArgs("a b.png", { platform: "web", appearance: "dark", pass: "037" })).toEqual([
      "evidence", "add", "a b.png", "--platform", "web", "--appearance", "dark", "--pass", "037",
    ]);
  });

  it("writes a file named like a flag as ./name, so the CLI reads it as a file", () => {
    expect(evidenceArgs("--help.png", { platform: "ios", appearance: "light", pass: "" })[2]).toBe("./--help.png");
  });

  it("keeps shell specials as they are: there is no shell to read them", () => {
    expect(evidenceArgs("$(rm -rf x);`y`.png", { platform: "ios", appearance: "light", pass: "" })[2]).toBe("$(rm -rf x);`y`.png");
  });
});

describe("insideRoot", () => {
  it("takes a path under the root and refuses one that leaves it or names nothing", () => {
    expect(insideRoot("shots/a.png")).toBe(true);
    expect(insideRoot("a.png")).toBe(true);
    for (const bad of ["", "../a.png", "shots/../../a.png", "./a.png", "shots//a.png", "shots/"]) expect(insideRoot(bad), bad).toBe(false);
  });
});

describe("describe", () => {
  it("says lint finds nothing, or lists each finding with its file and line", () => {
    expect(describeFindings([])).toBe("Lint finds nothing in the changed files.");
    const d: Diagnostic = { severity: "warn", rule: "defect-frame-missing", message: "no blob", file: "docs/D-1.md", path: "", docs: "", line: 3 };
    expect(describeFindings([d, { ...d, line: 0 }])).toBe(
      "Lint in the changed files:\nwarn defect-frame-missing: no blob (docs/D-1.md:3)\nwarn defect-frame-missing: no blob (docs/D-1.md)",
    );
  });
});

describe("resolvesInside", () => {
  const base = mkdtempSync(join(tmpdir(), "gantry-inside-"));
  const root = join(base, "project");
  const outside = join(base, "outside");
  mkdirSync(join(root, "shots"), { recursive: true });
  mkdirSync(outside, { recursive: true });
  writeFileSync(join(root, "shots", "a.png"), "");
  writeFileSync(join(outside, "b.png"), "");
  writeFileSync(join(base, "project-other.png"), "");
  afterAll(() => rmSync(base, { recursive: true, force: true }));

  it("takes a file under the root", async () => {
    expect(await resolvesInside(join(root, "shots", "a.png"), root)).toBe(true);
  });

  it("refuses a file that is not there, one outside, and one whose path only starts like the root's", async () => {
    expect(await resolvesInside(join(root, "nope.png"), root)).toBe(false);
    expect(await resolvesInside(join(outside, "b.png"), root)).toBe(false);
    expect(await resolvesInside(join(base, "project-other.png"), root)).toBe(false);
    expect(await resolvesInside(root, root)).toBe(false);
  });

  it.skipIf(process.platform === "win32")("refuses a file reached through a symlinked folder that leads outside", async () => {
    symlinkSync(outside, join(root, "linked"), "dir");
    expect(await resolvesInside(join(root, "linked", "b.png"), root)).toBe(false);
  });

  it.skipIf(process.platform === "win32")("takes a file under a root reached through a symlink", async () => {
    const alias = join(base, "alias");
    symlinkSync(root, alias, "dir");
    expect(await resolvesInside(join(alias, "shots", "a.png"), alias)).toBe(true);
    expect(await resolvesInside(join(root, "shots", "a.png"), alias)).toBe(true);
  });
});

describe("Add evidence in a workspace that is not trusted", () => {
  afterEach(() => {
    (vscode.workspace as { isTrusted: boolean }).isTrusted = true;
  });

  it("refuses, asking nothing and running nothing", async () => {
    (vscode.workspace as { isTrusted: boolean }).isTrusted = false;
    const errors: string[] = [];
    const asked: string[] = [];
    const ran: unknown[] = [];
    const ui = new Proxy({} as Ui, {
      get: (_t, prop) =>
        prop === "error"
          ? async (m: string) => void errors.push(m)
          : async () => {
              asked.push(String(prop));
              return undefined;
            },
    });
    const projects = { projectFor: () => undefined, all: () => [] } as unknown as Projects;
    const diagnostics = { relint: () => undefined } as unknown as Diagnostics;
    const evidence = new Evidence(projects, diagnostics, ui, async (...args) => {
      ran.push(args);
      return { stdout: "", stderr: "" };
    });
    try {
      await evidence.add(vscode.Uri.file("/project/shots/a.png"));
      expect(errors).toEqual(["Add evidence runs the gantry CLI, so it is off until you trust this workspace."]);
      expect(asked).toEqual([]);
      expect(ran).toEqual([]);
    } finally {
      evidence.dispose();
    }
  });
});

describe.skipIf(process.platform === "win32")("Add evidence when the file's folder becomes a link out of the project during the dialogs", () => {
  const base = mkdtempSync(join(tmpdir(), "gantry-swap-"));
  const root = join(base, "project");
  const outside = join(base, "outside");
  mkdirSync(join(root, "shots"), { recursive: true });
  mkdirSync(outside, { recursive: true });
  writeFileSync(join(root, "shots", "a.png"), "");
  writeFileSync(join(outside, "a.png"), "");
  afterAll(() => rmSync(base, { recursive: true, force: true }));

  it("checks the path again before the CLI runs, and runs nothing", async () => {
    const errors: string[] = [];
    const ran: unknown[] = [];
    let swapped = false;
    const ui = {
      error: async (m: string) => void errors.push(m),
      info: () => undefined,
      pickOne: async <T>(items: { value: T }[]) => {
        if (!swapped) {
          // While the user picks, shots/ becomes a link to a folder outside.
          swapped = true;
          rmSync(join(root, "shots"), { recursive: true });
          symlinkSync(outside, join(root, "shots"), "dir");
        }
        return items[0];
      },
    } as unknown as Ui;
    const project = { root: vscode.Uri.file(root) };
    const projects = {
      projectFor: () => project,
      all: () => [project],
      relativePath: () => "shots/a.png",
      model: async () => ({ config: { platforms: ["ios"], appearances: ["light"] }, passes: [] }),
    } as unknown as Projects;
    const diagnostics = { relint: () => undefined } as unknown as Diagnostics;
    const evidence = new Evidence(projects, diagnostics, ui, async (...args) => {
      ran.push(args);
      return { stdout: "", stderr: "" };
    });
    try {
      await evidence.add(vscode.Uri.file(join(root, "shots", "a.png")));
      expect(swapped).toBe(true);
      expect(ran).toEqual([]);
      expect(errors).toEqual([`${join(root, "shots", "a.png")} no longer resolves inside the Gantry project, so it was not added as evidence.`]);
    } finally {
      evidence.dispose();
    }
  });
});
