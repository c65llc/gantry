// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The questions the commands ask and the messages they show, behind an
// interface the integration tests script, and windowUi, the one over
// vscode.window. Text from the model, the CLI or an error can hold
// [text](command:…), which a notification would render as a live link:
// windowUi shows every message through plain, which breaks the link, and
// writes the whole text to the Gantry output channel.

import * as vscode from "vscode";

/** The most characters a notification shows of a message. */
export const MAX_SHOWN = 1500;

/**
 * plain is s as a notification can show it with no link in it, cut to max
 * characters with "…". VS Code links "[text](target)" in a notification
 * only when "](" is written together, so a space is put between every "]"
 * and "(", which leaves the words as they were.
 */
export function plain(s: string, max = MAX_SHOWN): string {
  const unlinked = s.replace(/\]\(/g, "] (");
  return unlinked.length <= max ? unlinked : `${unlinked.slice(0, max - 1)}…`;
}

/** One choice in a quick pick, carrying the value it stands for. */
export interface Choice<T = string> extends vscode.QuickPickItem {
  value: T;
}

export interface PickOptions {
  title: string;
  placeHolder?: string;
}

export interface InputOptions {
  title: string;
  prompt: string;
  value?: string;
  /** An error message for a value that will not do, or undefined. */
  validate?: (value: string) => string | undefined;
}

/** The editor's dialogs, as the commands use them. */
export interface Ui {
  /** pickOne is the choice picked, or undefined when the pick was dismissed. */
  pickOne<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T> | undefined>;
  /**
   * pickMany is the choices picked, in the order they were picked (items
   * marked picked come first), or undefined when the pick was dismissed.
   */
  pickMany<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T>[] | undefined>;
  input(opts: InputOptions): Promise<string | undefined>;
  /** confirm asks, modally, whether to apply; true is Apply. */
  confirm(message: string, detail: string): Promise<boolean>;
  /** chooseFile asks for one file, starting in dir. */
  chooseFile(dir: vscode.Uri, title: string): Promise<vscode.Uri | undefined>;
  info(message: string): void;
  /** error shows message with actions as buttons, and resolves with the one clicked. */
  error(message: string, ...actions: string[]): Promise<string | undefined>;
}

/** Where windowUi writes each message whole: the Gantry output channel. */
export type Output = Pick<vscode.OutputChannel, "appendLine" | "show">;

/** The button that shows a message's whole text in the output channel. */
export const SHOW_OUTPUT = "Show output";

/**
 * windowUi is the Ui of vscode.window. A notification renders
 * [text](command:…) as a live link, so every message, and the confirmation's
 * detail, is shown through plain; each message is also written whole to
 * output. An error always offers SHOW_OUTPUT; a message plain cut short
 * offers it too.
 */
export function windowUi(output: Output): Ui {
  const notify = async (
    show: (message: string, ...items: string[]) => Thenable<string | undefined>,
    message: string,
    actions: string[],
    always: boolean,
  ): Promise<string | undefined> => {
    output.appendLine(message);
    const text = plain(message);
    const offer = always || text !== plain(message, Infinity) ? [SHOW_OUTPUT] : [];
    const picked = await show(text, ...actions, ...offer);
    if (picked === SHOW_OUTPUT) {
      output.show(true);
      return undefined;
    }
    return picked;
  };
  return {
    pickOne: async (items, opts) =>
      vscode.window.showQuickPick(items, { title: opts.title, ignoreFocusOut: true, ...(opts.placeHolder ? { placeHolder: opts.placeHolder } : {}) }),
    pickMany: (items, opts) => pickInOrder(items, opts),
    input: async (opts) =>
      vscode.window.showInputBox({
        title: opts.title,
        prompt: opts.prompt,
        ignoreFocusOut: true,
        ...(opts.value !== undefined ? { value: opts.value } : {}),
        ...(opts.validate ? { validateInput: opts.validate } : {}),
      }),
    confirm: async (message, detail) => {
      output.appendLine(`${message}\n${detail}`);
      return (await vscode.window.showInformationMessage(plain(message), { modal: true, detail: plain(detail) }, "Apply")) === "Apply";
    },
    chooseFile: async (dir, title) =>
      (await vscode.window.showOpenDialog({ defaultUri: dir, canSelectMany: false, canSelectFolders: false, title }))?.[0],
    info: (message) => void notify((m, ...i) => vscode.window.showInformationMessage(m, ...i), message, [], false),
    error: (message, ...actions) => notify((m, ...i) => vscode.window.showErrorMessage(m, ...i), message, actions, true),
  };
}

/**
 * pickInOrder is a many-pick that keeps the order the choices were
 * checked in, as the web app's form does (a defect's apps are written in
 * the order given); showQuickPick would return them in list order.
 */
function pickInOrder<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T>[] | undefined> {
  return new Promise((resolve) => {
    const qp = vscode.window.createQuickPick<Choice<T>>();
    qp.title = opts.title;
    qp.placeholder = opts.placeHolder;
    qp.canSelectMany = true;
    qp.ignoreFocusOut = true;
    qp.items = items;
    let order = items.filter((i) => i.picked);
    qp.selectedItems = order;
    let done = false;
    qp.onDidChangeSelection((selected) => {
      order = order.filter((i) => selected.includes(i));
      for (const i of selected) if (!order.includes(i)) order.push(i);
    });
    qp.onDidAccept(() => {
      done = true;
      resolve(order);
      qp.hide();
    });
    qp.onDidHide(() => {
      if (!done) resolve(undefined);
      qp.dispose();
    });
    qp.show();
  });
}

/** toUri is a command's argument as a URI: a Uri (a context menu's) or a URI string (a hover link's or a lens's). */
export function toUri(arg: unknown): vscode.Uri | undefined {
  if (arg instanceof vscode.Uri) return arg;
  if (typeof arg === "string" && arg !== "") {
    try {
      return vscode.Uri.parse(arg, true);
    } catch {
      return undefined;
    }
  }
  return undefined;
}
