// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// References in any file: hover, go-to-definition and completion, in a
// .ts test file and in a Markdown record, and the card's Markdown with a
// hostile ruling noun in it.

import * as assert from "node:assert/strict";

import * as vscode from "vscode";

import { HOSTILE_RULING, RULING, TS_FILE } from "../../fixtures/fixtures.ts";
import { api, completions, fileIn, gantry, gantryHover, hoverMarkdown, inside, label, open, plain } from "./helpers.ts";

const workspace = process.env["GANTRY_WORKSPACE"] ?? "";
const ts = fileIn(workspace, TS_FILE);
const ruling = fileIn(workspace, RULING);
const defect = fileIn(workspace, "docs/design/defects/D-042.md");
const pass = fileIn(workspace, "docs/design/passes/037-editor-iphone/pass.md");
const hostile = fileIn(workspace, HOSTILE_RULING);

async function definition(uri: vscode.Uri, pos: vscode.Position): Promise<vscode.Location[]> {
  const found = await vscode.commands.executeCommand<(vscode.Location | vscode.LocationLink)[]>(
    "vscode.executeDefinitionProvider",
    uri,
    pos,
  );
  return found.map((l) => ("targetUri" in l ? new vscode.Location(l.targetUri, l.targetRange) : l));
}

describe("refs in a .ts test file", () => {
  let doc: vscode.TextDocument;
  before(async () => {
    await api();
    doc = await open(ts);
  });

  it("hover on a ruling shows its card: noun, status, every cell here, both links", async () => {
    const card = await gantryHover(ts, inside(doc, "@ruling:mobile-tab-bar", 12));
    assert.ok(card, "no Gantry card");
    const text = plain(card.value);
    assert.match(text, /Mobile tab bar/);
    assert.match(text, /ruling mobile-tab-bar · ruled/);
    // src/ names no platform, so every cell shows.
    assert.match(text, /ios: App-drawn capsule/);
    assert.match(text, /android: n\/a: Android uses the system navigation bar/);
    assert.match(card.value, /\[Open in Gantry\]\(command:gantry\.open\?/);
    assert.match(card.value, /\[Open file\]\(command:gantry\.openFile\?/);
  });

  it("hover on a bare defect ID shows title, status, severity, class and rulings", async () => {
    const card = await gantryHover(ts, inside(doc, "D-042", 2));
    assert.ok(card);
    const text = plain(card.value);
    assert.match(text, /The tab bar clips under the home indicator/);
    assert.match(text, /defect D-042 · closed/);
    assert.match(text, /severity blocking · class unseen/);
    assert.match(text, /rulings: mobile-tab-bar/);
  });

  it("hover on a pass shows its title and date", async () => {
    const card = await gantryHover(ts, inside(doc, "@pass:037", 8));
    assert.ok(card);
    assert.match(plain(card.value), /Editor on iPhone/);
    assert.match(plain(card.value), /pass 037 · 2026-09-15/);
  });

  it("a ruling that is not there has no card and no diagnostic: code is not linted", async () => {
    assert.equal(await gantryHover(ts, inside(doc, "@ruling:no-such-ruling", 12)), undefined);
    assert.equal(await gantryHover(ts, inside(doc, "D-999", 2)), undefined);
    assert.deepEqual(gantry(ts), []);
  });

  it("a hostile noun and cell stay inert in the card", async () => {
    const card = await gantryHover(ts, inside(doc, "@ruling:hostile.", 12));
    assert.ok(card);
    assert.equal(card.supportHtml, false);
    assert.deepEqual(card.isTrusted, { enabledCommands: ["gantry.open", "gantry.openFile", "gantry.amendRuling"] });
    // The noun's brackets and parentheses are escaped, so it is no link; its tag is escaped.
    assert.ok(card.value.includes("\\[x\\]\\(command:workbench.action.closeWindow\\)"), card.value);
    assert.ok(!/(^|[^\\])\[x\]\(/.test(card.value), card.value);
    assert.ok(!card.value.includes("<b>"), card.value);
    const links = [...card.value.matchAll(/(?<!\\)\]\(command:([a-zA-Z.]+)/g)].map((m) => m[1]);
    assert.deepEqual(links, ["gantry.open", "gantry.openFile", "gantry.amendRuling"]);
  });

  it("go to definition on a ruling opens its file at the front matter's first line", async () => {
    const [loc] = await definition(ts, inside(doc, "@ruling:mobile-tab-bar", 12));
    assert.ok(loc);
    assert.equal(loc.uri.toString(), ruling.toString());
    assert.equal(loc.range.start.line, 0);
  });

  it("on a bare defect ID, goes to the defect's file", async () => {
    const [loc] = await definition(ts, inside(doc, "D-042", 2));
    assert.equal(loc?.uri.toString(), defect.toString());
  });

  it("with a fragment, goes to that heading", async () => {
    const [loc] = await definition(ts, inside(doc, "@ruling:hostile#details", 14));
    assert.equal(loc?.uri.toString(), hostile.toString());
    const target = await vscode.workspace.openTextDocument(hostile);
    assert.equal(loc?.range.start.line, target.getText().split("\n").indexOf("## Details"));
  });

  it("a definition on plain text, or a dangling ref, finds nothing of Gantry's", async () => {
    const found = await definition(ts, inside(doc, "and plain words", 6));
    assert.deepEqual(found.filter((l) => l.uri.path.includes("/docs/design/")), []);
    const dangling = await definition(ts, inside(doc, "@ruling:no-such-ruling", 12));
    assert.deepEqual(dangling.filter((l) => l.uri.path.includes("/docs/design/")), []);
  });

  it("completes ruling IDs after @ruling:, with the noun as detail", async () => {
    const items = await completions(ts, inside(doc, "@ruling:\n", 8));
    const ids = items.map(label);
    for (const id of ["mobile-tab-bar", "editability", "naming-labels", "hostile"]) assert.ok(ids.includes(id), `${id} in ${ids.join(",")}`);
    assert.equal(items.find((i) => label(i) === "mobile-tab-bar")?.detail, "Mobile tab bar");
    assert.ok(!ids.includes("D-042"));
  });

  it("completes defect IDs after @defect: and after the defect prefix", async () => {
    const afterTag = await completions(ts, inside(doc, "@defect:", 8), ":");
    assert.deepEqual(afterTag.map(label), ["D-042"]);
    assert.match(afterTag[0]?.detail ?? "", /The tab bar clips/);
    const afterPrefix = await completions(ts, inside(doc, "and D-\n", 6), "-");
    assert.deepEqual(afterPrefix.map(label), ["D-042"]);
  });

  it("offers nothing in plain text", async () => {
    assert.deepEqual((await completions(ts, inside(doc, "and plain words, no refs.", 14))).map(label), []);
  });
});

describe("refs in a Markdown record", () => {
  before(async () => {
    await api();
  });

  it("hover and definition work on the refs in a pass's body and front matter", async () => {
    const doc = await open(pass);
    const card = await gantryHover(pass, inside(doc, "D-042,", 2));
    assert.ok(card);
    assert.match(plain(card.value), /defect D-042/);
    const [loc] = await definition(pass, inside(doc, "D-042,", 2));
    assert.equal(loc?.uri.toString(), defect.toString());
    assert.equal(loc?.range.start.line, 0);
  });

  it("links valid Figma citations at their exact editor ranges", async () => {
    const doc = await open(ruling);
    const editor = await vscode.window.showTextDocument(doc);
    const end = doc.lineAt(doc.lineCount - 1).range.end;
    assert.ok(await editor.edit((edit) => edit.insert(end, "\n**@figma:DesignKey/01:002** @figma:bad-key/1:2 `@figma:Code/1:2`\n")));
    try {
      const links = await vscode.commands.executeCommand<vscode.DocumentLink[]>("vscode.executeLinkProvider", doc.uri);
      const figma = links.filter((link) => link.target?.authority === "www.figma.com");
      assert.equal(figma.length, 1);
      const [link] = figma;
      assert.ok(link);
      assert.equal(doc.getText(link.range), "@figma:DesignKey/01:002");
      assert.equal(link.target?.toString(true), "https://www.figma.com/design/DesignKey?node-id=01-002");
    } finally {
      await vscode.commands.executeCommand("workbench.action.revertAndCloseActiveEditor");
    }
  });

  it("completes in a record's body, from its unsaved buffer", async () => {
    const doc = await open(ruling);
    const editor = await vscode.window.showTextDocument(doc);
    const end = doc.lineAt(doc.lineCount - 1).range.end;
    assert.ok(await editor.edit((e) => e.insert(end, "\nSee @pass:")));
    const after = new vscode.Position(doc.lineCount - 1, "See @pass:".length);
    const items = await completions(ruling, after);
    assert.deepEqual(items.map(label), ["037"]);
    assert.equal(items[0]?.detail, "Editor on iPhone");
    await vscode.commands.executeCommand("workbench.action.revertAndCloseActiveEditor");
  });

  it("a hover on text that is no ref has no card", async () => {
    const doc = await open(ruling);
    assert.equal(await gantryHover(ruling, inside(doc, "The bar is one row", 5)), undefined);
    assert.ok((await hoverMarkdown(ruling, inside(doc, "id: mobile-tab-bar", 1))).every((m) => !m.value.includes("command:gantry.open")));
  });
});

describe("refs in a buffer that changes, an untitled buffer, and the open command", () => {
  before(async () => {
    await api();
  });

  it("an edit that adds a ref is answered at once, and the old text's answer is not reused", async () => {
    const doc = await open(ts);
    const editor = await vscode.window.showTextDocument(doc);
    const end = doc.lineAt(doc.lineCount - 1).range.end;
    assert.ok(await editor.edit((e) => e.insert(end, "// new: @ruling:editability\n")));
    const card = await gantryHover(ts, inside(doc, "@ruling:editability", 12));
    assert.ok(card, "the edited text's ref has no card");
    assert.match(plain(card.value), /ruling editability/);
    await vscode.commands.executeCommand("workbench.action.revertAndCloseActiveEditor");
  });

  it("an untitled buffer gets hover from the workspace's only project", async () => {
    const doc = await vscode.workspace.openTextDocument({ content: "scratch: @ruling:mobile-tab-bar\n" });
    assert.equal(doc.uri.scheme, "untitled");
    const card = await gantryHover(doc.uri, inside(doc, "@ruling:mobile-tab-bar", 12));
    assert.ok(card, "no card in an untitled buffer");
    assert.match(plain(card.value), /Mobile tab bar/);
  });

  // gantry.open shows a ruling in a panel: the panel suite tests it.
  it("gantry.openFile opens a record's file, and ignores a bad argument or a path outside the project", async () => {
    await vscode.commands.executeCommand("workbench.action.closeAllEditors");
    await vscode.commands.executeCommand("gantry.openFile", 42);
    await vscode.commands.executeCommand("gantry.openFile", vscode.Uri.file("/etc/hosts").toString());
    assert.equal(vscode.window.activeTextEditor === undefined, true);
    await vscode.commands.executeCommand("gantry.openFile", ruling.toString());
    const active = (): string | undefined => vscode.window.activeTextEditor?.document.uri.toString();
    assert.equal(active(), ruling.toString());
  });
});
