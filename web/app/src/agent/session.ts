// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// One chat with the agent: the loop that asks the model for a turn, runs
// the tools it calls in core on the files the app holds, and keeps every
// change those tools make as a pending proposal. The model reads its own
// pending changes; the project changes only when the user applies them,
// through the app's own checked write (state.ts applyChanges), with the
// texts the changes were made from as what the files must still hold.

import { batch, signal } from "@preact/signals";
import type { AgentContent, AgentResult, Files, GantryCore } from "@c65llc/gantry-core";

import { startConversation } from "./providers.ts";
import type { Conversation, ProviderKind, ToolReply, Transport } from "./providers.ts";

/** One line of the chat as the panel shows it. */
export type Entry =
  | { kind: "user"; text: string }
  | { kind: "assistant"; text: string }
  | {
      kind: "tool";
      name: string;
      title: string;
      isError: boolean;
      changed: string[];
    }
  | { kind: "note"; text: string; tone: "info" | "error" };

/**
 * The changes the agent proposes, merged across its tool calls: each
 * path's text before the agent first touched it (null: absent) and after
 * its last change (null: removed).
 */
export interface Pending {
  before: Record<string, string | null>;
  after: Record<string, string | null>;
  /**
   * The edits the tools made, in order, where core reports them (Gantry's
   * agentCall): an app that writes only what its own edit makes replays
   * them to apply the changes.
   */
  ops: unknown[];
  /**
   * The changed files that are build outputs, where core names them
   * (Airframe's agentCall): the app overwrites those unchecked, as its own
   * edits do, since it may not hold them (it leaves out a large one).
   */
  generated: string[];
}

/** A change the user applied, which undo can take back while the files still hold it. */
export interface Applied {
  before: Record<string, string | null>;
  after: Record<string, string | null>;
  generated: string[];
}

/** without is files less the paths named. */
function without(files: Record<string, string | null>, paths: string[]): Record<string, string | null> {
  return Object.fromEntries(Object.entries(files).filter(([p]) => !paths.includes(p)));
}

export interface SessionDeps {
  core: Pick<GantryCore, "agentTools" | "agentCall">;
  /** The files the app holds now. */
  files: () => Files;
  /**
   * The app's checked write: saves changes if the files still hold
   * expected, and says how it went (state.ts EditOutcome); it rejects when
   * they no longer do. generated names the changes that are build outputs,
   * which an app may rebuild from the sources as they stand then.
   */
  apply: (
    changes: Record<string, string | null>,
    expected: Record<string, string | null>,
    ops: unknown[],
    generated: string[],
  ) => Promise<ApplyOutcome>;
  transport: Transport;
  /** Logs the audit line core gives for each tool call (AgentResult.audit). */
  audit?: (line: string) => void;
  provider: () => { kind: ProviderKind; baseUrl: string; model: string };
  /** The project's name, for the system prompt. */
  projectName: () => string;
  /**
   * Whether the app deletes files (default true). Where it never does,
   * undo leaves the files the agent's change created and says so.
   */
  canDelete?: boolean;
  /** Whether an applied change can be undone (default true): not where the app writes only what its own edit makes. */
  canUndo?: boolean;
}

/** How the app's write went: saved, kept for download, kept in memory unsaved, or not made. */
export type ApplyOutcome = "saved" | "pending" | "failed" | "reloaded" | "discarded" | "refused";

/** notMade says why a write the app did not make was dropped, or null when it was made (perhaps unsaved). */
function notMade(outcome: ApplyOutcome): string | null {
  if (outcome === "reloaded") return "a file changed on disk, so the app read the project again and wrote nothing.";
  if (outcome === "discarded") return "another project was opened first.";
  if (outcome === "refused") return "the files changed since the agent read them, so nothing was written.";
  return null;
}

/**
 * unread is why a failed write was never made: the app keeps a write it
 * could not save, but one whose files it could not read first is dropped,
 * so the files do not hold it.
 */
function unread(outcome: ApplyOutcome, files: Files, changes: Record<string, string | null>): string | null {
  if (outcome !== "failed") return null;
  const holds = Object.entries(changes).every(([p, text]) => (Object.hasOwn(files, p) ? files[p] : null) === text);
  return holds ? null : "the app could not read the files to check them, so nothing was written.";
}

/** madeNote is what to add when a write was made but not saved to disk. */
function madeNote(outcome: ApplyOutcome): string {
  if (outcome === "failed") return " They are not saved yet: see the app's notice, then save again.";
  if (outcome === "pending") return " Download the project to keep them.";
  return "";
}

/** MAX_STEPS caps the model turns one message may take. */
export const MAX_STEPS = 25;

/** toolText is a tool result's content as text for the model; an image is named, not sent. */
export function toolText(content: AgentContent[]): string {
  return content.map((c) => (c.type === "text" ? (c.text ?? "") : `[${c.mimeType ?? "image"} omitted]`)).join("\n");
}

export function createSession(deps: SessionDeps) {
  const entries = signal<Entry[]>([]);
  const busy = signal(false);
  const pending = signal<Pending | null>(null);
  const applied = signal<Applied | null>(null);
  // An apply or undo is saving: no turn starts until it ends, so the next
  // proposal starts from what it wrote.
  const saving = signal(false);
  let conversation: Conversation | null = null;
  // Bumped by stop and reset, so a run that is waiting on the model or a
  // tool drops what comes back instead of adding it to a newer chat.
  let generation = 0;
  // chat counts New chats, so a slow apply or undo leaves a newer chat alone.
  let chat = 0;

  const push = (e: Entry) => {
    entries.value = [...entries.value, e];
  };

  /** working is the files with the pending changes laid over them: what the agent sees. */
  function working(): Files {
    const after = pending.value?.after ?? {};
    const kept = Object.entries(deps.files()).filter(([path]) => !Object.hasOwn(after, path));
    const added = Object.entries(after).filter((e): e is [string, string] => e[1] !== null);
    return Object.fromEntries([...kept, ...added]);
  }

  function merge(result: AgentResult, base: Files): void {
    const paths = Object.keys(result.changes);
    if (paths.length === 0) return;
    const was = pending.value ?? { before: {}, after: {}, ops: [], generated: [] };
    const made = (result as { ops?: unknown }).ops;
    const ops = Array.isArray(made) ? [...was.ops, ...(made as unknown[])] : was.ops;
    const outputs = (result as { generated?: unknown }).generated;
    const generated = new Set([...was.generated, ...(Array.isArray(outputs) ? outputs.filter((p): p is string => typeof p === "string") : [])]);
    const before = new Map(Object.entries(was.before));
    const after = new Map(Object.entries(was.after));
    for (const path of paths) {
      if (!before.has(path)) before.set(path, Object.hasOwn(base, path) ? (base[path] as string) : null);
      after.set(path, result.changes[path] as string | null);
    }
    // A change the agent made and then undid itself is no change.
    for (const [path, text] of after) {
      if (before.get(path) === text) {
        after.delete(path);
        before.delete(path);
      }
    }
    pending.value =
      after.size > 0
        ? {
            before: Object.fromEntries(before),
            after: Object.fromEntries(after),
            ops,
            generated: [...generated].filter((p) => after.has(p)).sort(),
          }
        : null;
  }

  /** begin is the chat's conversation, started on first use; null when Stop or New chat came while it started. */
  async function begin(gen: number): Promise<Conversation | null> {
    if (conversation) return conversation;
    const catalog = await deps.core.agentTools();
    // A newer chat may have started its own meanwhile: this one must not replace it.
    if (gen !== generation) return null;
    if (conversation) return conversation;
    const p = deps.provider();
    conversation = startConversation({
      ...p,
      tools: catalog.tools,
      transport: deps.transport,
      system: [
        `You are the agent in Gantry's chat panel, working on the project "${deps.projectName()}" with its user.`,
        catalog.instructions,
        catalog.fenceRule,
        "Keep replies short. When you change the project, say in a sentence what you changed and why.",
      ].join("\n\n"),
    });
    return conversation;
  }

  /** send gives the agent the user's message and runs its turns until it stops. */
  async function send(text: string): Promise<void> {
    const message = text.trim();
    if (!message || busy.value || saving.value) return;
    const gen = generation;
    busy.value = true;
    push({ kind: "user", text: message });
    try {
      const conv = await begin(gen);
      if (!conv || gen !== generation) return;
      conv.addUser(message);
      for (let step = 0; ; step++) {
        if (step >= MAX_STEPS) {
          push({
            kind: "note",
            tone: "info",
            text: `Stopped after ${MAX_STEPS} steps. Send another message to let the agent go on.`,
          });
          break;
        }
        const turn = await conv.next();
        if (gen !== generation) return;
        if (turn.text.trim()) push({ kind: "assistant", text: turn.text.trim() });
        if (turn.stopped === "refusal")
          push({
            kind: "note",
            tone: "error",
            text: "The model declined this request.",
          });
        if (turn.stopped === "length")
          push({
            kind: "note",
            tone: "error",
            text: "The model's reply hit its length limit and was cut short.",
          });
        if (turn.calls.length === 0) break;
        const replies: ToolReply[] = [];
        for (const call of turn.calls) {
          // Both taken before the tool runs: a file the user edits or the
          // app reloads meanwhile must not become what the change was made
          // from, or applying it would overwrite that edit unchecked.
          const project = deps.files();
          const base = working();
          const result = await deps.core.agentCall(base, call.name, call.input);
          const line = (result as { audit?: unknown }).audit;
          if (typeof line === "string" && line !== "") deps.audit?.(line);
          if (gen !== generation) return;
          merge(result, project);
          push({
            kind: "tool",
            name: call.name,
            title: call.name.replace(/^gantry_/, "").replace(/_/g, " "),
            isError: result.isError,
            changed: Object.keys(result.changes),
          });
          replies.push({
            id: call.id,
            text: toolText(result.content),
            isError: result.isError,
          });
        }
        conv.addToolReplies(replies);
      }
    } catch (err) {
      if (gen === generation) push({ kind: "note", tone: "error", text: describe(err) });
      // The history may now end on a message the provider will not accept
      // twice (a user turn with no answer), so the next message starts afresh.
      // A run that Stop or New chat overtook leaves the newer chat alone.
      if (gen === generation) conversation = null;
    } finally {
      if (gen === generation) busy.value = false;
    }
  }

  /** applyPending writes the agent's changes, if the files still hold what they were made from. */
  async function applyPending(): Promise<void> {
    const p = pending.value;
    if (!p || busy.value || saving.value) return;
    const mine = chat;
    saving.value = true;
    try {
      // Outputs are rebuilt from the sources, so only the sources are checked.
      const outcome = await deps.apply(p.after, without(p.before, p.generated), p.ops, p.generated);
      if (mine !== chat) return;
      const why = notMade(outcome) ?? unread(outcome, deps.files(), without(p.after, p.generated));
      if (why) {
        push({ kind: "note", tone: "error", text: `Not applied: ${why} Discard the changes and ask the agent again.` });
        return;
      }
      batch(() => {
        applied.value = deps.canUndo === false ? null : { before: p.before, after: p.after, generated: p.generated };
        // A newer proposal, made while this one saved, stays.
        if (pending.value === p) pending.value = null;
      });
      push({
        kind: "note",
        tone: "info",
        text: `Applied the agent's changes to ${count(Object.keys(p.after).length)}.${madeNote(outcome)}`,
      });
    } catch (err) {
      if (mine !== chat) return;
      push({
        kind: "note",
        tone: "error",
        text: `Not applied: ${describe(err)} Discard the changes and ask the agent again.`,
      });
    } finally {
      if (mine === chat) saving.value = false;
    }
  }

  function discardPending(): void {
    if (!pending.value) return;
    pending.value = null;
    push({
      kind: "note",
      tone: "info",
      text: "Discarded the agent's changes.",
    });
    // The model still remembers making them; tell it they are gone.
    conversation?.addUser("(The user discarded all your pending changes; the project is as it was before them.)");
  }

  /** undoApplied writes back what the last applied change replaced, if the files still hold that change. */
  async function undoApplied(): Promise<void> {
    const a = applied.value;
    if (!a || busy.value || saving.value) return;
    // Files the change created stay where the app never deletes.
    const kept = deps.canDelete === false ? Object.keys(a.before).filter((p) => a.before[p] === null) : [];
    const back = Object.fromEntries(Object.entries(a.before).filter(([p]) => !kept.includes(p)));
    const expected = without(a.after, [...kept, ...a.generated]);
    const mine = chat;
    saving.value = true;
    try {
      const outcome = await deps.apply(back, expected, [], a.generated);
      if (mine !== chat) return;
      const why = notMade(outcome) ?? unread(outcome, deps.files(), without(back, a.generated));
      if (why) {
        push({ kind: "note", tone: "error", text: `Could not undo: ${why}` });
        return;
      }
      // A change applied while this undo saved stays undoable.
      if (applied.value === a) applied.value = null;
      push({
        kind: "note",
        tone: "info",
        text: `Undid the agent's last applied changes.${kept.length > 0 ? ` The files it created stay: ${kept.sort().join(", ")}.` : ""}${madeNote(outcome)}`,
      });
      conversation?.addUser("(The user undid the changes of yours they had applied.)");
    } catch (err) {
      if (mine !== chat) return;
      push({
        kind: "note",
        tone: "error",
        text: `Could not undo: ${describe(err)}`,
      });
    } finally {
      if (mine === chat) saving.value = false;
    }
  }

  /** stop drops the run in progress; what it already proposed stays pending. */
  function stop(): void {
    if (!busy.value) return;
    generation++;
    conversation = null;
    busy.value = false;
    push({ kind: "note", tone: "info", text: "Stopped." });
  }

  /** reset starts a new chat, dropping the pending changes. */
  function reset(): void {
    generation++;
    chat++;
    conversation = null;
    batch(() => {
      entries.value = [];
      busy.value = false;
      pending.value = null;
      applied.value = null;
      saving.value = false;
    });
  }

  return {
    entries,
    busy,
    saving,
    pending,
    applied,
    send,
    applyPending,
    discardPending,
    undoApplied,
    stop,
    reset,
    working,
  };
}

export type AgentSession = ReturnType<typeof createSession>;

function count(n: number): string {
  return `${n} file${n === 1 ? "" : "s"}`;
}

function describe(err: unknown): string {
  if (err instanceof Error && err.message) return err.message.endsWith(".") ? err.message : `${err.message}.`;
  return `${String(err)}.`;
}
