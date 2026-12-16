// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The desktop app's local agents: the user's own coding agent (Claude
// Code, Codex, Gemini CLI or a command they name), which Rust runs in the
// project's folder over the Agent Client Protocol, with the app's
// `starboard` CLI as its MCP server (web/desktop/src-tauri/src/acp.rs).
// The agent works on the files on disk with its own sign-in; the page
// shows what it says and does, and asks the user before each tool call
// the agent asks permission for. Its writes reach the app as any other
// change on disk does (files-changed).

import { batch, signal } from "@preact/signals";

/** An agent the panel offers. */
export interface LocalPreset {
  id: string;
  name: string;
  command: string;
  /** The program the user installs and signs in to, such as claude. */
  program: string;
}

export interface LocalAgentList {
  presets: LocalPreset[];
  /** The command line of the user's own agent, "" when none is set. */
  custom: string;
  /** The programs the user's terminal finds, of each preset's and npx; null when it could not be asked. */
  found: string[] | null;
}

/** presetProblem says why preset would not start here; null when it should. */
export function presetProblem(list: LocalAgentList, preset: LocalPreset): string | null {
  // Not knowing is not "not installed": the agent may well start.
  if (list.found === null) return null;
  if (preset.program && !list.found.includes(preset.program)) {
    return `The app did not find ${preset.program} on your terminal's PATH. Install ${preset.name} and sign in to it in a terminal, then open these settings again.`;
  }
  if (preset.command.startsWith("npx ") && !list.found.includes("npx")) {
    return `${preset.name} runs here through an adapter that npx starts, and the app did not find npx on your terminal's PATH. Install Node.js, then open these settings again.`;
  }
  return null;
}

/** firstReady is the id of the first preset that should start here; null when none. */
export function firstReady(list: LocalAgentList): string | null {
  return list.presets.find((p) => presetProblem(list, p) === null)?.id ?? null;
}

/** The id of the user's own agent. */
export const CUSTOM_AGENT = "custom";

/** One choice the agent offers on a permission request. */
export interface PermissionOption {
  optionId: string;
  name: string;
  kind: string;
}

/** A tool call the agent asks the user to allow. */
export interface PermissionAsk {
  id: unknown;
  title: string;
  /** What the tool would be given, as text. */
  detail: string;
  options: PermissionOption[];
}

/** One line of the chat as the panel shows it. */
export type LocalEntry =
  | { kind: "user"; text: string }
  | { kind: "assistant"; text: string }
  | { kind: "thought"; text: string }
  | { kind: "tool"; id: string; title: string; status: string }
  | { kind: "note"; text: string; tone: "info" | "error" };

/** The one end of Tauri the local agents need: commands and events. */
export interface LocalBridge {
  invoke(cmd: string, args?: Record<string, unknown>): Promise<unknown>;
  listen(event: string, handler: (e: { payload: unknown }) => void): Promise<unknown>;
}

export const AGENT_UPDATE = "agent-update";
export const AGENT_PERMISSION = "agent-permission";
export const AGENT_EXIT = "agent-exit";

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

const str = (v: unknown): string => (typeof v === "string" ? v : "");

function asError(err: unknown): Error {
  if (isRecord(err) && typeof err["message"] === "string") return new Error(err["message"]);
  return err instanceof Error ? err : new Error(String(err));
}

/** parseAgentList checks Rust's answer to acp_agents. */
export function parseAgentList(v: unknown): LocalAgentList {
  if (!isRecord(v) || !Array.isArray(v["presets"])) throw new Error("The desktop app listed no agents.");
  const presets = v["presets"]
    .filter(isRecord)
    .map((p) => ({ id: str(p["id"]), name: str(p["name"]), command: str(p["command"]), program: str(p["program"]) }));
  const found = Array.isArray(v["found"]) ? v["found"].filter((f): f is string => typeof f === "string") : null;
  return { presets: presets.filter((p) => p.id && p.name), custom: str(v["custom"]), found };
}

/** parsePermission reads an agent-permission event; null when it is not one. */
export function parsePermission(payload: unknown): PermissionAsk | null {
  if (!isRecord(payload) || !isRecord(payload["request"])) return null;
  const req = payload["request"];
  const call = isRecord(req["toolCall"]) ? req["toolCall"] : {};
  const options = Array.isArray(req["options"])
    ? req["options"].filter(isRecord).map((o) => ({ optionId: str(o["optionId"]), name: str(o["name"]), kind: str(o["kind"]) }))
    : [];
  const raw = call["rawInput"];
  return {
    id: payload["id"],
    title: str(call["title"]) || "A tool call",
    detail: raw === undefined ? "" : typeof raw === "string" ? raw : JSON.stringify(raw, null, 2),
    options: options.filter((o) => o.optionId),
  };
}

/** Overtaken marks a start that a New chat, another project or Stop overtook. */
class Overtaken extends Error {}

/** blockText is the text of an ACP content block, or "" for anything else. */
function blockText(content: unknown): string {
  return isRecord(content) && content["type"] === "text" ? str(content["text"]) : "";
}

export interface LocalDeps {
  bridge: LocalBridge;
  /** The id Rust names the open project's folder by; null when no desktop project is open. */
  rootId: () => number | null;
}

export function createLocalSession(deps: LocalDeps) {
  const entries = signal<LocalEntry[]>([]);
  const busy = signal(false);
  const permission = signal<PermissionAsk | null>(null);
  /** The agent running for this chat, if one has started. */
  const running = signal<string | null>(null);
  let listening: Promise<void> | null = null;
  let starting: Promise<void> | null = null;
  // chat counts New chats, project changes and stops; startQueue keeps starts in order.
  let chat = 0;
  let startQueue: Promise<void> = Promise.resolve();
  // turn is the prompt the agent is answering; draining is set while one
  // that Stop cancelled has not yet ended, and what it still says is dropped.
  let turn: Promise<unknown> | null = null;
  let draining = false;
  // waiting holds permission requests behind the one shown, oldest first.
  let waiting: PermissionAsk[] = [];

  /** ask shows a permission request, or queues it behind the one shown. */
  function ask(next: PermissionAsk): void {
    if (permission.value) waiting.push(next);
    else permission.value = next;
  }

  /** dropAsks clears every request; refuse also tells the agent no to each. */
  function dropAsks(refuse: boolean): void {
    const all = permission.value ? [permission.value, ...waiting] : waiting;
    waiting = [];
    permission.value = null;
    if (refuse)
      for (const a of all) void call("acp_permission", { id: a.id, optionId: null }).catch(() => undefined);
  }

  const push = (e: LocalEntry) => {
    entries.value = [...entries.value, e];
  };

  /** append adds a chunk to the last entry of kind, or starts one. */
  function append(kind: "assistant" | "thought", text: string): void {
    if (!text) return;
    const list = entries.value;
    const last = list[list.length - 1];
    if (last && last.kind === kind) entries.value = [...list.slice(0, -1), { kind, text: last.text + text }];
    else push({ kind, text });
  }

  /** update shows one session/update from the agent. */
  function update(u: unknown): void {
    if (!isRecord(u)) return;
    switch (u["sessionUpdate"]) {
      case "agent_message_chunk":
        append("assistant", blockText(u["content"]));
        break;
      case "agent_thought_chunk":
        append("thought", blockText(u["content"]));
        break;
      case "tool_call": {
        const id = str(u["toolCallId"]);
        push({ kind: "tool", id, title: str(u["title"]) || "Tool", status: str(u["status"]) || "pending" });
        break;
      }
      case "tool_call_update": {
        const id = str(u["toolCallId"]);
        entries.value = entries.value.map((e) =>
          e.kind === "tool" && e.id === id ? { ...e, title: str(u["title"]) || e.title, status: str(u["status"]) || e.status } : e,
        );
        break;
      }
      default:
        break; // plans, mode changes and the rest are not shown
    }
  }

  function listen(): Promise<void> {
    listening ??= Promise.all([
      deps.bridge.listen(AGENT_UPDATE, ({ payload }) => {
        if (running.value && !draining) update(payload);
      }),
      deps.bridge.listen(AGENT_PERMISSION, ({ payload }) => {
        const asked = parsePermission(payload);
        if (!asked || !running.value) return;
        if (draining) void call("acp_permission", { id: asked.id, optionId: null }).catch(() => undefined);
        else ask(asked);
      }),
      deps.bridge.listen(AGENT_EXIT, () => {
        if (!running.value) return;
        batch(() => {
          running.value = null;
          dropAsks(false);
        });
        push({ kind: "note", tone: "info", text: "The agent stopped. Your next message starts it again." });
      }),
    ]).then(() => undefined);
    return listening;
  }

  async function call(cmd: string, args: Record<string, unknown> = {}): Promise<unknown> {
    try {
      return await deps.bridge.invoke(cmd, args);
    } catch (err) {
      throw asError(err);
    }
  }

  async function list(): Promise<LocalAgentList> {
    return parseAgentList(await call("acp_agents"));
  }

  async function setCustom(command: string): Promise<void> {
    await call("acp_set_custom", { command });
  }

  /**
   * start runs agentId in the project's folder, unless it already runs.
   * Starts queue one behind another, and a start that a New chat or another
   * project overtook stops its agent before the next one begins.
   */
  function start(agentId: string, mine: number): Promise<void> {
    const run = startQueue.then(async () => {
      if (mine !== chat) throw new Overtaken();
      if (running.value === agentId) return;
      const rootId = deps.rootId();
      if (rootId === null) throw new Error("Open a project folder first: the agent works in it.");
      await listen();
      push({ kind: "note", tone: "info", text: "Starting the agent…" });
      await call("acp_start", { agentId, rootId });
      if (mine !== chat) {
        await call("acp_stop").catch(() => undefined);
        throw new Overtaken();
      }
      running.value = agentId;
    });
    startQueue = run.catch(() => undefined);
    return run;
  }

  /** send gives the agent the user's message and waits for its turn to end. */
  async function send(agentId: string, text: string): Promise<void> {
    const message = text.trim();
    if (!message || busy.value) return;
    const mine = chat;
    busy.value = true;
    push({ kind: "user", text: message });
    try {
      if (!starting) {
        const s: Promise<void> = start(agentId, mine).finally(() => {
          if (starting === s) starting = null;
        });
        starting = s;
      }
      await starting;
      if (mine !== chat) return;
      // A turn Stop cancelled ends before the next begins, so nothing it
      // still says lands in this one.
      const before = turn;
      if (before) await before.catch(() => undefined);
      if (mine !== chat) return;
      const prompt = call("acp_prompt", { text: message });
      turn = prompt;
      const settle = () => {
        if (turn !== prompt) return;
        turn = null;
        draining = false;
      };
      void prompt.then(settle, settle);
      const reason = await prompt;
      if (mine !== chat) return;
      if (reason === "max_tokens" || reason === "max_turn_requests")
        push({ kind: "note", tone: "info", text: "The agent stopped at its limit. Send another message to let it go on." });
      else if (reason === "refusal") push({ kind: "note", tone: "error", text: "The agent declined this request." });
      else if (reason === "cancelled") push({ kind: "note", tone: "info", text: "Stopped." });
    } catch (err) {
      if (mine !== chat || err instanceof Overtaken) return;
      push({ kind: "note", tone: "error", text: asError(err).message });
    } finally {
      if (mine === chat)
        batch(() => {
          busy.value = false;
          dropAsks(true);
        });
    }
  }

  /** answer replies to the permission request shown: an option, or null to refuse. */
  async function answer(optionId: string | null): Promise<void> {
    const shown = permission.value;
    if (!shown) return;
    permission.value = waiting.shift() ?? null;
    try {
      await call("acp_permission", { id: shown.id, optionId });
    } catch (err) {
      push({ kind: "note", tone: "error", text: asError(err).message });
    }
  }

  /** stop asks the agent to end its turn. */
  function stop(): void {
    if (!busy.value) return;
    dropAsks(true);
    // The run in progress is over: a start still under way stops its agent
    // and never sends the message, and a prompt's late end adds nothing.
    chat++;
    starting = null;
    if (running.value && turn) draining = true;
    // A turn is cancelled; an agent still starting is stopped, since Rust
    // cannot cancel a turn it has not begun and a start may hang.
    void call(running.value ? "acp_cancel" : "acp_stop").catch(() => undefined);
    busy.value = false;
    push({ kind: "note", tone: "info", text: "Stopped." });
  }

  /** live says whether an agent is running for this chat or still starting. */
  function live(): boolean {
    return running.value !== null || starting !== null;
  }

  /** reset ends the agent and starts a new chat. */
  function reset(): void {
    chat++;
    const was = live();
    starting = null;
    turn = null;
    draining = false;
    batch(() => {
      entries.value = [];
      busy.value = false;
      dropAsks(false);
      running.value = null;
    });
    if (was) void call("acp_stop").catch(() => undefined);
  }

  return { entries, busy, permission, running, list, setCustom, send, answer, stop, live, reset };
}

export type LocalSession = ReturnType<typeof createLocalSession>;

/** The panel's local-agent choice, kept in local storage. */
export interface LocalChoice {
  /** "api": a provider and key; "local": the user's own coding agent. */
  mode: "api" | "local";
  agentId: string;
}

const CHOICE_KEY = "gantry.agent.local";

export function parseChoice(raw: string | null): LocalChoice {
  try {
    const v: unknown = raw ? JSON.parse(raw) : null;
    if (!isRecord(v)) return { mode: "api", agentId: "claude" };
    return { mode: v["mode"] === "local" ? "local" : "api", agentId: str(v["agentId"]) || "claude" };
  } catch {
    return { mode: "api", agentId: "claude" };
  }
}

type Store = Pick<Storage, "getItem" | "setItem">;

export function createLocalChoice(store: Store | null) {
  const raw = store?.getItem(CHOICE_KEY) ?? null;
  const choice = signal<LocalChoice>(parseChoice(raw));
  /** The user has saved a choice, so the panel keeps it rather than suggest one. */
  const chosen = signal(raw !== null);
  function save(next: LocalChoice): void {
    choice.value = next;
    chosen.value = true;
    store?.setItem(CHOICE_KEY, JSON.stringify(next));
  }
  return { choice, chosen, save };
}
