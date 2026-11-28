// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The record panel, on fixtures.panel: gantry.open shows a ruling in a
// webview running web/app's own Ruling view, its evidence image read as
// bytes over postMessage; an amend made in the panel goes through the
// WorkspaceEdit path into the editor's buffer and onto the disk; and any
// other record still opens its file. What the view rendered comes back
// in the test-only messages GANTRY_PANEL_TEST turns on (runTest.ts).

import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";

import * as vscode from "vscode";

import { amendOp, emptyDraft, localDate } from "../../../../app/src/model/amend.ts";
import { RULING } from "../../fixtures/fixtures.ts";
import type { PanelReport } from "../../../src/panel.ts";
import type { GantryApi } from "../../../src/extension.ts";
import { api, fileIn, waitFor } from "./helpers.ts";

const root = process.env["GANTRY_WORKSPACE"] ?? "";
const ruling = fileIn(root, RULING);

describe("panel", () => {
  let gantry: GantryApi;
  const reports: PanelReport[] = [];
  let listening: vscode.Disposable | undefined;

  before(async () => {
    gantry = await api();
    listening = gantry.panels.onDidReport((r) => reports.push(r));
  });

  after(() => listening?.dispose());

  it("opens a ruling in a panel that renders the ruling's noun, styled, and its evidence image", async () => {
    await vscode.commands.executeCommand("gantry.open", ruling.toString());
    const panel = gantry.panels.find("ruling", "mobile-tab-bar");
    assert.ok(panel, "no panel for the ruling");
    assert.equal(panel.title, "mobile-tab-bar");
    await waitFor(
      "the view's heading",
      () => reports.some((r) => r.id === "mobile-tab-bar" && r.heading.startsWith("Mobile tab bar")),
      30_000,
    );
    // The frame's PNG came as a Uint8Array and shows as a blob: image.
    await waitFor("the evidence image", () => reports.some((r) => r.id === "mobile-tab-bar" && r.images === 1), 30_000);
    // embed.css applied under the panel's CSP.
    assert.ok(reports.some((r) => r.styled), "the page's stylesheet did not apply");
    // Opening it again reveals the same panel.
    await vscode.commands.executeCommand("gantry.open", ruling.toString());
    assert.equal(gantry.panels.find("ruling", "mobile-tab-bar"), panel);
  });

  it("an amend made in the panel lands in the workspace buffer, and on disk", async () => {
    const doc = await vscode.workspace.openTextDocument(ruling);
    const summary = "Amended from the panel";
    const op = amendOp("mobile-tab-bar", { ...emptyDraft(), summary, replaces: "none", by: "panel" }, localDate(new Date()));
    const outcome = await gantry.panels.testApply("ruling", "mobile-tab-bar", [op as unknown as Record<string, unknown>]);
    assert.equal(outcome, "saved");
    assert.ok(doc.getText().includes(summary), "the buffer has no amendment");
    assert.equal(doc.isDirty, false);
    assert.ok(readFileSync(ruling.fsPath, "utf8").includes(summary), "the file has no amendment");
  });

  it("refuses to overwrite a buffer typed in since the panel read it", async () => {
    // Beside the panel, which a hidden webview would not survive.
    const doc = await vscode.workspace.openTextDocument(ruling);
    await vscode.window.showTextDocument(doc, { viewColumn: vscode.ViewColumn.Beside, preserveFocus: true });
    const before = doc.getText();
    const edit = new vscode.WorkspaceEdit();
    edit.insert(ruling, doc.positionAt(before.length), "\nTyped in the editor.\n");
    assert.ok(await vscode.workspace.applyEdit(edit));
    const op = amendOp("mobile-tab-bar", { ...emptyDraft(), summary: "Second amendment", replaces: "none", by: "panel" }, localDate(new Date()));
    // The panel's stat of the buffer has moved, so it reads the project
    // again rather than writing over the typing.
    const outcome = await gantry.panels.testApply("ruling", "mobile-tab-bar", [op as unknown as Record<string, unknown>]);
    assert.equal(outcome, "reloaded");
    assert.ok(doc.getText().includes("Typed in the editor."));
    assert.ok(!doc.getText().includes("Second amendment"));
    await vscode.window.showTextDocument(doc);
    await vscode.commands.executeCommand("workbench.action.files.revert");
  });

  it("gantry.open opens any other record's file, and ignores a bad argument or a path outside the project", async () => {
    await vscode.commands.executeCommand("workbench.action.closeAllEditors");
    await vscode.commands.executeCommand("gantry.open", 42);
    await vscode.commands.executeCommand("gantry.open", vscode.Uri.file("/etc/hosts").toString());
    assert.equal(vscode.window.activeTextEditor, undefined);
    const defect = fileIn(root, "docs/design/defects/D-042.md");
    await vscode.commands.executeCommand("gantry.open", defect.toString());
    const active = (): string | undefined => vscode.window.activeTextEditor?.document.uri.toString();
    assert.equal(active(), defect.toString());
  });
});
