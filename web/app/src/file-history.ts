// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// History and git in the desktop app: the versions Rust keeps of the open
// project's files, and what git has of them (tarmac's history, project_git
// and kept). This asks Rust and checks what it answers; it tells Rust when
// the project was read, so that it looks for what other programs and agents
// changed, and keeps the panel (components/HistoryPanel.tsx) up to date.
// Outside the desktop app there is no port, and nothing of it shows.
//
// History is an extra: whatever fails here is said in the panel and stops
// nothing else.

import { batch, effect, signal } from "@preact/signals";

import { localAgent } from "./agent/store.ts";
import { messageOf } from "./host/git-access.ts";
import { createHistoryPort, saves } from "./host/history-port.ts";
import type { GitLook, HistoryCause, HistoryInvoke, HistoryPort, HistoryStep } from "./host/history-port.ts";
import type { ShellHistory } from "./shell-host.ts";
import { keepsItsUndo } from "./undo-steps.ts";

/** The open project's port, or null outside the desktop app and with no project open. Reactive, as all below. */
export const historyPort = signal<HistoryPort | null>(null);
/** The open project's steps, the newest first. */
export const historySteps = signal<readonly HistoryStep[]>([]);
/** Why History could not be read or added to, or null. */
export const historyProblem = signal<string | null>(null);
/** What git has of the project's files; null where it is not asked, or Git access is off. */
export const gitLook = signal<GitLook | null>(null);

/** historyShown reports whether there is a History to send the user to. */
export function historyShown(): boolean {
  return historyPort.value !== null;
}

/** How long after an agent's turn ends a change is still taken for its own, in milliseconds. */
export const AGENT_TAIL_MS = 3000;

const NAMES: Readonly<Record<string, string>> = { claude: "Claude Code", codex: "Codex", gemini: "Gemini CLI" };

/** agentName is a local agent as History names it. */
const agentName = (id: string | null): string => NAMES[id ?? ""] ?? "your agent";

export interface HistoryDeps {
  invoke: HistoryInvoke;
  /** The number Rust knows the open project by, or null when none is open. Reactive. */
  rootId(): number | null;
  /** The app's files and its undo (ShellHost.history). */
  project: ShellHistory;
  now?(): number;
}

/** A queue of one: the task under way, and the latest asked for behind it. */
function latestOnly(): (task: () => Promise<void>) => void {
  let next: (() => Promise<void>) | null = null;
  let isBusy = false;
  const run = async () => {
    isBusy = true;
    while (next) {
      const task = next;
      next = null;
      await task();
    }
    isBusy = false;
  };
  return (task) => {
    next = task;
    if (!isBusy) void run();
  };
}

/** again reads the steps and what git has afresh, after what is under way; with a cause, once Rust has looked at the files. Set while the app is connected. */
let again: ((cause?: HistoryCause) => void) | null = null;

/** refreshHistory reads the steps and git's state again, as when the window comes to the front. */
export function refreshHistory(): void {
  again?.();
}

/**
 * connectHistory follows the open project: it has Rust look for others'
 * changes each time the project is read, and keeps the signals above. It
 * returns its stop.
 */
export function connectHistory(deps: HistoryDeps): () => void {
  const now = deps.now ?? (() => Date.now());
  const enqueue = latestOnly();
  let port: HistoryPort | null = null;
  let root: number | null = null;
  let reads: number | null = null;
  /** Until when a change is an agent's, and which one's. */
  let agent: { name: string; until: number } | null = null;
  /** A look for changes still to be made; it stays until one succeeds, so none is passed over by a later request. */
  let due: HistoryCause | null = null;

  const update = (cause?: HistoryCause) => {
    if (cause) due = cause;
    const mine = port;
    if (!mine) return;
    enqueue(async () => {
      if (port !== mine) return;
      const paths = Object.keys(deps.project.files()).sort();
      let problem: string | null = null;
      let steps: HistoryStep[] | null = null;
      let look: GitLook | null = null;
      try {
        const cause = due;
        if (cause) {
          await mine.sync(paths, cause);
          if (due === cause) due = null;
        }
        steps = await mine.steps();
      } catch (err) {
        problem = messageOf(err);
      }
      try {
        look = await mine.look(paths);
      } catch (err) {
        console.warn("What git has of the project's files could not be read.", err);
      }
      if (port !== mine) return;
      batch(() => {
        historyProblem.value = problem;
        if (steps) historySteps.value = steps;
        gitLook.value = look;
      });
    });
  };
  again = update;

  const stops = [
    effect(() => {
      const chat = localAgent.value;
      if (chat?.busy.value) agent = { name: agentName(chat.running.value), until: Infinity };
      else if (agent) agent = { ...agent, until: Math.min(agent.until, now() + AGENT_TAIL_MS) };
    }),
    effect(() => {
      const id = deps.rootId();
      const read = deps.project.reads();
      if (id === null) {
        [port, root, reads, due] = [null, null, null, null];
        batch(() => {
          historyPort.value = null;
          historySteps.value = [];
          historyProblem.value = null;
          gitLook.value = null;
        });
        return;
      }
      if (id !== root) {
        [root, reads] = [id, read];
        port = createHistoryPort(deps.invoke, id);
        batch(() => {
          historyPort.value = port;
          historySteps.value = [];
          historyProblem.value = null;
          gitLook.value = null;
        });
        update({ why: "opened" });
      } else if (read !== reads) {
        reads = read;
        update(agent && now() <= agent.until ? { why: "agent", name: agent.name } : (due ?? { why: "changed" }));
      }
    }),
    effect(() => {
      if (saves.value > 0) update();
    }),
  ];
  return () => {
    for (const stop of stops) stop();
    port = null;
    if (again === update) again = null;
    batch(() => {
      historyPort.value = null;
      historySteps.value = [];
      historyProblem.value = null;
      gitLook.value = null;
    });
  };
}

/** clearHistory forgets every project's History, and starts the open one's again from the files as they are. */
export async function clearHistory(): Promise<void> {
  const port = historyPort.peek();
  if (!port) throw new Error("Open a project first, then clear History.");
  await port.clear();
  historySteps.value = [];
  again?.({ why: "opened" });
}

/**
 * followUndoLabels keeps the Edit menu's Undo and Redo named by the step
 * they would take. While a text field has the focus they are its own, and
 * say only Undo and Redo. It returns its stop.
 */
export function followUndoLabels(project: Pick<ShellHistory, "undoLabel" | "redoLabel">, send: (labels: { undo: string | null; redo: string | null }) => Promise<unknown>, doc: Document): () => void {
  const typing = signal(keepsItsUndo(doc.activeElement));
  const look = (e: Event) => {
    typing.value = e.type === "focusin" && keepsItsUndo(e.composedPath()[0] ?? e.target);
  };
  doc.addEventListener("focusin", look);
  doc.addEventListener("focusout", look);
  let sent = "";
  const stop = effect(() => {
    const labels = { undo: typing.value ? null : project.undoLabel(), redo: typing.value ? null : project.redoLabel() };
    const key = JSON.stringify(labels);
    if (key === sent) return;
    sent = key;
    send(labels).catch((err: unknown) => console.warn("The Edit menu could not be updated.", err));
  });
  return () => {
    stop();
    doc.removeEventListener("focusin", look);
    doc.removeEventListener("focusout", look);
  };
}
