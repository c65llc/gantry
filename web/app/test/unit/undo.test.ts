// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Undo and Redo of saved edits (state.ts), their keys, notices and offers
// (undo.ts), the drafts taken back before them (drafts.ts), and what the
// desktop app's History is told of the project (record-files.ts).

import { effect } from "@preact/signals";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const RULING = "docs/design/rulings/tabs.md";
const DEFECT = "docs/design/defects/D-1.md";
const PASS = "docs/design/passes/001/pass.md";
const INDEX = "docs/design/generated/index.md";

// The page index is made of the ruling; a ruling that says "broken" does not lint, nor generate.
const core = vi.hoisted(() => {
  const page = (files: Record<string, string>) => `index of ${files["docs/design/rulings/tabs.md"] ?? "nothing"}`;
  return {
    edit: vi.fn(async (files: Record<string, string>, ops: { op: string; [key: string]: unknown }[]) => {
      const out: Record<string, string> = {};
      for (const op of ops) {
        if (op.op === "generate") {
          const now = { ...files, ...out };
          // As core's does, it says nothing of pages it can't make.
          if (now["docs/design/rulings/tabs.md"] !== "broken" && now["docs/design/generated/index.md"] !== page(now)) out["docs/design/generated/index.md"] = page(now);
        } else out[String(op["path"])] = String(op["text"]);
      }
      return { files: out, created: [], diagnostics: [] };
    }),
    lint: vi.fn(async (files: Record<string, string>) => ({
      diagnostics: files["docs/design/rulings/tabs.md"] === "broken"
        ? [{ severity: "error", file: "docs/design/rulings/tabs.md", message: "does not parse" }, { severity: "error", file: "docs/design/generated/index.md", message: "stale" }, { severity: "warning", file: "docs/design/rulings/tabs.md", message: "short" }]
        : [],
      tally: [], errors: 0, warnings: 0, infos: 0, passed: true,
    })),
    model: vi.fn(async (files: Record<string, string>) => {
      const held = (path: string, record: object) => (path in files ? [{ ...record, file: path }] : []);
      return {
        config: { content: "docs/design" },
        rulings: held("docs/design/rulings/tabs.md", { id: "tabs", status: files["docs/design/rulings/tabs.md"] === "open" ? "proposed" : "decided" }),
        defects: held("docs/design/defects/D-1.md", { id: "D-1" }),
        passes: held("docs/design/passes/001/pass.md", { id: "001" }),
        primers: [],
      };
    }),
    rules: vi.fn(async () => []),
    format: vi.fn(async () => ({ "docs/design/rulings/tabs.md": "formatted" })),
    generate: vi.fn(async (files: Record<string, string>) => {
      if (files["docs/design/rulings/tabs.md"] === "broken") throw new Error("does not parse");
      return { write: files["docs/design/generated/index.md"] === page(files) ? {} : { "docs/design/generated/index.md": page(files) }, remove: [] };
    }),
  };
});
vi.mock("../../src/core.ts", () => ({ getCore: () => core }));

import type { EditOp } from "@c65llc/gantry-core";
import { replayed } from "../../src/host/host.ts";

import { amendAsked, draftOf, keepDraft, rulingDraftKey } from "../../src/drafts.ts";
import { MemoryHost } from "../../src/host/memory.ts";
import { historyFiles, recordShowing } from "../../src/record-files.ts";
import { route } from "../../src/router.ts";
import { shellHost } from "../../src/shell-adapter.ts";
import { app } from "../../src/store.ts";
import { saveAs } from "../../src/undo-steps.ts";
import { canRedo, canUndo, insteadOfUndo, listenUndo, redo, stepNotice, undo, undoLabel } from "../../src/undo.ts";

const PROJECT = { "gantry.yaml": "version: 1\n", [RULING]: "1", [DEFECT]: "d", [PASS]: "p", [INDEX]: "index of 1", "app/page.ts": "code" };
let host: MemoryHost;

const put = (path: string, text: string, op = "amend") => app.apply([{ op, path, text } as unknown as EditOp]);

beforeEach(async () => {
  host = new MemoryHost(PROJECT, { name: "Example" });
  await app.open(host);
  route.value = { name: "ledger" };
});
afterEach(() => app.close());

it("takes a saved edit back with its generated pages, and makes it again", async () => {
  await put(RULING, "2");
  await saveAs("Agent Change", () => put(DEFECT, "d2", "edit-defect"));
  expect(undoLabel.value).toBe("Agent Change");
  expect(await undo()).toBe("saved");
  expect(app.notices.value).toBe("Undid Agent Change.");
  expect(stepNotice.value).toEqual({ notice: "Undid Agent Change.", offers: "redo" });
  expect(undoLabel.value).toBe("Amend Ruling");
  await undo();
  expect(app.files.value).toEqual(PROJECT);
  expect(await undo()).toBeNull();
  await redo();
  expect(app.files.value).toMatchObject({ [RULING]: "2", [INDEX]: "index of 2" });
  await redo();
  expect(app.files.value[DEFECT]).toBe("d2");
  expect(canRedo.value).toBe(false);
});

it("makes the pages from the records as they are now, not as they were when the step was made", async () => {
  // Another program changes a ruling, and generates nothing: before the step, which makes the page again, and after it.
  host.put(RULING, "5");
  await app.reload();
  await put(DEFECT, "d2", "edit-defect");
  expect(app.files.value[INDEX]).toBe("index of 5");
  host.put(RULING, "9");
  await app.reload();
  expect(await undo()).toBe("saved");
  expect(app.files.value).toMatchObject({ [RULING]: "9", [INDEX]: "index of 9" });
});

it("names an edit by what it does", async () => {
  await put(DEFECT, "2", "close");
  expect(undoLabel.value).toBe("Close Defect");
  await put(DEFECT, "3", "something-new");
  expect(undoLabel.value).toBe("Edit");
  await app.tidy("format");
  expect(undoLabel.value).toBe("Format Files");
});

it("deletes a record its edit made, while it holds what the app wrote", async () => {
  const made = "docs/design/rulings/made.md";
  await put(made, "new", "new-ruling");
  expect(await undo()).toBe("saved");
  expect(await host.stat(made)).toBeNull();
  await redo();
  host.put(made, "theirs");
  await app.reload();
  expect(await undo()).toBeNull();
  expect(app.notices.value).toBe(`Can't undo New Ruling: ${made} changed since. Nothing was written. Its older version is in git, if it was committed.`);
  expect(app.files.value[made]).toBe("theirs");
});

it("makes the pages again when another program made them since", async () => {
  await put(RULING, "2");
  host.put(INDEX, "their index");
  await app.reload();
  expect(await undo()).toBe("saved");
  expect(app.files.value).toEqual(PROJECT);
});

it("offers the amendment instead of undoing a ruling git has", async () => {
  await put(RULING, "2");
  await put(DEFECT, "d2", "edit-defect");
  const git: Record<string, "saved" | "changed"> = { [RULING]: "saved", [DEFECT]: "changed" };
  Object.assign(host, { gitHeld: async (path: string) => git[path] ?? "unknown" });
  expect(await undo()).toBe("saved");
  expect(await undo()).toBeNull();
  expect(app.notices.value).toBe(`Can't undo Amend Ruling: git already has ${RULING} as it is now. Change it with a new edit instead, so the record keeps both. Nothing was written.`);
  expect(app.files.value[RULING]).toBe("2");
  const offer = insteadOfUndo(app.gitHas.value?.path ?? "");
  expect(offer?.label).toBe("Amend Ruling");
  offer?.run();
  expect(amendAsked.value).toBe("tabs");
  expect(app.notices.value).toBeNull();
  expect(insteadOfUndo(DEFECT)?.label).toBe("Open Defect");
  expect(insteadOfUndo(PASS)?.label).toBe("Open Pass");
  expect(insteadOfUndo("gantry.yaml")).toBeNull();
  await put(RULING, "open");
  expect(insteadOfUndo(RULING)?.label).toBe("Open Ruling");
});

it("undoes when git cannot be asked", async () => {
  await put(RULING, "2");
  Object.assign(host, { gitHeld: () => Promise.reject(new Error("no git")) });
  expect(await undo()).toBe("saved");
});

it("says why when a host will not put a text back", async () => {
  await put(RULING, "2");
  Object.assign(host, { replay: () => Promise.reject(new Error("Not a text it knows.")) });
  expect(await undo()).toBeNull();
  expect(app.notices.value).toBe("Could not undo: Not a text it knows.");
  expect(canUndo.value).toBe(true);
});

it("takes back what is typed in the ruling showing first, one change at a time", async () => {
  await put(RULING, "2");
  const key = rulingDraftKey("amend", "tabs");
  route.value = { name: "ruling", id: "tabs" };
  vi.useFakeTimers({ now: 0, toFake: ["Date"] });
  keepDraft(key, { summary: "a", body: "" });
  keepDraft(key, { summary: "ab", body: "" });
  keepDraft(key, { summary: "ab", body: "b" });
  vi.useRealTimers();
  expect(undoLabel.value).toBe("Unsaved Change");
  await undo();
  expect(draftOf(key)).toEqual({ summary: "ab", body: "" });
  // Elsewhere the draft is not showing, so it is not what Undo takes.
  route.value = { name: "ledger" };
  expect(undoLabel.value).toBe("Amend Ruling");
  route.value = { name: "ruling", id: "tabs" };
  await undo();
  expect(draftOf(key)).toEqual({ summary: "a", body: "" });
  await undo();
  expect(draftOf(key)).toBeUndefined();
  expect(undoLabel.value).toBe("Amend Ruling");
});

it("goes back to the record the edit was made on", async () => {
  route.value = { name: "pass", id: "001" };
  await put(PASS, "p2", "edit-pass");
  route.value = { name: "ledger" };
  await undo();
  expect(location.hash).toBe("#/pass/001");
});

it("undoes and redoes from the keyboard, but not in a text field", async () => {
  await put(RULING, "2");
  const stop = listenUndo(document);
  const press = (target: EventTarget, shiftKey = false) => {
    const event = new KeyboardEvent("keydown", { key: "z", ctrlKey: true, shiftKey, bubbles: true, cancelable: true });
    target.dispatchEvent(event);
    return event.defaultPrevented;
  };
  const input = document.body.appendChild(document.createElement("input"));
  expect(press(input)).toBe(false);
  expect(press(document.body)).toBe(true);
  await vi.waitFor(() => expect(app.files.value[RULING]).toBe("1"));
  expect(press(document.body)).toBe(false);
  expect(press(document.body, true)).toBe(true);
  await vi.waitFor(() => expect(app.files.value[RULING]).toBe("2"));
  stop();
  expect(press(document.body)).toBe(false);
  input.remove();
});

it("has Undo and Redo in the project menu, by name", async () => {
  await put(RULING, "2");
  const find = (id: string) => shellHost.commands().find((c) => c.id === id);
  expect(find("undo-edit")).toMatchObject({ label: "Undo Amend Ruling", enabled: true });
  expect(find("redo-edit")).toMatchObject({ label: "Redo", enabled: false });
  find("undo-edit")?.run();
  await vi.waitFor(() => expect(find("redo-edit")).toMatchObject({ label: "Redo Amend Ruling", enabled: true }));
  find("redo-edit")?.run();
  await vi.waitFor(() => expect(app.files.value[RULING]).toBe("2"));
});

it("tells History of the files people write, and the record showing", async () => {
  expect(Object.keys(historyFiles()).sort()).toEqual([DEFECT, PASS, RULING, "gantry.yaml"].sort());
  expect(recordShowing.value).toBeNull();
  route.value = { name: "defects", query: { focus: "D-1" } };
  expect(shellHost.history.record()).toEqual({ name: "D-1", files: [DEFECT] });
  route.value = { name: "pass", id: "001" };
  expect(recordShowing.value).toEqual({ name: "001", files: [PASS] });
  route.value = { name: "ruling", id: "gone" };
  expect(recordShowing.value).toBeNull();
});

it("tells History of a project's own records as soon as it is read, before it is modelled", async () => {
  const seen: string[][] = [];
  const stop = effect(() => {
    if (app.host.value?.name === "Other") seen.push(Object.keys(historyFiles()).sort());
  });
  const files = { "gantry.yaml": "content: records\n", "records/rulings/a.md": "a", "records/generated/index.md": "i" };
  const scope = () => Promise.resolve({ content: "records", read: Object.keys(files), heads: [] });
  await app.open(new MemoryHost(files, { name: "Other", scope }));
  stop();
  expect(seen[0]).toEqual(["gantry.yaml", "records/rulings/a.md"]);
});

it("refuses to restore gantry.yaml, which the desktop app doesn't write, before anything is changed", async () => {
  const before = app.files.value;
  const older = { "gantry.yaml": "version: 1\ncontent: docs/design\n", [DEFECT]: "older" };
  expect(await shellHost.history.restore("Restore Version", older, app.files.value)).toMatch(/^Not restored: .*gantry\.yaml/);
  expect(app.files.value).toBe(before);
  expect(canUndo.value).toBe(false);
  expect(app.dirty.value.size).toBe(0);
  host.content = ".";
  expect(await shellHost.history.restore("Restore Version", older, app.files.value)).toBeNull();
});

it("deletes the generated pages a restore makes obsolete, not one obsolete before", async () => {
  const [OLD, PAGE] = ["docs/design/generated/old.md", "docs/design/generated/tabs.md"];
  const generate = async (files: Record<string, string>) => {
    if (files[RULING] === "broken") throw new Error("does not parse");
    return { write: {}, remove: [OLD, ...(files[RULING] === "2" ? [] : [PAGE])].filter((p) => p in files) };
  };
  const files = { ...PROJECT, [RULING]: "2", [OLD]: "old", [PAGE]: "page" };
  expect(await replayed({ generate }, files, { [RULING]: "1" }, true, "docs/design")).toEqual({ files: { [RULING]: "1", [PAGE]: null }, unmade: null });
  // What was obsolete in files with load errors can't be told, so none is deleted.
  expect(await replayed({ generate }, { ...files, [RULING]: "broken" }, { [RULING]: "1" }, true, "docs/design")).toEqual({ files: { [RULING]: "1" }, unmade: null });
});

it("restores nothing over a file an edit queued ahead of it changed", async () => {
  const shown = app.files.value;
  const ahead = saveAs("Edit", () => put(RULING, "2"));
  await expect(app.applyRestore({ [RULING]: "0" }, shown)).rejects.toThrow(`Not restored: ${RULING} changed`);
  expect(await ahead).toBe("saved");
  expect(app.files.value[RULING]).toBe("2");
  expect(await app.applyRestore({ [RULING]: "0" }, app.files.value)).toBe("saved");
});

it("restores older texts as a step, and says what they would bring", async () => {
  const { problems, restore } = shellHost.history;
  expect(await problems({ [RULING]: "broken" })).toEqual([`${RULING}: does not parse`]);
  expect(await problems({ [RULING]: "0" })).toEqual([]);
  Object.assign(host, { gitHeld: async () => "saved" });
  expect(await problems({ [RULING]: "0" })).toEqual([`${RULING}: git already has this as it is now. A new edit keeps both; restoring rewrites the record.`]);
  Object.assign(host, { gitHeld: async () => "changed" });
  expect(await restore("Restore tabs", { [RULING]: "0" }, app.files.value)).toBeNull();
  expect(app.files.value).toMatchObject({ [RULING]: "0", [INDEX]: "index of 0" });
  expect(undoLabel.value).toBe("Restore tabs");
  await undo();
  expect(app.files.value).toEqual(PROJECT);
  // Records no page can be made from are put back all the same.
  expect(await restore("Restore tabs", { [RULING]: "broken" }, app.files.value)).toBeNull();
  expect(app.files.value).toMatchObject({ [RULING]: "broken", [INDEX]: "index of 1" });
  const unmade = "The generated pages were left as they were: does not parse. Fix that, then choose Generate Pages.";
  expect(app.notices.value).toBe(`Restored. ${unmade}`);
  await saveAs("Edit Both", () => put(RULING, "2"));
  expect(await undo()).toBe("saved");
  expect(app.files.value).toMatchObject({ [RULING]: "broken", [INDEX]: "index of 2" });
  expect(app.notices.value).toBe(`Undid Edit Both. ${unmade}`);
  host.failWrites("Disk full.");
  expect(await restore("Restore tabs", { [RULING]: "0" }, app.files.value)).toMatch(/^Not saved: Disk full\./);
});

it("starts another project with no steps", async () => {
  await put(RULING, "2");
  await app.open(new MemoryHost(PROJECT, { name: "Other" }));
  expect(canUndo.value).toBe(false);
});
