// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Add evidence, run in the editor with a scripted Ui on a project holding
// an image (fixtures.evidence). gantry.cliPath points at a stub script
// that records the arguments it was run with and where; a path to nothing
// gets the install message; a file outside the project, or reached
// through a symbolic link that leads outside it, is refused.

import * as assert from "node:assert/strict";
import { chmodSync, mkdtempSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import * as vscode from "vscode";

import { SHOT } from "../../fixtures/fixtures.ts";
import { api, fileIn, Script } from "./helpers.ts";
import type { GantryApi } from "../../../src/extension.ts";
import type { Run } from "../../../src/evidence.ts";

const root = process.env["GANTRY_WORKSPACE"] ?? "";
const shot = fileIn(root, SHOT);
const ANSWERS = ["ios", "light", "037"];
const ARGV = ["evidence", "add", SHOT, "--platform", "ios", "--appearance", "light", "--pass", "037"];

async function setCliPath(path: string | undefined): Promise<void> {
  await vscode.workspace.getConfiguration("gantry").update("cliPath", path, vscode.ConfigurationTarget.Global);
}

describe("add evidence", () => {
  let gantry: GantryApi;
  let bin: string;

  before(async () => {
    gantry = await api();
    bin = mkdtempSync(join(tmpdir(), "gantry-cli-"));
  });

  after(async () => {
    await setCliPath(undefined);
    rmSync(bin, { recursive: true, force: true });
  });

  /** stub writes a script that records its arguments (one per line) and its working folder, then prints, or fails with, what it is told. */
  function stub(name: string, exit: number, said: string): { cli: string; argv: string; cwd: string } {
    const cli = join(bin, name);
    const argv = join(bin, `${name}.argv`);
    const cwd = join(bin, `${name}.cwd`);
    const out = exit === 0 ? `printf '%s\\n' '${said}'` : `printf '%s\\n' '${said}' >&2`;
    writeFileSync(cli, `#!/bin/sh\nprintf '%s\\n' "$@" > '${argv}'\npwd -P > '${cwd}'\n${out}\nexit ${exit}\n`);
    chmodSync(cli, 0o755);
    return { cli, argv, cwd };
  }

  it("runs gantry.cliPath with exactly the arguments, in the project's root, and shows what it printed", async () => {
    const s = stub("gantry-ok", 0, "Added 1 frame: commit the manifest.");
    await setCliPath(s.cli);
    const script = new Script(ANSWERS);
    gantry.evidence.ui = script;
    await vscode.commands.executeCommand("gantry.addEvidence", shot);
    assert.equal(script.left, 0);
    assert.deepEqual(script.errors, []);
    assert.deepEqual(readFileSync(s.argv, "utf8").split("\n").slice(0, -1), ARGV);
    assert.equal(readFileSync(s.cwd, "utf8").trim(), realpathSync(root));
    assert.deepEqual(script.infos, ["Added 1 frame: commit the manifest."]);
  });

  it("goes through run, with no shell: the program, the argument list and the root", async () => {
    await setCliPath("/opt/tools/gantry");
    const calls: Parameters<Run>[] = [];
    const before = gantry.evidence.run;
    gantry.evidence.run = async (...args) => {
      calls.push(args);
      return { stdout: "", stderr: "" };
    };
    try {
      const script = new Script(["ios", "dark", "No pass"]);
      gantry.evidence.ui = script;
      await vscode.commands.executeCommand("gantry.addEvidence", shot);
      assert.deepEqual(calls, [["/opt/tools/gantry", ["evidence", "add", SHOT, "--platform", "ios", "--appearance", "dark"], { cwd: vscode.Uri.file(root).fsPath }]]);
      assert.deepEqual(script.infos, [`Added ${SHOT} as evidence.`]);
    } finally {
      gantry.evidence.run = before;
    }
  });

  it("with no program at gantry.cliPath, says the CLI is needed, offers to install it and names the setting", async () => {
    const missing = join(bin, "no-such-gantry");
    await setCliPath(missing);
    const script = new Script(ANSWERS);
    gantry.evidence.ui = script;
    await vscode.commands.executeCommand("gantry.addEvidence", shot);
    assert.equal(script.errors.length, 1);
    const [e] = script.errors;
    assert.ok(e?.message.startsWith("Add evidence needs the gantry CLI"), e?.message);
    assert.ok(e?.message.includes("gantry.cliPath"), e?.message);
    assert.ok(e?.message.includes(missing), e?.message);
    assert.deepEqual(e?.actions, ["Install", "Open Settings"]);
  });

  it("a CLI that fails shows its stderr, and the project is linted again", async () => {
    const s = stub("gantry-fail", 1, "evidence add: pass 999 is not in the project");
    await setCliPath(s.cli);
    let relinted = 0;
    const relint = gantry.diagnostics.relint.bind(gantry.diagnostics);
    gantry.diagnostics.relint = (p) => {
      relinted++;
      relint(p);
    };
    try {
      const script = new Script(ANSWERS);
      gantry.evidence.ui = script;
      await vscode.commands.executeCommand("gantry.addEvidence", shot);
      assert.deepEqual(
        script.errors.map((e) => e.message),
        ["gantry evidence add failed: evidence add: pass 999 is not in the project"],
      );
      assert.equal(relinted, 1);
    } finally {
      gantry.diagnostics.relint = relint;
    }
  });

  it("refuses a file outside the project, asking nothing and running nothing", async () => {
    const s = stub("gantry-never", 0, "ran");
    await setCliPath(s.cli);
    const outside = join(bin, "outside.png");
    writeFileSync(outside, "");
    for (const target of [vscode.Uri.file(outside), `${vscode.Uri.file(root).toString()}/../outside.png`]) {
      const script = new Script([]);
      gantry.evidence.ui = script;
      await vscode.commands.executeCommand("gantry.addEvidence", target);
      assert.equal(script.errors.length, 1, String(target));
      assert.ok(script.errors[0]?.message.includes("is not inside a Gantry project"), script.errors[0]?.message);
      assert.deepEqual(script.asked, []);
    }
    assert.throws(() => readFileSync(s.argv), "the CLI never ran");
  });

  it("refuses a file reached through a symlinked folder inside the project that leads outside it", async function () {
    if (process.platform === "win32") this.skip();
    const s = stub("gantry-linked", 0, "ran");
    await setCliPath(s.cli);
    const away = mkdtempSync(join(tmpdir(), "gantry-away-"));
    try {
      writeFileSync(join(away, "elsewhere.png"), "");
      symlinkSync(away, join(root, "linked"), "dir");
      const script = new Script([]);
      gantry.evidence.ui = script;
      await vscode.commands.executeCommand("gantry.addEvidence", fileIn(root, "linked/elsewhere.png"));
      assert.equal(script.errors.length, 1);
      assert.ok(script.errors[0]?.message.includes("is not inside a Gantry project"), script.errors[0]?.message);
      assert.deepEqual(script.asked, []);
      assert.throws(() => readFileSync(s.argv), "the CLI never ran");
    } finally {
      rmSync(join(root, "linked"), { force: true });
      rmSync(away, { recursive: true, force: true });
    }
  });

  it("picks the image with a file picker when none is given", async () => {
    const s = stub("gantry-picked", 0, "picked");
    await setCliPath(s.cli);
    const script = new Script(ANSWERS, shot);
    gantry.evidence.ui = script;
    await vscode.commands.executeCommand("gantry.addEvidence");
    assert.equal(script.asked[0]?.kind, "chooseFile");
    assert.deepEqual(readFileSync(s.argv, "utf8").split("\n").slice(0, -1), ARGV);
  });
});
