// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// CodeLens over the tests a ruling and a defect name: reference-slice's
// ruling asserts TabBarIOSTests.testFiveDestinationsInOrder and its defect
// owes TabBarIOSTests.testBarClearsTheHomeIndicator, both on ios; a rename in
// the buffer removes the lens, and a file no platform's globs claim has none.

import * as assert from "node:assert/strict";

import * as vscode from "vscode";

import { RULING } from "../../fixtures/fixtures.ts";
import { api, fileIn, open } from "./helpers.ts";

const workspace = process.env["GANTRY_WORKSPACE"] ?? "";
const swift = fileIn(workspace, "tests/ios/TabBarIOSTests.swift");
const ruling = fileIn(workspace, RULING);

/** lenses is the Gantry lenses on uri as [line, title, opened file], in the editor's order. */
async function lenses(uri: vscode.Uri): Promise<[number, string, string][]> {
  const found = await vscode.commands.executeCommand<vscode.CodeLens[]>("vscode.executeCodeLensProvider", uri);
  return found
    .filter((l) => l.command?.command === "gantry.open")
    .map((l) => [l.range.start.line, l.command?.title ?? "", String((l.command?.arguments ?? [])[0])]);
}

/** lineOf is the 0-based line of the first line of doc holding token. */
function lineOf(doc: vscode.TextDocument, token: string): number {
  return doc.positionAt(doc.getText().indexOf(token)).line;
}

describe("CodeLens over named tests", () => {
  let doc: vscode.TextDocument;
  before(async () => {
    await api();
    doc = await open(swift);
  });

  it("puts 'guards' on the ruling's test and 'closes' on the defect's, each opening its record", async () => {
    const found = await lenses(swift);
    const ruled = lineOf(doc, "func testFiveDestinationsInOrder");
    const closed = lineOf(doc, "func testBarClearsTheHomeIndicator");
    assert.deepEqual(
      found.map(([line, title]) => [line, title]),
      [
        [ruled, "guards @ruling:mobile-tab-bar"],
        [closed, "closes D-042"],
      ],
    );
    assert.ok(found[0]?.[2].endsWith("/docs/design/rulings/mobile-tab-bar.md"), found[0]?.[2]);
    assert.ok(found[1]?.[2].endsWith("/docs/design/defects/D-042.md"), found[1]?.[2]);
  });

  it("clicking a lens opens its record", async () => {
    const found = await lenses(swift);
    await vscode.commands.executeCommand("gantry.open", found[1]?.[2]);
    assert.ok(vscode.window.activeTextEditor?.document.uri.path.endsWith("/defects/D-042.md"));
    doc = await open(swift);
  });

  it("a rename in the buffer removes that test's lens, and only that one", async () => {
    const at = doc.getText().indexOf("testFiveDestinationsInOrder");
    const edit = new vscode.WorkspaceEdit();
    edit.replace(swift, new vscode.Range(doc.positionAt(at), doc.positionAt(at + "testFiveDestinationsInOrder".length)), "testRenamed");
    assert.ok(await vscode.workspace.applyEdit(edit));
    assert.ok(doc.isDirty);
    const closed = lineOf(doc, "func testBarClearsTheHomeIndicator");
    let titles: string[] = [];
    let ok = false;
    const deadline = Date.now() + 10_000;
    while (!ok && Date.now() < deadline) {
      titles = (await lenses(swift)).map(([, t]) => t);
      ok = titles.length === 1;
      if (!ok) await new Promise((r) => setTimeout(r, 50));
    }
    assert.deepEqual(titles, ["closes D-042"]);
    assert.deepEqual((await lenses(swift)).map(([line]) => line), [closed]);
  });

  it("gives a file no platform's test globs claim no lens", async () => {
    await open(ruling);
    assert.deepEqual(await lenses(ruling), []);
  });
});
