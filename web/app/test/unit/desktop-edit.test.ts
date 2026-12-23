// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The desktop app's undo and redo, from the keys and from the native
// menu's Edit → Undo and Redo (menu-undo, menu-redo), whichever of the two
// the OS delivers, or both: each press undoes once, a text field's own undo
// stays the field's, and everything else is the screen view's.

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { deepestFocus, DesktopEdits, editShortcut, isTextField, MENU_REDO, MENU_UNDO, onMenuEdit, SAME_PRESS_MS } from "../../src/host/desktop-edit.ts";
import type { EditStep, Events } from "../../src/host/desktop-edit.ts";

/** A page with the screen view (whose keydown handler undoes, as Screens.tsx undoKeys), a text field, and a CodeMirror-like editor that keeps its own undo. */
function page() {
  document.body.innerHTML = `
    <div class="screens" tabindex="-1">
      <div class="canvas__layer" tabindex="0"></div>
      <input type="text" />
      <input type="checkbox" />
      <textarea></textarea>
      <dialog open><button type="button">Cancel</button></dialog>
    </div>
    <div class="cm-content" contenteditable="true"><span>line</span></div>`;
  const q = <T extends Element>(sel: string) => document.querySelector<T>(sel) as T;
  const view: { step: EditStep; repeat: boolean }[] = [];
  const editor: EditStep[] = [];
  // Screens.tsx's undoKeys: not in a text field or a dialog, not a press already handled.
  q<HTMLElement>(".screens").addEventListener("keydown", (e) => {
    const step = editShortcut(e);
    if (!step || e.defaultPrevented) return;
    if (e.target instanceof Element && e.target.closest("input, textarea, select, [contenteditable], dialog")) return;
    e.preventDefault();
    view.push({ step, repeat: e.repeat });
  });
  // CodeMirror's history keymap: Mod-z, Mod-y (Mod-Shift-z on macOS), preventing what it runs.
  q<HTMLElement>(".cm-content").addEventListener("keydown", (e) => {
    const step = editShortcut(e);
    if (!step) return;
    e.preventDefault();
    editor.push(step);
  });
  return {
    canvas: q<HTMLElement>(".canvas__layer"),
    input: q<HTMLInputElement>('input[type="text"]'),
    checkbox: q<HTMLInputElement>('input[type="checkbox"]'),
    textarea: q<HTMLTextAreaElement>("textarea"),
    dialogButton: q<HTMLButtonElement>("dialog button"),
    cm: q<HTMLElement>(".cm-content"),
    cmLine: q<HTMLElement>(".cm-content span"),
    view,
    editor,
  };
}

let stop: () => void = () => undefined;
let clock = 0;
let fieldSteps: EditStep[] = [];
let edits: DesktopEdits;

function setUp(mac = true) {
  stop();
  clock = 1000;
  fieldSteps = [];
  edits = new DesktopEdits({ execCommand: (step) => fieldSteps.push(step), now: () => clock, mac });
  stop = edits.listen(window);
}

beforeEach(() => setUp());
afterEach(() => {
  stop();
  document.body.innerHTML = "";
});

/** press is a real key press at el: Mod+Z, or Mod+Shift+Z for redo. It returns the event, to see whether it was prevented. */
function press(el: HTMLElement, step: EditStep, opts: { repeat?: boolean } = {}): KeyboardEvent {
  el.focus();
  const e = new KeyboardEvent("keydown", { key: step === "undo" ? "z" : "Z", metaKey: true, shiftKey: step === "redo", repeat: opts.repeat ?? false, bubbles: true, cancelable: true, composed: true });
  el.dispatchEvent(e);
  return e;
}

describe("the undo keys in the desktop app", () => {
  it("outside a text field, a press is the screen view's, once, even when the menu hears it too", () => {
    const p = page();
    const e = press(p.canvas, "undo");
    expect(p.view).toEqual([{ step: "undo", repeat: false }]);
    expect(e.defaultPrevented).toBe(true);
    // The same press, as the menu's accelerator (WebView2, GTK): no second undo.
    clock += 20;
    edits.menu("undo", document);
    expect(p.view).toHaveLength(1);
    expect(fieldSteps).toEqual([]);
  });

  it("in a text field, a press is the field's own undo, once, the native one prevented", () => {
    const p = page();
    for (const field of [p.input, p.textarea]) {
      fieldSteps = [];
      const e = press(field, "undo");
      expect(fieldSteps).toEqual(["undo"]);
      expect(e.defaultPrevented).toBe(true);
      clock += 20;
      edits.menu("undo", document);
      expect(fieldSteps).toEqual(["undo"]);
      clock += 1000;
    }
    expect(p.view).toEqual([]);
  });

  it("an editor that keeps its own undo (CodeMirror) gets the press alone", () => {
    const p = page();
    press(p.cm, "redo");
    expect(p.editor).toEqual(["redo"]);
    expect(fieldSteps).toEqual([]);
    clock += 20;
    edits.menu("redo", document);
    expect(p.editor).toEqual(["redo"]);
    expect(fieldSteps).toEqual([]);
  });

  it("every undo press is prevented, so on macOS the menu's accelerator never also takes it", () => {
    const p = page();
    for (const el of [p.canvas, p.checkbox, p.dialogButton, p.input, p.cm]) {
      expect(press(el, "undo").defaultPrevented).toBe(true);
      clock += 1000;
    }
    // Other keys are left alone.
    p.canvas.focus();
    const other = new KeyboardEvent("keydown", { key: "c", metaKey: true, bubbles: true, cancelable: true });
    p.canvas.dispatchEvent(other);
    expect(other.defaultPrevented).toBe(false);
  });

  it("a key held down undoes in the view as in the browser, and its menu events add nothing", () => {
    const p = page();
    press(p.canvas, "undo");
    for (let i = 0; i < 3; i++) {
      clock += 30;
      press(p.canvas, "undo", { repeat: true });
    }
    for (let i = 0; i < 4; i++) {
      clock += 5;
      edits.menu("undo", document);
    }
    expect(p.view.map((v) => v.step)).toEqual(["undo", "undo", "undo", "undo"]);
    expect(fieldSteps).toEqual([]);
  });
});

describe("the menu's Undo and Redo in the desktop app", () => {
  it("with the canvas focused, the menu presses the keys for the view", () => {
    const p = page();
    p.canvas.focus();
    edits.menu("undo", document);
    edits.menu("redo", document);
    expect(p.view).toEqual([
      { step: "undo", repeat: false },
      { step: "redo", repeat: false },
    ]);
    expect(fieldSteps).toEqual([]);
  });

  it("with nothing focused, the menu's press reaches the page (Screens hears the body too)", () => {
    page();
    let heard: EditStep | null = null;
    const onBody = (e: KeyboardEvent) => {
      if (e.target === document.body) heard = editShortcut(e);
    };
    document.addEventListener("keydown", onBody);
    (document.activeElement as HTMLElement | null)?.blur();
    edits.menu("undo", document);
    document.removeEventListener("keydown", onBody);
    expect(heard).toBe("undo");
  });

  it("with a text field focused, the menu undoes the field, not the view", () => {
    const p = page();
    p.input.focus();
    edits.menu("undo", document);
    p.textarea.focus();
    edits.menu("redo", document);
    expect(fieldSteps).toEqual(["undo", "redo"]);
    expect(p.view).toEqual([]);
  });

  it("with CodeMirror focused, the menu's press runs CodeMirror's own keymap", () => {
    const p = page();
    p.cm.focus();
    edits.menu("undo", document);
    edits.menu("redo", document);
    expect(p.editor).toEqual(["undo", "redo"]);
    expect(fieldSteps).toEqual([]);
  });

  /**
   * The Source tab mounts CodeMirror in an open shadow root on a host div
   * (screens/codemirror.ts mount): the document's activeElement is the host,
   * and a press there reaches the screen view retargeted to the host.
   */
  function shadowEditor(p: ReturnType<typeof page>) {
    const host = document.createElement("div");
    host.className = "source-editor";
    document.querySelector(".screens")?.append(host);
    const root = host.attachShadow({ mode: "open" });
    root.innerHTML = '<div class="cm-editor"><div class="cm-content" contenteditable="true" tabindex="0"><span>line</span></div></div>';
    const content = root.querySelector<HTMLElement>(".cm-content") as HTMLElement;
    content.addEventListener("keydown", (e) => {
      const step = editShortcut(e);
      if (!step) return;
      e.preventDefault();
      p.editor.push(step);
    });
    return { host, content };
  }

  it("with the Source tab's CodeMirror focused (in a shadow root), the menu's press reaches CodeMirror, not the view", () => {
    const p = page();
    const { host, content } = shadowEditor(p);
    content.focus();
    expect(document.activeElement).toBe(host);
    expect(deepestFocus(document)).toBe(content);
    edits.menu("undo", document);
    edits.menu("redo", document);
    expect(p.editor).toEqual(["undo", "redo"]);
    expect(p.view).toEqual([]);
    expect(fieldSteps).toEqual([]);
  });

  it("a press in the shadow-root editor is CodeMirror's alone, and its menu event adds nothing", () => {
    const p = page();
    const { content } = shadowEditor(p);
    const e = press(content, "undo");
    expect(e.defaultPrevented).toBe(true);
    clock += 20;
    edits.menu("undo", document);
    expect(p.editor).toEqual(["undo"]);
    expect(p.view).toEqual([]);
    expect(fieldSteps).toEqual([]);
  });

  it("a text field in a shadow root gets its own undo from the keys and the menu", () => {
    page();
    const host = document.createElement("div");
    document.body.append(host);
    const input = document.createElement("input");
    host.attachShadow({ mode: "open" }).append(input);
    press(input, "undo");
    expect(fieldSteps).toEqual(["undo"]);
    clock += 1000;
    input.focus();
    edits.menu("redo", document);
    expect(fieldSteps).toEqual(["undo", "redo"]);
  });

  it("with a dialog's button focused, the menu undoes nothing, as the keys do there", () => {
    const p = page();
    p.dialogButton.focus();
    edits.menu("undo", document);
    expect(p.view).toEqual([]);
    expect(fieldSteps).toEqual([]);
  });

  it("when the menu hears a press before the page does, the page's keydown is stopped: one undo", () => {
    const p = page();
    p.canvas.focus();
    edits.menu("undo", document);
    clock += 15;
    const e = press(p.canvas, "undo");
    expect(e.defaultPrevented).toBe(true);
    expect(p.view).toHaveLength(1);
    // The same for a text field.
    clock += 1000;
    p.input.focus();
    edits.menu("undo", document);
    clock += 15;
    press(p.input, "undo");
    expect(fieldSteps).toEqual(["undo"]);
  });

  it("a menu click long after a key press is its own undo", () => {
    const p = page();
    press(p.canvas, "undo");
    clock += SAME_PRESS_MS + 1;
    edits.menu("undo", document);
    expect(p.view).toHaveLength(2);
  });

  it("a press and a menu event for different steps are not one press", () => {
    const p = page();
    press(p.canvas, "undo");
    clock += 10;
    edits.menu("redo", document);
    expect(p.view.map((v) => v.step)).toEqual(["undo", "redo"]);
  });

  it("the menu's presses are the platform's own keys", () => {
    for (const mac of [true, false]) {
      setUp(mac);
      const seen: KeyboardEvent[] = [];
      document.body.innerHTML = '<div tabindex="0"></div>';
      const el = document.querySelector<HTMLElement>("div") as HTMLElement;
      el.addEventListener("keydown", (e) => seen.push(e));
      el.focus();
      edits.menu("undo", document);
      edits.menu("redo", document);
      const shape = (e: KeyboardEvent) => ({ key: e.key, keyCode: e.keyCode, meta: e.metaKey, ctrl: e.ctrlKey, shift: e.shiftKey, step: editShortcut(e) });
      expect(seen.map(shape)).toEqual(
        mac
          ? [
              { key: "z", keyCode: 90, meta: true, ctrl: false, shift: false, step: "undo" },
              { key: "Z", keyCode: 90, meta: true, ctrl: false, shift: true, step: "redo" },
            ]
          : [
              { key: "z", keyCode: 90, meta: false, ctrl: true, shift: false, step: "undo" },
              { key: "y", keyCode: 89, meta: false, ctrl: true, shift: false, step: "redo" },
            ],
      );
    }
  });

  it("menu-undo and menu-redo reach the router", async () => {
    const p = page();
    const handlers = new Map<string, () => void>();
    const events: Events = {
      listen: (event, handler) => {
        handlers.set(event, () => handler({ payload: null }));
        return Promise.resolve();
      },
    };
    await onMenuEdit(events, edits, document);
    expect([...handlers.keys()]).toEqual([MENU_UNDO, MENU_REDO]);
    expect([MENU_UNDO, MENU_REDO]).toEqual(["menu-undo", "menu-redo"]);
    p.canvas.focus();
    handlers.get(MENU_UNDO)?.();
    handlers.get(MENU_REDO)?.();
    expect(p.view.map((v) => v.step)).toEqual(["undo", "redo"]);
  });
});

describe("editShortcut and isTextField", () => {
  it("reads Mod+Z, Mod+Shift+Z and Ctrl+Y, and nothing with Alt", () => {
    const k = (init: KeyboardEventInit) => editShortcut(new KeyboardEvent("keydown", init));
    expect(k({ key: "z", metaKey: true })).toBe("undo");
    expect(k({ key: "z", ctrlKey: true })).toBe("undo");
    expect(k({ key: "Z", metaKey: true, shiftKey: true })).toBe("redo");
    expect(k({ key: "y", ctrlKey: true })).toBe("redo");
    expect(k({ key: "y", metaKey: true })).toBeNull();
    expect(k({ key: "z", metaKey: true, altKey: true })).toBeNull();
    expect(k({ key: "z" })).toBeNull();
  });

  it("finds the fields with a text undo of their own", () => {
    const p = page();
    expect([p.input, p.textarea, p.cm, p.cmLine].map(isTextField)).toEqual([true, true, true, true]);
    expect([p.checkbox, p.canvas, p.dialogButton, document.body, null].map(isTextField)).toEqual([false, false, false, false, false]);
    p.cm.setAttribute("contenteditable", "false");
    expect(isTextField(p.cmLine)).toBe(false);
  });
});
