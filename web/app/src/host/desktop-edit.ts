// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// Undo and redo in the desktop app. The native menu's Edit → Undo and
// Redo are the app's own items (menu.rs), not the OS's predefined ones,
// which on macOS send the window a native `undo:` the page never sees, so
// Cmd+Z outside a text field could not reach the app. They send the
// page menu-undo and menu-redo instead, and the page decides.
//
// A key press may reach the page as a keydown, the menu as its accelerator,
// or both: which depends on the OS and its web view (WKWebView offers the
// page a Cmd key first and gives it to the menu only if the page did not
// handle it; GTK runs a window's accelerators before the focused widget
// sees the key; WebView2 may do either). So nothing here depends on which,
// and every route ends in the page's own undo:
//
// - A keydown the page sees is the page's, as in the browser: the view's
//   own undo keys or CodeMirror handle it, and a text field they leave
//   alone gets its own undo here (execCommand), the native one prevented,
//   so the web view's own and the menu's cannot add a second. Each such
//   press is prevented, which on macOS keeps it from the menu too.
// - A menu-undo or menu-redo with no such press (a click on the menu, or
//   an accelerator the page never saw as a key) is pressed for the page: a
//   synthetic Cmd/Ctrl+Z (or redo key) at the focused element (inside the
//   Source tab's shadow root, where CodeMirror lives) runs the same
//   handlers a real press would, focus restoring included, and a text field
//   none of them handled gets execCommand.
// - One press seen both ways counts once: a menu event within SAME_PRESS_MS
//   of a keydown for the same step is that keydown's, and dropped; a
//   keydown within SAME_PRESS_MS of a menu event that already acted is
//   that event's, and stopped before any handler sees it. Pairs are taken
//   one for one, so a key held down (a keydown and a menu event per repeat)
//   still undoes once per repeat.
//
// Loaded only by the desktop entry (src/desktop.tsx).

/** The desktop app's events, as Tauri's listen gives them. */
export interface Events {
  listen(event: string, handler: (e: { payload: unknown }) => void): Promise<unknown>;
}

/** The events menu.rs sends for Edit → Undo and Redo. */
export const MENU_UNDO = "menu-undo";
export const MENU_REDO = "menu-redo";

export type EditStep = "undo" | "redo";

/**
 * How close a keydown and a menu event must be to be one press. The two
 * come from one key event, milliseconds apart; a menu opened and clicked
 * by hand takes far longer.
 */
export const SAME_PRESS_MS = 300;

/** The input types whose text has an undo of its own. */
const TEXT_INPUTS = new Set(["text", "search", "url", "tel", "email", "password", "number"]);

/** isTextField reports whether el is a field with its own text undo: a text input, a textarea, or editable content (CodeMirror's). */
export function isTextField(el: unknown): boolean {
  if (!(el instanceof Element)) return false;
  if (el instanceof HTMLTextAreaElement) return true;
  if (el instanceof HTMLInputElement) return TEXT_INPUTS.has(el.type);
  return el.closest('[contenteditable]:not([contenteditable="false"])') !== null;
}

/**
 * deepestFocus is the element with focus, inside any open shadow roots: the
 * Source tab's CodeMirror lives in one (screens/codemirror.ts mount), where
 * the document's activeElement is only the host. The body when nothing has
 * focus.
 */
export function deepestFocus(doc: Document): Element {
  let el: Element = doc.activeElement ?? doc.body;
  while (el.shadowRoot?.activeElement) el = el.shadowRoot.activeElement;
  return el;
}

/** editShortcut says what a key press asks for: Mod+Z undo, Mod+Shift+Z or Ctrl+Y redo (undo-steps.ts undoKey's keys, whatever has focus). */
export function editShortcut(e: KeyboardEvent): EditStep | null {
  if (!(e.metaKey || e.ctrlKey) || e.altKey) return null;
  const key = e.key.toLowerCase();
  if (key === "z") return e.shiftKey ? "redo" : "undo";
  if (key === "y" && e.ctrlKey && !e.shiftKey) return "redo";
  return null;
}

export interface EditDeps {
  /** The text field's own undo or redo: document.execCommand in the app. */
  execCommand(step: EditStep): void;
  /** A clock in milliseconds: performance.now in the app. */
  now(): number;
  /** Whether the platform's Mod is Cmd (macOS), for the presses made for the menu. */
  mac: boolean;
}

interface Mark {
  step: EditStep;
  at: number;
}

/** take removes and reports the oldest mark for step, if any. */
function take(marks: Mark[], step: EditStep): boolean {
  const i = marks.findIndex((m) => m.step === step);
  if (i < 0) return false;
  marks.splice(i, 1);
  return true;
}

/** DesktopEdits routes the undo and redo keys and the menu's Undo and Redo, each press once. */
export class DesktopEdits {
  readonly #deps: EditDeps;
  /** Key presses the page saw, not yet matched with a menu event. */
  readonly #pressed: Mark[] = [];
  /** Menu events that acted, not yet matched with a key press. */
  readonly #menued: Mark[] = [];
  /** The presses made for the menu, which the listeners pass over. */
  readonly #made = new WeakSet<Event>();

  constructor(deps: EditDeps) {
    this.#deps = deps;
  }

  #prune(now: number): void {
    for (const marks of [this.#pressed, this.#menued]) {
      while (marks.length > 0 && now - (marks[0]?.at ?? now) > SAME_PRESS_MS) marks.shift();
    }
  }

  /** keyFirst runs before every other keydown handler (window, capture). */
  keyFirst(e: KeyboardEvent): void {
    if (this.#made.has(e)) return;
    const step = editShortcut(e);
    if (!step) return;
    const now = this.#deps.now();
    this.#prune(now);
    if (take(this.#menued, step)) {
      // The menu already did this press.
      e.preventDefault();
      e.stopImmediatePropagation();
      return;
    }
    this.#pressed.push({ step, at: now });
  }

  /** keyLast runs after every other keydown handler (window, bubble). */
  keyLast(e: KeyboardEvent): void {
    if (this.#made.has(e)) return;
    const step = editShortcut(e);
    if (!step) return;
    // The element pressed in, inside a shadow root too (the event's target is retargeted to its host).
    if (!e.defaultPrevented && isTextField(e.composedPath()[0] ?? e.target)) this.#deps.execCommand(step);
    e.preventDefault();
  }

  /** menu runs a menu-undo or menu-redo: the page's own press, unless it already had it. */
  menu(step: EditStep, doc: Document): void {
    const now = this.#deps.now();
    this.#prune(now);
    if (take(this.#pressed, step)) return;
    this.#menued.push({ step, at: now });
    const target = deepestFocus(doc);
    const press = this.#press(step);
    this.#made.add(press);
    const handled = !target.dispatchEvent(press);
    if (!handled && isTextField(target)) this.#deps.execCommand(step);
  }

  /** press is the keydown a real press of step makes on this platform (CodeMirror reads keyCode too). */
  #press(step: EditStep): KeyboardEvent {
    const mac = this.#deps.mac;
    const [key, keyCode, shiftKey] = step === "undo" ? ["z", 90, false] : mac ? ["Z", 90, true] : ["y", 89, false];
    const press = new KeyboardEvent("keydown", { key, code: `Key${key.toUpperCase()}`, metaKey: mac, ctrlKey: !mac, shiftKey, bubbles: true, cancelable: true, composed: true });
    Object.defineProperty(press, "keyCode", { value: keyCode });
    return press;
  }

  /** listen hears the keys on win, first and last; it returns the call that stops. */
  listen(win: Window): () => void {
    const first = (e: KeyboardEvent) => this.keyFirst(e);
    const last = (e: KeyboardEvent) => this.keyLast(e);
    win.addEventListener("keydown", first, true);
    win.addEventListener("keydown", last);
    return () => {
      win.removeEventListener("keydown", first, true);
      win.removeEventListener("keydown", last);
    };
  }
}

/** onMenuEdit runs edits.menu for each menu-undo and menu-redo. */
export async function onMenuEdit(events: Events, edits: DesktopEdits, doc: Document): Promise<void> {
  await events.listen(MENU_UNDO, () => edits.menu("undo", doc));
  await events.listen(MENU_REDO, () => edits.menu("redo", doc));
}
