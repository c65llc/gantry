// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Review Focus 2: a workspace of two roots, two Gantry projects, one of
// them in a subfolder. Each gantry.yaml has its own core session, a
// project's findings land on its own files, and a file under no project
// gets nothing, even one that would be a finding inside a project.

import * as assert from "node:assert/strict";
import { dirname, join } from "node:path";

import * as vscode from "vscode";

import { RULING } from "../../fixtures/fixtures.ts";
import { api, fileIn, gantry, rule, sleep, waitFor } from "./helpers.ts";
import type { GantryApi } from "../../../src/extension.ts";

const root = dirname(process.env["GANTRY_WORKSPACE"] ?? "");
const one = join(root, "one");
const app = join(root, "two", "app");
const loose = fileIn(root, "two/loose/mobile-tab-bar.md");

describe("two projects, one in a subfolder (Review Focus 2)", () => {
  let gantryApi: GantryApi;
  before(async () => {
    gantryApi = await api();
  });

  it("gives each gantry.yaml its own core session", () => {
    const projects = gantryApi.projects.all();
    assert.deepEqual(
      projects.map((p) => p.root.fsPath),
      [vscode.Uri.file(one).fsPath, vscode.Uri.file(app).fsPath],
    );
    assert.notEqual(projects[0]?.core, projects[1]?.core);
  });

  it("puts a file in the nearest project above it, and a file under none in none", () => {
    const at = (uri: vscode.Uri) => gantryApi.projects.projectFor(uri)?.root.fsPath;
    assert.equal(at(fileIn(app, RULING)), vscode.Uri.file(app).fsPath);
    assert.equal(at(fileIn(one, "docs/design/rulings/tabs.md")), vscode.Uri.file(one).fsPath);
    assert.equal(at(loose), undefined);
    assert.equal(at(fileIn(root, "two/gantry.yaml")), undefined);
  });

  it("lints the project in the subfolder on its own files, the other project clean", async () => {
    const ruling = fileIn(app, RULING);
    await waitFor("the subfolder project's finding", () => gantry(ruling).some((d) => rule(d) === "ruling-cell-blank"), 5_000);
    const others = vscode.languages
      .getDiagnostics()
      .filter(([, ds]) => ds.some((d) => d.source === "gantry"))
      .map(([uri]) => uri.fsPath);
    for (const path of others) assert.ok(path.startsWith(vscode.Uri.file(app).fsPath), `${path} has findings`);
    assert.deepEqual(gantry(fileIn(one, "docs/design/rulings/tabs.md")), []);
  });

  it("gives a file under no project nothing, open or dirty", async () => {
    const doc = await vscode.workspace.openTextDocument(loose);
    const editor = await vscode.window.showTextDocument(doc);
    await editor.edit((e) => e.insert(new vscode.Position(doc.lineCount, 0), "\nD-042\n"));
    await gantryApi.diagnostics.settled();
    await sleep(500);
    assert.deepEqual(gantry(loose), []);
    await vscode.commands.executeCommand("workbench.action.revertAndCloseActiveEditor");
  });

  it("a buffer edited in one project re-lints that project, and only its files change", async () => {
    const tabs = fileIn(one, "docs/design/rulings/tabs.md");
    const doc = await vscode.workspace.openTextDocument(tabs);
    const editor = await vscode.window.showTextDocument(doc);
    const text = doc.getText();
    const cell = /^ {2}web: .*$/m.exec(text);
    assert.ok(cell, "tabs.md has a web cell");
    const start = doc.positionAt(cell.index);
    await editor.edit((e) => e.replace(new vscode.Range(start, start.translate(0, cell[0].length)), '  web: ""'));
    await waitFor("the first project's finding", () => gantry(tabs).some((d) => rule(d) === "ruling-cell-blank"), 2_000);
    assert.ok(gantry(fileIn(app, RULING)).some((d) => rule(d) === "ruling-cell-blank"), "the other project keeps its own");
    await vscode.commands.executeCommand("workbench.action.revertAndCloseActiveEditor");
    await waitFor("the first project to clear", () => gantry(tabs).length === 0, 2_000);
  });
});
