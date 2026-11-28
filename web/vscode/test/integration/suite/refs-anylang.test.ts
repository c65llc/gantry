// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Review Focus 3: a reference in a Swift file's comment has a hover, with
// no Swift extension installed (the host runs --disable-extensions). The
// file sits under tests/ios, so the card shows the ios cell only.

import * as assert from "node:assert/strict";

import * as vscode from "vscode";

import { SWIFT_FILE } from "../../fixtures/fixtures.ts";
import { api, fileIn, gantryHover, inside, open, plain } from "./helpers.ts";

const workspace = process.env["GANTRY_WORKSPACE"] ?? "";
const swift = fileIn(workspace, SWIFT_FILE);

describe("refs in a Swift comment (Review Focus 3)", () => {
  before(async () => {
    await api();
  });

  it("no Swift language support is installed", async () => {
    const doc = await open(swift);
    const swiftExts = vscode.extensions.all.filter((e) => /swift/i.test(e.id) && !e.id.startsWith("vscode."));
    assert.deepEqual(swiftExts.map((e) => e.id), []);
    assert.ok(doc.getText().includes("@ruling:mobile-tab-bar"));
  });

  it("hover on the ref shows the card, with the cell for the file's platform only", async () => {
    const doc = await open(swift);
    const card = await gantryHover(swift, inside(doc, "@ruling:mobile-tab-bar", 12));
    assert.ok(card, "no Gantry card in a .swift file");
    const text = plain(card.value);
    assert.match(text, /Mobile tab bar/);
    assert.match(text, /ios: App-drawn capsule/);
    assert.ok(!/android: n\/a/.test(text), text);
  });
});
