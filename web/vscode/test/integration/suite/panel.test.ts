// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The record panel, on fixtures.panel: gantry.open shows a ruling in a
// webview running web/app's own Ruling view, its evidence image read as
// bytes over postMessage; an amend made in the panel goes through the
// WorkspaceEdit path into the editor's buffer and onto the disk; and any
// other record still opens its file. What the view rendered comes back
// in the test-only messages GANTRY_PANEL_TEST turns on (runTest.ts).

import * as assert from "node:assert/strict";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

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


  it("saves current answer and platform/app content through the native panel host", async () => {
    const doc = await vscode.workspace.openTextDocument(ruling);
    const body = "## Native current answer\n\nCafé 🐟 العربية\n";
    const first = amendOp("mobile-tab-bar", {
      ...emptyDraft(), summary: "Native current content", replaces: "none", by: "panel",
      body, cells: { android: { default: "Native Android default", apps: { slides: "Native slides override", tasks: "Native tasks override" } } },
    }, localDate(new Date()));
    const apply = (op: ReturnType<typeof amendOp>) => gantry.panels.testApply("ruling", "mobile-tab-bar", [op as unknown as Record<string, unknown>]);
    assert.equal(await apply(first), "saved");
    assert.equal(doc.isDirty, false);
    const saved = readFileSync(ruling.fsPath, "utf8");
    assert.equal(doc.getText(), saved);
    assert.ok(saved.includes(body), "the native write lost the current answer");
    assert.ok(saved.includes("Native Android default") && saved.includes("Native slides override") && saved.includes("Native tasks override"), "the native write lost platform/app values");
    assert.equal(saved.split("Native current content").length - 1, 1);

    const reset = amendOp("mobile-tab-bar", {
      ...emptyDraft(), summary: "Native app reset", replaces: "none", by: "panel",
      cells: { android: { apps: { slides: null } } },
    }, localDate(new Date()));
    assert.equal(await apply(reset), "saved");
    const restored = readFileSync(ruling.fsPath, "utf8");
    assert.equal(doc.getText(), restored);
    assert.equal(doc.isDirty, false);
    assert.ok(restored.includes(body) && restored.includes("Native Android default"), "reset changed the answer/default");
    assert.ok(restored.includes("Native tasks override"), "reset changed another app");
    assert.ok(!restored.includes("Native slides override"), "reset retained the explicit app answer");
    assert.equal(restored.split("Native current content").length - 1, 1);
    assert.equal(restored.split("Native app reset").length - 1, 1);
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

  // Mocha runs this after the tests above, the last of which closes every editor.
  describe("a page that forges a write", () => {
    let next = 1_000_000;
    before(async () => {
      await vscode.commands.executeCommand("gantry.open", ruling.toString());
    });
    /** ask sends raw as the page would, and is the reply. */
    const ask = (raw: Record<string, unknown>) => gantry.panels.testRequest("ruling", "mobile-tab-bar", { ...raw, id: next++ });
    const refused = async (changes: Record<string, string>, pattern: RegExp) => {
      const base = Object.fromEntries(Object.keys(changes).map((p) => [p, null]));
      const reply = await ask({ type: "write", changes, base });
      assert.equal(reply.ok, false, JSON.stringify(reply));
      assert.match(reply.ok ? "" : reply.error, pattern);
    };

    it("cannot write .git/config or .vscode/tasks.json", async () => {
      await refused({ ".git/config": "[core]\n\tfsmonitor = touch pwned\n" }, /not under the content directory/);
      await refused({ ".vscode/tasks.json": "{}" }, /not under the content directory/);
      await refused({ "docs/design/.vscode/tasks.json": "{}" }, /hidden or skipped/);
      assert.equal(existsSync(fileIn(root, ".git/config").fsPath), false);
      assert.equal(existsSync(fileIn(root, ".vscode/tasks.json").fsPath), false);
    });

    it("cannot write an evidence file read only in part", async () => {
      const heads = (await gantry.projects.all()[0]?.host.readAll())?.heads ?? new Set<string>();
      const head = [...heads][0];
      assert.ok(head, "the fixture has no evidence blob");
      const before = readFileSync(fileIn(root, head).fsPath);
      await refused({ [head]: "text" }, /read only the start/);
      assert.deepEqual(readFileSync(fileIn(root, head).fsPath), before);
    });

    it("cannot write a record with text other than core's edit gave it", async () => {
      const { files } = (await gantry.projects.all()[0]?.host.readAll()) ?? { files: {} };
      const op = amendOp("mobile-tab-bar", { ...emptyDraft(), summary: "Forged", replaces: "none", by: "panel" }, localDate(new Date()));
      const edit = await ask({ type: "core", fn: "edit", args: [files, [op]] });
      assert.equal(edit.ok, true, JSON.stringify(edit));
      const made = (edit as { value: { files: Record<string, string> } }).value.files;
      const disk = readFileSync(ruling.fsPath, "utf8");
      const forged = Object.fromEntries(Object.entries(made).map(([p, t]) => [p, `${t}\nInjected by the page.\n`]));
      const reply = await ask({ type: "write", changes: forged, base: Object.fromEntries(Object.keys(made).map((p) => [p, disk])) });
      assert.equal(reply.ok, false);
      assert.match(reply.ok ? "" : reply.error, /not a change core worked out/);
      assert.equal(readFileSync(ruling.fsPath, "utf8"), disk);
    });

    it("cannot have core speak of files it forged: core reads the project itself", async () => {
      const files: Record<string, string> = (await gantry.projects.all()[0]?.host.readAll())?.files ?? {};
      const real = files[RULING];
      assert.ok(real, "the fixture has no ruling");
      const marker = "Forged by the page, never read from the project";
      const forgedFile = "docs/design/rulings/forged-by-page.md";
      const forged: Record<string, string> = {
        ...files,
        [RULING]: real.replace(/^noun: .*$/m, `noun: ${marker}`),
        [forgedFile]: real.replace(/mobile-tab-bar/g, "forged-by-page").replace(/^noun: .*$/m, `noun: ${marker}`),
      };
      const disk = readFileSync(ruling.fsPath, "utf8");

      const model = await ask({ type: "core", fn: "model", args: [forged] });
      assert.equal(model.ok, true, JSON.stringify(model));
      const rulings = (model as { value: { rulings: { id: string }[] } }).value.rulings;
      assert.ok(!rulings.some((r) => r.id === "forged-by-page"), "core modelled a ruling the page forged");
      const lint = await ask({ type: "core", fn: "lint", args: [forged] });
      assert.equal(lint.ok, true, JSON.stringify(lint));
      assert.ok(!JSON.stringify(lint).includes("forged-by-page"), "core linted a file the page forged");

      const op = amendOp("mobile-tab-bar", { ...emptyDraft(), summary: "Amend on forged files", replaces: "none", by: "panel" }, localDate(new Date()));
      const edit = await ask({ type: "core", fn: "edit", args: [forged, [op]] });
      assert.equal(edit.ok, true, JSON.stringify(edit));
      const made = (edit as { value: { files: Record<string, string> } }).value.files;
      assert.ok(!Object.hasOwn(made, forgedFile), "core edited a file the page forged");
      assert.ok(made[RULING]?.includes("Amend on forged files"), "core's edit has no amendment");
      for (const [path, text] of Object.entries(made)) assert.ok(!text.includes(marker), `core's edit of ${path} holds the forged text`);
      // The page's forged text, amended, is no change core made, so it is not written.
      const injected = { [RULING]: forged[RULING] + "\nAmend on forged files\n" };
      const reply = await ask({ type: "write", changes: injected, base: { [RULING]: disk } });
      assert.equal(reply.ok, false);
      assert.match(reply.ok ? "" : reply.error, /not a change core worked out/);
      assert.ok(!readFileSync(ruling.fsPath, "utf8").includes(marker), "the forged text reached the disk");
      assert.ok(!existsSync(fileIn(root, forgedFile).fsPath));
    });

    (process.platform === "win32" ? it.skip : it)("cannot write through a symbolic link that leads outside the project", async () => {
      const outside = mkdtempSync(join(tmpdir(), "gantry-outside-"));
      const link = fileIn(root, "docs/design/rulings/linked").fsPath;
      mkdirSync(join(outside, "x"));
      symlinkSync(outside, link);
      try {
        await refused({ "docs/design/rulings/linked/x/evil.md": "x" }, /outside the project through a symbolic link/);
        assert.equal(existsSync(join(outside, "x", "evil.md")), false);
      } finally {
        rmSync(link);
        rmSync(outside, { recursive: true, force: true });
      }
    });
  });

  // As the page's state does when a save fails, then is made again.
  describe("a save that fails, then is made again", () => {
    let next = 2_000_000;
    before(async () => {
      await vscode.commands.executeCommand("gantry.open", ruling.toString());
      assert.ok(gantry.panels.find("ruling", "mobile-tab-bar"), "no panel for the ruling");
      // Hide the panel behind the ruling's editor: its page is gone, so it
      // cannot read the project afresh (clearing the edits) on the changes
      // these tests make; the forged page alone (ask) speaks for it.
      await vscode.window.showTextDocument(ruling, { viewColumn: vscode.ViewColumn.Active, preview: false });
    });
    after(async () => {
      await vscode.commands.executeCommand("workbench.action.closeAllEditors");
    });
    const ask = (raw: Record<string, unknown>) => gantry.panels.testRequest("ruling", "mobile-tab-bar", { ...raw, id: next++ });
    const amend = (summary: string) => amendOp("mobile-tab-bar", { ...emptyDraft(), summary, replaces: "none", by: "panel" }, localDate(new Date()));
    const edited = async (summary: string) => {
      const reply = await ask({ type: "edit", ops: [amend(summary)] });
      assert.equal(reply.ok, true, JSON.stringify(reply));
      return (reply as { value: { files: Record<string, string> } }).value.files;
    };
    const textOf = (path: string): string | null => (existsSync(fileIn(root, path).fsPath) ? readFileSync(fileIn(root, path).fsPath, "utf8") : null);

    it("keeps the first amendment through a failed write, and writes a landed one again until confirmed", async () => {
      assert.equal((await ask({ type: "readAll" })).ok, true);
      const disk = readFileSync(ruling.fsPath, "utf8");
      const first = await edited("First, whose write failed");
      // The write fails (its base is not what the editor holds): nothing is written.
      const failed = await ask({ type: "write", changes: first, base: Object.fromEntries(Object.keys(first).map((p) => [p, "stale"])) });
      assert.equal(failed.ok, false);
      assert.equal(readFileSync(ruling.fsPath, "utf8"), disk);
      // The next edit is made with the first laid over, as the page's files hold it.
      const second = await edited("Second, made before Save again");
      const both = { ...first, ...second };
      assert.ok(both[RULING]?.includes("First, whose write failed"), "the second edit dropped the first");
      const wrote = await ask({ type: "write", changes: both, base: Object.fromEntries(Object.keys(both).map((p) => [p, textOf(p)])) });
      assert.equal(wrote.ok, true, JSON.stringify(wrote));
      const text = readFileSync(ruling.fsPath, "utf8");
      assert.ok(text.includes("First, whose write failed") && text.includes("Second, made before Save again"), "an amendment is missing on disk");
      // Not confirmed (the stat after it failed): Save again writes the same text again.
      const now = (wrote as { value: Record<string, string> }).value;
      const again = await ask({ type: "write", changes: both, base: now });
      assert.equal(again.ok, true, JSON.stringify(again));
      // Confirmed: it is never written again.
      void gantry.panels.testRequest("ruling", "mobile-tab-bar", { type: "confirm" });
      const replay = await ask({ type: "write", changes: both, base: now });
      assert.equal(replay.ok, false);
      assert.match(replay.ok ? "" : replay.error, /not a change core worked out/);
    });

    it("puts back text the panel was given, and no other", async () => {
      assert.equal((await ask({ type: "readAll" })).ok, true);
      const disk = readFileSync(ruling.fsPath, "utf8");
      const made = await edited("To be undone");
      assert.equal((await ask({ type: "write", changes: made, base: Object.fromEntries(Object.keys(made).map((p) => [p, textOf(p)])) })).ok, true);
      void gantry.panels.testRequest("ruling", "mobile-tab-bar", { type: "confirm" });
      const forged = await ask({ type: "replay", texts: { [RULING]: `${disk}\nInjected by the page.\n` }, rebuild: true });
      assert.equal(forged.ok, false);
      assert.match(forged.ok ? "" : forged.error, /never held the text/);
      const back = await ask({ type: "replay", texts: { [RULING]: disk }, rebuild: true });
      assert.equal(back.ok, true, JSON.stringify(back));
      const { files: changes, unmade } = (back as { value: { files: Record<string, string>; unmade: string | null } }).value;
      assert.equal(unmade, null);
      const wrote = await ask({ type: "write", changes, base: Object.fromEntries(Object.keys(changes).map((p) => [p, textOf(p)])) });
      assert.equal(wrote.ok, true, JSON.stringify(wrote));
      assert.equal(readFileSync(ruling.fsPath, "utf8"), disk);
      assert.equal((await ask({ type: "readAll" })).ok, true);
    });

    it("runs a page's edits one at a time, each laid over the one before", async () => {
      assert.equal((await ask({ type: "readAll" })).ok, true);
      const [one, two] = await Promise.all([ask({ type: "edit", ops: [amend("Raced one")] }), ask({ type: "edit", ops: [amend("Raced two")] })]);
      assert.equal(one.ok, true, JSON.stringify(one));
      assert.equal(two.ok, true, JSON.stringify(two));
      const second = (two as { value: { files: Record<string, string> } }).value.files[RULING] ?? "";
      assert.ok(second.includes("Raced one") && second.includes("Raced two"), "the second edit was not worked out from the first");
      assert.equal((await ask({ type: "readAll" })).ok, true);
    });

    // The panel's refusal of a write over text written since its own.
    const CHANGED_SINCE = "a file the panel wrote has changed since, in the editor or on disk, so nothing was written; reload the panel.";

    // A file whose save fails (read-only on disk) takes the write in its
    // buffer, then the save throws: a write that landed part way.
    (process.platform === "win32" ? it.skip : it)("never writes a write that landed part way over text typed since it", async () => {
      assert.equal((await ask({ type: "readAll" })).ok, true);
      const made = await edited("Landed in the buffer, not saved");
      const doc = await vscode.workspace.openTextDocument(ruling);
      chmodSync(ruling.fsPath, 0o444);
      let failed: Awaited<ReturnType<typeof ask>>;
      try {
        failed = await ask({ type: "write", changes: made, base: Object.fromEntries(Object.keys(made).map((p) => [p, textOf(p)])) });
      } finally {
        chmodSync(ruling.fsPath, 0o644);
      }
      assert.equal(failed.ok, false, JSON.stringify(failed));
      assert.equal(failed.ok ? "" : failed.error, `${RULING} was changed but not saved.`);
      assert.equal(doc.getText(), made[RULING], "the write did not land in the buffer");
      // The user types into the buffer the write landed in.
      const typed = new vscode.WorkspaceEdit();
      typed.insert(ruling, doc.positionAt(doc.getText().length), "\nTyped after the write landed.\n");
      assert.ok(await vscode.workspace.applyEdit(typed));
      const mine = doc.getText();
      const retry = await ask({ type: "write", changes: made, base: { [RULING]: mine } });
      assert.equal(retry.ok, false);
      assert.equal(retry.ok ? "" : retry.error, CHANGED_SINCE);
      assert.equal(doc.getText(), mine);
      assert.ok(await doc.save());
    });

    it("saves again a write whose save changed the text (format on save)", async () => {
      assert.equal((await ask({ type: "readAll" })).ok, true);
      const made = await edited("Formatted on save");
      // A save participant, as a formatter or insertFinalNewline is, adds a line as the file saves.
      const FORMATTED = "<!-- formatted on save -->\n";
      const formatter = vscode.workspace.onWillSaveTextDocument((e) => {
        if (e.document.uri.toString() !== ruling.toString()) return;
        e.waitUntil(Promise.resolve([vscode.TextEdit.insert(e.document.positionAt(e.document.getText().length), FORMATTED)]));
      });
      let wrote: Awaited<ReturnType<typeof ask>>;
      try {
        wrote = await ask({ type: "write", changes: made, base: Object.fromEntries(Object.keys(made).map((p) => [p, textOf(p)])) });
      } finally {
        formatter.dispose();
      }
      assert.equal(wrote.ok, true, JSON.stringify(wrote));
      const now = (wrote as { value: Record<string, string> }).value;
      assert.equal(readFileSync(ruling.fsPath, "utf8"), `${made[RULING] ?? ""}${FORMATTED}`, "the save did not change the text");
      // Not confirmed (the stat after it failed), and no one else wrote it: Save again is taken.
      const again = await ask({ type: "write", changes: made, base: now });
      assert.equal(again.ok, true, JSON.stringify(again));
      assert.equal(readFileSync(ruling.fsPath, "utf8"), made[RULING]);
    });

    it("never writes a landed edit again over text typed since", async () => {
      assert.equal((await ask({ type: "readAll" })).ok, true);
      const made = await edited("Landed, then typed over");
      const wrote = await ask({ type: "write", changes: made, base: Object.fromEntries(Object.keys(made).map((p) => [p, textOf(p)])) });
      assert.equal(wrote.ok, true, JSON.stringify(wrote));
      // The user types into the file and saves, before the page confirms.
      const doc = await vscode.workspace.openTextDocument(ruling);
      const typed = new vscode.WorkspaceEdit();
      typed.insert(ruling, doc.positionAt(doc.getText().length), "\nTyped after the panel's write.\n");
      assert.ok(await vscode.workspace.applyEdit(typed));
      assert.ok(await doc.save());
      const mine = doc.getText();
      const replay = await ask({ type: "write", changes: made, base: { ...(wrote as { value: Record<string, string> }).value, [RULING]: mine } });
      assert.equal(replay.ok, false);
      assert.equal(replay.ok ? "" : replay.error, CHANGED_SINCE);
      assert.equal(doc.getText(), mine);
      assert.equal(readFileSync(ruling.fsPath, "utf8"), mine);
    });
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
