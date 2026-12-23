// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// History as the page keeps it (src/file-history.ts): what it asks Rust
// and when, what it makes of the answers, and the Edit menu's labels.

import { signal } from "@preact/signals";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { localAgent } from "../../src/agent/store.ts";
import { AGENT_TAIL_MS, clearHistory, connectHistory, followUndoLabels, gitLook, historyPort, historyProblem, historyShown, historySteps, refreshHistory } from "../../src/file-history.ts";
import { createHistoryPort, noteSaved } from "../../src/host/history-port.ts";
import type { HistoryStep } from "../../src/host/history-port.ts";
import type { ShellHistory } from "../../src/shell-host.ts";

const STEP: HistoryStep = { id: 1, at: 5, kind: "app", label: "Edit", files: [{ path: "a.md", change: "changed" }] };
const LOOK = { repository: true, head: null, files: { "a.md": "saved" } };

const files = signal<Record<string, string>>({ "b.md": "b", "a.md": "a" });
const reads = signal(1);
const undoLabel = signal<string | null>(null);
const project: ShellHistory = {
  files: () => files.value,
  reads: () => reads.value,
  record: () => null,
  undoLabel: () => undoLabel.value,
  redoLabel: () => null,
  problems: async () => [],
  restore: async () => null,
};

/** Rust, as far as History goes: its answers by command, and what it was asked. */
function rust(answers: Record<string, unknown> = {}) {
  const calls: { cmd: string; args: Record<string, unknown> | undefined }[] = [];
  const all: Record<string, unknown> = { history_sync: null, history_list: [STEP], history_clear: null, git_look: LOOK, ...answers };
  const invoke = async (cmd: string, args?: Record<string, unknown>) => {
    calls.push({ cmd, args });
    const answer = all[cmd];
    if (answer instanceof Error) throw answer;
    return typeof answer === "function" ? (answer as () => unknown)() : answer;
  };
  const causes = () => calls.filter((c) => c.cmd === "history_sync").map((c) => c.args?.["cause"]);
  return { calls, all, invoke, causes };
}

const settle = async () => {
  for (let i = 0; i < 30; i++) await Promise.resolve();
};

let stop: (() => void) | undefined;
beforeEach(() => {
  files.value = { "b.md": "b", "a.md": "a" };
  reads.value = 1;
});
afterEach(() => {
  stop?.();
  stop = undefined;
  localAgent.value = null;
  vi.restoreAllMocks();
});

describe("connectHistory", () => {
  it("has Rust look at the files as a project opens, then lists the steps and what git has", async () => {
    const r = rust();
    const rootId = signal<number | null>(null);
    stop = connectHistory({ invoke: r.invoke, rootId: () => rootId.value, project });
    await settle();
    expect(r.calls).toEqual([]);
    expect(historyShown()).toBe(false);

    rootId.value = 3;
    expect(historyShown()).toBe(true);
    await settle();
    expect(r.calls).toEqual([
      { cmd: "history_sync", args: { rootId: 3, paths: ["a.md", "b.md"], cause: { why: "opened" } } },
      { cmd: "history_list", args: { rootId: 3 } },
      { cmd: "git_look", args: { rootId: 3, paths: ["a.md", "b.md"] } },
    ]);
    expect(historySteps.value).toEqual([STEP]);
    expect(gitLook.value).toEqual(LOOK);

    rootId.value = null;
    expect([historyPort.value, historySteps.value, gitLook.value]).toEqual([null, [], null]);
  });

  it("looks for others' changes each time the project is read, and only lists after a save", async () => {
    const r = rust();
    stop = connectHistory({ invoke: r.invoke, rootId: () => 1, project });
    await settle();
    reads.value++;
    await settle();
    expect(r.causes()).toEqual([{ why: "opened" }, { why: "changed" }]);
    r.calls.length = 0;
    noteSaved();
    await settle();
    expect(r.calls.map((c) => c.cmd)).toEqual(["history_list", "git_look"]);
  });

  it("says a change is an agent's while it works, and just after", async () => {
    let now = 100;
    const r = rust();
    const busy = signal(false);
    localAgent.value = { busy, running: signal("claude") } as unknown as typeof localAgent.value;
    stop = connectHistory({ invoke: r.invoke, rootId: () => 1, project, now: () => now });
    await settle();
    const readAgain = async () => {
      reads.value++;
      await settle();
      return r.causes().at(-1);
    };
    expect(await readAgain()).toEqual({ why: "changed" });
    busy.value = true;
    expect(await readAgain()).toEqual({ why: "agent", name: "Claude Code" });
    busy.value = false;
    now += AGENT_TAIL_MS;
    expect(await readAgain()).toEqual({ why: "agent", name: "Claude Code" });
    now += 1;
    expect(await readAgain()).toEqual({ why: "changed" });
  });

  it("says what failed, keeps the steps, and looks again the next time", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => undefined);
    const r = rust();
    stop = connectHistory({ invoke: r.invoke, rootId: () => 1, project });
    await settle();
    r.all["history_sync"] = Object.assign(new Error(), { message: "History could not be updated: disk full." });
    r.all["git_look"] = new Error("no");
    reads.value++;
    await settle();
    expect(historyProblem.value).toBe("History could not be updated: disk full.");
    expect(historySteps.value).toEqual([STEP]);
    expect(gitLook.value).toBeNull();
    r.all["history_sync"] = null;
    refreshHistory();
    await settle();
    expect(historyProblem.value).toBeNull();
    expect(r.causes()).toEqual([{ why: "opened" }, { why: "changed" }, { why: "changed" }]);
  });

  it("drops what it hears of a project no longer open", async () => {
    let answer: (steps: HistoryStep[]) => void = () => undefined;
    const r = rust({ history_list: () => new Promise((resolve) => (answer = resolve)) });
    const rootId = signal<number | null>(1);
    stop = connectHistory({ invoke: r.invoke, rootId: () => rootId.value, project });
    await settle();
    rootId.value = null;
    answer([STEP]);
    await settle();
    expect(historySteps.value).toEqual([]);
  });

  it("clears History, then takes the files in again", async () => {
    await expect(clearHistory()).rejects.toThrow("Open a project first");
    const r = rust();
    stop = connectHistory({ invoke: r.invoke, rootId: () => 1, project });
    await settle();
    r.calls.length = 0;
    r.all["history_list"] = [];
    await clearHistory();
    await settle();
    expect(r.calls.map((c) => c.cmd)).toEqual(["history_clear", "history_sync", "history_list", "git_look"]);
    expect(historySteps.value).toEqual([]);
  });
});

describe("createHistoryPort", () => {
  it("asks for a step's texts and a file's versions", async () => {
    const texts = { before: { "a.md": null }, after: { "a.md": "x" } };
    const version = { commit: "abc", at: 1, author: "A", subject: "Start" };
    const r = rust({ history_texts: texts, git_versions: [version], git_version_text: "x" });
    const port = createHistoryPort(r.invoke, 2);
    expect(await port.texts(4)).toEqual(texts);
    expect(await port.versions("a.md")).toEqual([version]);
    expect(await port.versionText("a.md", "abc")).toBe("x");
    expect(r.calls.map((c) => c.args)).toEqual([
      { rootId: 2, id: 4 },
      { rootId: 2, path: "a.md" },
      { rootId: 2, path: "a.md", commit: "abc" },
    ]);
  });

  it.each([
    ["history_list", [{ ...STEP, kind: "other" }], (p: ReturnType<typeof createHistoryPort>) => p.steps()],
    ["history_texts", { before: { a: 1 }, after: {} }, (p: ReturnType<typeof createHistoryPort>) => p.texts(1)],
    ["git_look", { ...LOOK, files: { a: "maybe" } }, (p: ReturnType<typeof createHistoryPort>) => p.look([])],
  ])("refuses an answer to %s that isn't one", async (cmd, answer, ask) => {
    await expect(ask(createHistoryPort(rust({ [cmd]: answer }).invoke, 1))).rejects.toThrow("Restart the app and try again");
  });
});

describe("followUndoLabels", () => {
  it("names the steps in the Edit menu, but not while a text field has the focus", async () => {
    const input = document.createElement("input");
    document.body.append(input);
    const send = vi.fn(async () => undefined);
    const end = followUndoLabels(project, send, document);
    expect(send).toHaveBeenLastCalledWith({ undo: null, redo: null });
    undoLabel.value = "Rename Token";
    expect(send).toHaveBeenLastCalledWith({ undo: "Rename Token", redo: null });
    input.focus();
    expect(send).toHaveBeenLastCalledWith({ undo: null, redo: null });
    input.blur();
    expect(send).toHaveBeenLastCalledWith({ undo: "Rename Token", redo: null });
    const count = send.mock.calls.length;
    end();
    undoLabel.value = null;
    expect(send).toHaveBeenCalledTimes(count);
    input.remove();
  });
});
