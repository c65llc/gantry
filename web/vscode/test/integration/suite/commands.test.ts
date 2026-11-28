// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// New defect, amend and close, run in the editor with a scripted Ui on
// the workspace the new-defect golden was made from (fixtures.edits). New
// defect writes the golden's bytes; a close applies to a dirty buffer and
// reaches the disk only by its save; a close that still owes is refused.
// The tests run in order: the close tests close the defect the first one
// files.

import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import * as vscode from "vscode";

import { goldenPath } from "../../fixtures/fixtures.ts";
import type { NewDefectGolden } from "../../fixtures/fixtures.ts";
import { localDate } from "../../../../app/src/model/amend.ts";
import { api, fileIn, open, Script } from "./helpers.ts";
import type { Answer } from "./helpers.ts";
import type { GantryApi } from "../../../src/extension.ts";

const root = process.env["GANTRY_WORKSPACE"] ?? "";
// Bundled into dist-test/suite/, so the repository is four folders up.
const golden = JSON.parse(readFileSync(goldenPath(resolve(__dirname, "../../../../examples")), "utf8")) as NewDefectGolden;
const defect = fileIn(root, golden.file);

function disk(uri: vscode.Uri): string {
  return readFileSync(uri.fsPath, "utf8");
}

/** The answers that file the golden's defect, from its op: the apps in the golden's order, not the config's. */
function goldenAnswers(): Answer[] {
  const op = golden.op as { title: string; class: string; severity: string; rulings: string[]; platforms: string[]; apps: string[]; frames: string[] };
  return [op.title, op.class, op.severity, op.rulings, op.platforms, op.apps, op.frames];
}

describe("commands", () => {
  let gantry: GantryApi;

  before(async () => {
    gantry = await api();
  });

  it("new defect writes the Go golden's bytes, after a preview with core's findings", async () => {
    const script = new Script([...goldenAnswers(), true]);
    gantry.commands.ui = script;
    await vscode.commands.executeCommand("gantry.newDefect");
    assert.equal(script.left, 0);
    assert.deepEqual(script.errors, []);
    assert.equal(disk(defect), golden.want);
    const [confirm] = script.confirms;
    assert.ok(confirm);
    assert.match(confirm.message, new RegExp(golden.file.replaceAll(".", "\\.")));
    assert.ok(confirm.detail.startsWith("Lint"), confirm.detail);
    assert.deepEqual(script.infos, ["Filed D-043."]);
    // Nothing is left dirty, and the preview's tabs are shut.
    const doc = vscode.workspace.textDocuments.find((d) => d.uri.toString() === defect.toString());
    assert.equal(doc?.isDirty ?? false, false);
    const previews = vscode.window.tabGroups.all.flatMap((g) => g.tabs).filter((t) => t.input instanceof vscode.TabInputTextDiff);
    assert.deepEqual(previews, []);
  });

  it("cancelling the preview writes nothing", async () => {
    const before = disk(defect);
    const script = new Script(["add", "assertion", "ui-test", "ios", "TabBarIOSTests.testBarClearsTheHomeIndicator", "done", false]);
    gantry.commands.ui = script;
    await vscode.commands.executeCommand("gantry.closeDefect", defect);
    assert.equal(script.left, 0);
    assert.equal(disk(defect), before);
    assert.deepEqual(script.infos, []);
  });

  it("a close that still owes is refused, naming what it owes, and writes nothing", async () => {
    const before = disk(defect);
    // Class unread owes an assertion; a primer line does not pay it.
    const script = new Script(["add", "primer", "primer:ios:tab-bar-safe-area", "done"]);
    gantry.commands.ui = script;
    await vscode.commands.executeCommand("gantry.closeDefect", defect.toString());
    assert.equal(script.left, 0);
    assert.deepEqual(script.confirms, [], "no preview is offered");
    assert.equal(script.errors.length, 1);
    assert.equal(script.errors[0]?.message, "D-043 cannot close yet. It still owes one owe of kind assertion.");
    assert.equal(disk(defect), before);
  });

  it("close on a dirty defect buffer changes the buffer; the disk changes only when it is saved", async () => {
    const before = disk(defect);
    assert.ok(!before.includes("status: closed"));
    const doc = await open(defect);
    const note = "Seen again at the largest text size.\n";
    const editor = vscode.window.activeTextEditor;
    assert.ok(editor);
    assert.ok(await editor.edit((e) => e.insert(new vscode.Position(doc.lineCount - 1, 0), note)));
    assert.ok(doc.isDirty);

    // What the disk held the moment the close reached the buffer.
    let diskAtClose: string | undefined;
    const watch = vscode.workspace.onDidChangeTextDocument((e) => {
      if (e.document === doc && diskAtClose === undefined && doc.getText().includes("status: closed")) diskAtClose = disk(defect);
    });
    try {
      const script = new Script([
        "add",
        "assertion",
        "ui-test",
        "ios",
        "TabBarIOSTests.testBarClearsTheHomeIndicator",
        "done",
        (detail) => {
          // The preview is up: the disk and the buffer are as they were.
          assert.equal(disk(defect), before);
          assert.ok(doc.isDirty);
          assert.ok(!doc.getText().includes("status: closed"));
          assert.ok(!detail.includes("defect-closed-owing"), detail);
          return true;
        },
      ]);
      gantry.commands.ui = script;
      await vscode.commands.executeCommand("gantry.closeDefect", defect);
      assert.equal(script.left, 0);
      assert.deepEqual(script.errors, []);
      assert.deepEqual(script.infos, ["Closed D-043."]);
    } finally {
      watch.dispose();
    }
    assert.equal(diskAtClose, before, "the buffer took the close before anything reached the disk");
    assert.equal(doc.isDirty, false);
    const after = disk(defect);
    assert.equal(after, doc.getText());
    assert.ok(after.includes("status: closed"), after);
    assert.ok(after.includes("TabBarIOSTests.testBarClearsTheHomeIndicator"), after);
    assert.ok(after.includes(note), "the unsaved edit is kept, not overwritten");
  });

  it("amend adds a dated amendment with its evidence", async () => {
    const ruling = fileIn(root, "docs/design/rulings/mobile-tab-bar.md");
    const script = new Script([
      "The bar's labels wrap at the largest text size",
      "none",
      "",
      "",
      "037",
      "",
      ["f-tabbar-light"],
      true,
    ]);
    gantry.commands.ui = script;
    await vscode.commands.executeCommand("gantry.amendRuling", ruling);
    assert.equal(script.left, 0);
    assert.deepEqual(script.errors, []);
    const text = disk(ruling);
    assert.ok(text.includes("The bar's labels wrap at the largest text size"), text);
    assert.ok(text.includes(localDate(new Date())), text);
    assert.ok(text.includes("f-tabbar-light"), text);
    assert.deepEqual(script.infos, ["Amended mobile-tab-bar."]);
  });
});
