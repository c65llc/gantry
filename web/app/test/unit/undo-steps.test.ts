// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.

import { beforeEach, describe, expect, it } from "vitest";

import { blockedBy, checkShown, blockedNotice, createUndoSteps, keepsItsUndo, MAX_STEPS, menuTitle, RestoreOverChangedError, MERGE_MS, OwnFiles, saveAs, saveLabel, sides, textIn, undoKey } from "../../src/undo-steps.ts";
import type { Direction, Texts, UndoSteps } from "../../src/undo-steps.ts";

let clock = 0;
let steps: UndoSteps<string>;
beforeEach(() => {
  clock = 0;
  steps = createUndoSteps<string>({ now: () => clock, mergePlaces: (first, last) => `${first}>${last}` });
});

/** write lays texts over files, null deleting. */
function write(files: Record<string, string>, texts: Texts): Record<string, string> {
  return Object.fromEntries(Object.entries({ ...files, ...texts }).filter((e): e is [string, string] => e[1] !== null));
}

/** take takes the next step in dir over files, as an app does. */
function take(dir: Direction, files: Record<string, string>): Record<string, string> {
  const step = steps.next(dir);
  if (!step) throw new Error(`nothing to ${dir}`);
  expect(blockedBy(dir, step, files)).toBeNull();
  steps.took(dir, step);
  return write(files, sides(dir, step).to);
}

describe("the steps", () => {
  it("name what Undo and Redo would take", () => {
    expect([steps.canUndo.value, steps.canRedo.value, steps.undoLabel.value, steps.redoLabel.value]).toEqual([false, false, null, null]);
    steps.record({ label: "Rename Token", before: { a: "1" }, after: { a: "2" }, place: "x" });
    expect([steps.canUndo.value, steps.undoLabel.value]).toEqual([true, "Rename Token"]);
    take("undo", { a: "2" });
    expect([steps.canUndo.value, steps.canRedo.value, steps.redoLabel.value]).toEqual([false, true, "Rename Token"]);
  });

  it("keep only the paths a change altered, and record nothing for none", () => {
    expect(steps.record({ label: "Format Files", before: { a: "1" }, after: { a: "1" }, place: "x" })).toBeUndefined();
    const step = steps.record({ label: "Edit", before: { a: "1", b: "1" }, after: { a: "2", b: "1", c: "new" }, place: "x" });
    expect([step?.before, step?.after]).toEqual([{ a: "1", c: null }, { a: "2", c: "new" }]);
  });

  it("drop the oldest past the most kept", () => {
    for (let i = 0; i <= MAX_STEPS; i++) steps.record({ label: `${i}`, before: { a: `${i}` }, after: { a: `${i + 1}` }, place: "x" });
    expect(steps.undos.value).toHaveLength(MAX_STEPS);
    expect(steps.undos.value[0]?.label).toBe("1");
  });

  it("forget what could be redone once something new is done", () => {
    steps.record({ label: "One", before: { a: "1" }, after: { a: "2" }, place: "x" });
    take("undo", { a: "2" });
    steps.record({ label: "Two", before: { a: "1" }, after: { a: "3" }, place: "x" });
    expect(steps.canRedo.value).toBe(false);
  });

  it("clear, and drop one step while the ones under it stay", () => {
    steps.record({ label: "One", before: { a: "1" }, after: { a: "2" }, place: "x" });
    const two = steps.record({ label: "Two", before: { b: "1" }, after: { b: "2" }, place: "x" });
    if (two) steps.drop(two);
    expect(steps.undoLabel.value).toBe("One");
    steps.clear();
    expect(steps.canUndo.value).toBe(false);
  });
});

describe("a value nudged", () => {
  const nudge = (from: string, to: string, merge = "gap") => steps.record({ label: "Change Gap", before: { a: from }, after: { a: to }, place: to, merge });

  it("is one step while the nudges come quickly", () => {
    nudge("1", "2");
    clock += MERGE_MS;
    nudge("2", "3");
    clock += MERGE_MS;
    nudge("3", "4");
    expect(steps.undos.value).toHaveLength(1);
    expect(steps.next("undo")).toMatchObject({ before: { a: "1" }, after: { a: "4" }, place: "2>3>4" });
  });

  it("is a new step after a pause, for another value, after an undo, or over another change", () => {
    nudge("1", "2");
    clock += MERGE_MS + 1;
    nudge("2", "3");
    expect(steps.undos.value).toHaveLength(2);
    nudge("3", "4", "padding");
    expect(steps.undos.value).toHaveLength(3);
    take("undo", { a: "4" });
    nudge("3", "5");
    expect(steps.undos.value).toHaveLength(3);
    nudge("9", "10");
    expect(steps.undos.value).toHaveLength(4);
  });

  it("does not join a step that was undone and redone", () => {
    nudge("1", "2");
    take("redo", take("undo", { a: "2" }));
    nudge("2", "3");
    expect(steps.undos.value).toHaveLength(2);
  });

  it("leaves nothing to undo when it ends where it began", () => {
    nudge("1", "2");
    expect(nudge("2", "1")).toBeUndefined();
    expect(steps.canUndo.value).toBe(false);
  });

  it("keeps the first place when an app does not join places", () => {
    const plain = createUndoSteps<string>();
    plain.record({ label: "A", before: { a: "1" }, after: { a: "2" }, place: "first", merge: "k" });
    plain.record({ label: "A", before: { a: "2" }, after: { a: "3" }, place: "last", merge: "k" });
    expect(plain.next("undo")?.place).toBe("first");
  });
});

describe("another program's change", () => {
  const step = { before: { a: "1", "gen/a": "g1" }, after: { a: "2", "gen/a": "g2" } };
  const generated = (p: string) => p.startsWith("gen/");

  it("blocks only a step of the files it changed", () => {
    expect(blockedBy("undo", step, { a: "2", "gen/a": "g2", b: "theirs" })).toBeNull();
    expect(blockedBy("undo", step, { a: "theirs", "gen/a": "g2" })).toBe("a");
    expect(blockedBy("redo", step, { a: "1", "gen/a": "g1" })).toBeNull();
    expect(blockedBy("undo", step, { "gen/a": "g2" })).toBe("a");
  });

  it("to a generated file blocks nothing, unless the step is of generated files alone", () => {
    expect(blockedBy("undo", step, { a: "2", "gen/a": "theirs" })).toBe("gen/a");
    expect(blockedBy("undo", step, { a: "2", "gen/a": "theirs" }, generated)).toBeNull();
    expect(blockedBy("undo", { before: { "gen/a": "1" }, after: { "gen/a": "2" } }, { "gen/a": "3" }, generated)).toBe("gen/a");
  });

  it("is named, with where the older text is", () => {
    expect(blockedNotice("undo", "Rename Token", "tokens.yaml", true)).toBe("Can't undo Rename Token: tokens.yaml changed since. Nothing was written. View › History has the older version.");
    expect(blockedNotice("redo", "Edit", "a", false)).toContain("Can't redo Edit: a changed since.");
  });
});

it("random edits, all undone, give back every byte, and all redone give the last text", () => {
  // A small fixed generator, so a failure repeats.
  let seed = 20261223;
  const random = (n: number) => {
    seed = (Math.imul(seed, 1103515245) + 12345) & 0x7fffffff;
    return (seed >> 8) % n;
  };
  for (let round = 0; round < 50; round++) {
    steps.clear();
    const start: Record<string, string> = { a: "é\r\n", b: "", c: "x\n" };
    let files = start;
    for (let i = 0; i < 40; i++) {
      if (random(5) === 0 && steps.canUndo.value) files = take("undo", files);
      else if (random(5) === 0 && steps.canRedo.value) files = take("redo", files);
      else {
        const texts: Record<string, string | null> = {};
        for (let n = random(3); n >= 0; n--) texts[["a", "b", "c", "d", "e"][random(5)] as string] = random(4) === 0 ? null : `${round}.${i}.${random(3)}\n`;
        clock += random(2 * MERGE_MS);
        steps.record({ label: "Edit", before: files, after: texts, place: "", merge: random(2) === 0 ? "same" : undefined });
        files = write(files, texts);
      }
    }
    while (steps.canRedo.value) files = take("redo", files);
    const end = files;
    while (steps.canUndo.value) files = take("undo", files);
    expect(files).toEqual(start);
    while (steps.canRedo.value) files = take("redo", files);
    expect(files).toEqual(end);
  }
});

describe("the keys", () => {
  const press = (init: KeyboardEventInit, on: Element = document.body) => {
    let got: Direction | null = null;
    const hear = (e: Event) => { got = undoKey(e as KeyboardEvent); };
    document.addEventListener("keydown", hear);
    on.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, composed: true, cancelable: true, ...init }));
    document.removeEventListener("keydown", hear);
    return got;
  };
  const add = (html: string) => {
    document.body.innerHTML = html;
    return document.body.querySelector("[id=at]") as Element;
  };

  it("are Mod+Z, Mod+Shift+Z and Ctrl+Y", () => {
    expect(press({ key: "z", metaKey: true })).toBe("undo");
    expect(press({ key: "Z", ctrlKey: true, shiftKey: true })).toBe("redo");
    expect(press({ key: "y", ctrlKey: true })).toBe("redo");
    for (const init of [{ key: "z" }, { key: "y", metaKey: true }, { key: "z", metaKey: true, altKey: true }, { key: "z", metaKey: true, repeat: true }, { key: "x", metaKey: true }]) expect(press(init)).toBeNull();
  });

  it("are a text field's own, and not a checkbox's", () => {
    for (const html of ["<input id=at>", "<textarea id=at></textarea>", "<dialog><button id=at></button></dialog>", "<div contenteditable=true><b id=at></b></div>", "<select id=at></select>"]) {
      expect(press({ key: "z", metaKey: true }, add(html)), html).toBeNull();
    }
    for (const html of ["<input id=at type=checkbox>", "<input id=at type=range>", "<button id=at></button>"]) {
      expect(press({ key: "z", metaKey: true }, add(html)), html).toBe("undo");
    }
    expect(keepsItsUndo(null)).toBe(false);
  });
});

it("a change is named as it is asked for, not once it runs", async () => {
  const later = saveAs("Rename Token", () => {
    const label = saveLabel("Edit");
    return Promise.resolve().then(() => [label, saveLabel("Edit")]);
  });
  expect(saveLabel("Edit")).toBe("Edit");
  expect(await later).toEqual(["Rename Token", "Edit"]);
  expect(() => saveAs("A", () => { throw new Error("no"); })).toThrow("no");
  expect(saveAs("A", () => [saveAs("B", () => saveLabel("x")), saveLabel("x")])).toEqual(["B", "A"]);
});

it("the menu names the step", () => {
  expect([menuTitle("undo", "Rename Token"), menuTitle("redo", null)]).toEqual(["Undo Rename Token", "Redo"]);
});

describe("a file the app created", () => {
  it("is the app's to delete only while it holds what the app wrote", () => {
    const own = new OwnFiles();
    own.wrote({ old: "1" }, { old: "2", made: "a" });
    expect([own.has("old"), own.has("made")]).toEqual([false, true]);
    expect([own.made("old", "2"), own.made("made", "a"), own.made("made", "theirs"), own.made("made", null)]).toEqual([false, true, false, false]);
    own.wrote({ made: "a" }, { made: "b" });
    expect(own.made("made", "b")).toBe(true);
    own.wrote({ made: "b" }, { made: null });
    expect(own.has("made")).toBe(false);
    own.wrote({}, { made: "c" });
    own.clear();
    expect(own.has("made")).toBe(false);
  });
});

it("a file that is not there has no text", () => {
  expect([textIn({ a: "" }, "a"), textIn({}, "toString")]).toEqual(["", null]);
});

it("a restore is refused over a file that changed since it was shown", () => {
  expect(() => checkShown({ a: "1", b: "2", c: "3" }, { a: "1", b: "2" }, { a: "0", d: "0" })).not.toThrow();
  expect(() => checkShown({ a: "1", b: "9" }, { a: "1", b: "2" }, {})).toThrow("Not restored: b changed after you chose this.");
  expect(() => checkShown({ a: "1" }, { a: "1", b: "2" }, {})).toThrow(RestoreOverChangedError);
  // One that was not there when it was shown, and is now.
  expect(() => checkShown({ a: "1", d: "new" }, { a: "1" }, { d: "old" })).toThrow("Not restored: d changed");
});
