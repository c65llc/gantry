// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Review Focus 1: diagnostics follow the editor's text, not the file on
// disk. Blanking a ruling's cell in the buffer, unsaved, brings
// ruling-cell-blank within 2 s; reverting clears it, and so does closing
// the buffer without saving, back to the disk's state.

import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";

import * as vscode from "vscode";

import { blankCell, IOS_CELL_LINE, RULING } from "../../fixtures/fixtures.ts";
import { api, fileIn, gantry, rule, waitFor } from "./helpers.ts";

const BLANK = "ruling-cell-blank";
const workspace = process.env["GANTRY_WORKSPACE"] ?? "";
const ruling = fileIn(workspace, RULING);

/** blank opens the ruling and blanks its ios cell in the buffer, unsaved. */
async function blank(): Promise<vscode.TextEditor> {
  const doc = await vscode.workspace.openTextDocument(ruling);
  const editor = await vscode.window.showTextDocument(doc);
  const whole = new vscode.Range(0, 0, doc.lineCount, 0);
  assert.ok(await editor.edit((e) => e.replace(whole, blankCell(doc.getText()))));
  assert.ok(doc.isDirty);
  return editor;
}

const hasBlank = () => gantry(ruling).some((d) => rule(d) === BLANK);

describe("diagnostics as you type (Review Focus 1)", () => {
  before(async () => {
    await api();
  });

  it("starts clean: the example lints clean", () => {
    assert.deepEqual(gantry(ruling), []);
  });

  it("a cell blanked in the unsaved buffer is a finding within 2 s, on its line, linked to its rule page", async () => {
    const disk = readFileSync(ruling.fsPath, "utf8");
    await blank();
    const took = await waitFor(BLANK, hasBlank, 2_000);
    assert.ok(took < 2_000, `took ${took} ms`);

    const d = gantry(ruling).find((x) => rule(x) === BLANK);
    assert.ok(d);
    assert.equal(d.severity, vscode.DiagnosticSeverity.Error);
    assert.equal(d.range.start.line, IOS_CELL_LINE);
    assert.ok(typeof d.code === "object");
    assert.equal(d.code.target.toString(), "https://gantry.c65llc.com/rules/ruling-cell-blank/");
    assert.equal(readFileSync(ruling.fsPath, "utf8"), disk, "the disk is untouched");
  });

  it("reverting the buffer clears it", async () => {
    await vscode.commands.executeCommand("workbench.action.files.revert");
    await waitFor(`${BLANK} to clear`, () => !hasBlank(), 2_000);
  });

  it("closing the buffer without saving returns to the disk's findings", async () => {
    await blank();
    await waitFor(BLANK, hasBlank, 2_000);
    await vscode.commands.executeCommand("workbench.action.revertAndCloseActiveEditor");
    await waitFor(`${BLANK} to clear`, () => !hasBlank(), 2_000);
    assert.deepEqual(gantry(ruling), []);
  });
});
