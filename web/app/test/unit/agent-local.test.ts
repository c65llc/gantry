// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import {
  AGENT_EXIT,
  AGENT_PERMISSION,
  AGENT_UPDATE,
  createLocalChoice,
  createLocalSession,
  firstReady,
  parseAgentList,
  parseChoice,
  parsePermission,
  presetProblem,
} from "../../src/agent/local.ts";
import type { LocalBridge } from "../../src/agent/local.ts";

/** fakeBridge records commands and lets a test send Rust's events. */
function fakeBridge(answers: Record<string, (args: Record<string, unknown>) => unknown> = {}) {
  const calls: { cmd: string; args: Record<string, unknown> }[] = [];
  const handlers = new Map<string, (e: { payload: unknown }) => void>();
  const bridge: LocalBridge = {
    invoke: async (cmd, args = {}) => {
      calls.push({ cmd, args });
      const answer = answers[cmd];
      return answer ? answer(args) : null;
    },
    listen: async (event, handler) => {
      handlers.set(event, handler);
      return () => undefined;
    },
  };
  const emit = (event: string, payload: unknown) => handlers.get(event)?.({ payload });
  return { bridge, calls, emit };
}

describe("local agents", () => {
  it("reads Rust's agent list, and refuses what is not one", () => {
    const gemini = { id: "gemini", name: "Gemini CLI", command: "gemini --acp", program: "gemini" };
    expect(parseAgentList({ presets: [gemini, { id: "" }], custom: "x", found: ["gemini", 3] })).toEqual({ presets: [gemini], custom: "x", found: ["gemini"] });
    expect(parseAgentList({ presets: [], custom: "" }).found).toBeNull();
    expect(() => parseAgentList(null)).toThrow();
  });

  it("says which presets would not start, and suggests the first that would", () => {
    const claude = { id: "claude", name: "Claude Code", command: "npx -y --package=a -- claude-agent-acp", program: "claude" };
    const codex = { id: "codex", name: "Codex", command: "npx -y --package=b -- codex-acp", program: "codex" };
    const gemini = { id: "gemini", name: "Gemini CLI", command: "gemini --acp", program: "gemini" };
    const list = (found: string[]) => ({ presets: [claude, codex, gemini], custom: "", found });
    expect(presetProblem(list(["claude", "npx"]), claude)).toBeNull();
    expect(presetProblem(list(["npx"]), claude)).toMatch(/did not find claude/);
    expect(presetProblem(list(["claude"]), claude)).toMatch(/Node\.js/);
    expect(presetProblem(list(["gemini"]), gemini)).toBeNull();
    expect(firstReady(list(["codex", "npx"]))).toBe("codex");
    expect(firstReady(list(["claude", "gemini"]))).toBe("gemini");
    expect(firstReady(list([]))).toBeNull();
    const unknown = { presets: [claude, codex, gemini], custom: "", found: null };
    expect(presetProblem(unknown, claude)).toBeNull();
    expect(firstReady(unknown)).toBe("claude");
  });

  it("reads a permission request, with the tool's input as text", () => {
    const ask = parsePermission({
      id: 7,
      request: {
        toolCall: { title: "Write screens/home.yaml", rawInput: { path: "screens/home.yaml" } },
        options: [{ optionId: "a", name: "Allow", kind: "allow_once" }, { optionId: "r", name: "Reject", kind: "reject_once" }, { name: "no id" }],
      },
    });
    expect(ask?.id).toBe(7);
    expect(ask?.title).toBe("Write screens/home.yaml");
    expect(ask?.detail).toContain('"path": "screens/home.yaml"');
    expect(ask?.options.map((o) => o.optionId)).toEqual(["a", "r"]);
    expect(parsePermission({ id: 1 })).toBeNull();
    expect(parsePermission({ id: 1, request: { toolCall: { rawInput: "ls" } } })?.detail).toBe("ls");
  });

  it("keeps the panel's choice, falling back to an API provider", () => {
    expect(parseChoice(null)).toEqual({ mode: "api", agentId: "claude" });
    expect(parseChoice("{bad")).toEqual({ mode: "api", agentId: "claude" });
    expect(parseChoice('{"mode":"local","agentId":"codex"}')).toEqual({ mode: "local", agentId: "codex" });
    const stored = new Map<string, string>();
    const store = { getItem: (k: string) => stored.get(k) ?? null, setItem: (k: string, v: string) => void stored.set(k, v) };
    const fresh = createLocalChoice(store);
    expect(fresh.chosen.value).toBe(false);
    fresh.save({ mode: "local", agentId: "gemini" });
    expect(fresh.chosen.value).toBe(true);
    expect(createLocalChoice(store).choice.value).toEqual({ mode: "local", agentId: "gemini" });
    expect(createLocalChoice(store).chosen.value).toBe(true);
  });

  it("starts the agent in the project, streams its reply and shows its tool calls", async () => {
    const fake = fakeBridge({
      acp_prompt: () => {
        fake.emit(AGENT_UPDATE, { sessionUpdate: "agent_message_chunk", content: { type: "text", text: "Adding " } });
        fake.emit(AGENT_UPDATE, { sessionUpdate: "tool_call", toolCallId: "t1", title: "gantry_screen_new", status: "pending" });
        fake.emit(AGENT_UPDATE, { sessionUpdate: "tool_call_update", toolCallId: "t1", status: "completed" });
        fake.emit(AGENT_UPDATE, { sessionUpdate: "agent_message_chunk", content: { type: "text", text: "done." } });
        fake.emit(AGENT_UPDATE, { sessionUpdate: "agent_message_chunk", content: { type: "text", text: " Next?" } });
        fake.emit(AGENT_UPDATE, { sessionUpdate: "plan", entries: [] });
        return "end_turn";
      },
    });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => 3 });
    await s.send("claude", "add a settings screen");
    expect(fake.calls.map((c) => c.cmd)).toEqual(["acp_start", "acp_prompt"]);
    expect(fake.calls[0]?.args).toEqual({ agentId: "claude", rootId: 3 });
    expect(s.running.value).toBe("claude");
    expect(s.entries.value.filter((e) => e.kind !== "note")).toEqual([
      { kind: "user", text: "add a settings screen" },
      { kind: "assistant", text: "Adding " },
      { kind: "tool", id: "t1", title: "gantry_screen_new", status: "completed" },
      { kind: "assistant", text: "done. Next?" },
    ]);
    expect(s.busy.value).toBe(false);
    // A second message reuses the running agent.
    await s.send("claude", "thanks");
    expect(fake.calls.filter((c) => c.cmd === "acp_start")).toHaveLength(1);
  });

  it("asks the user before a tool call, and passes on the answer", async () => {
    let release: (v: string) => void = () => undefined;
    const fake = fakeBridge({ acp_prompt: () => new Promise<string>((r) => (release = r)) });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => 1 });
    const sent = s.send("codex", "go");
    await new Promise((r) => setTimeout(r, 0));
    fake.emit(AGENT_PERMISSION, { id: "p", request: { toolCall: { title: "Run tests" }, options: [{ optionId: "ok", name: "Allow", kind: "allow_once" }] } });
    expect(s.permission.value?.title).toBe("Run tests");
    await s.answer("ok");
    expect(fake.calls.at(-1)).toEqual({ cmd: "acp_permission", args: { id: "p", optionId: "ok" } });
    expect(s.permission.value).toBeNull();
    fake.emit(AGENT_PERMISSION, { id: "q", request: { toolCall: { title: "Delete" }, options: [] } });
    s.stop();
    await new Promise((r) => setTimeout(r, 0));
    expect(fake.calls.some((c) => c.cmd === "acp_permission" && c.args["id"] === "q" && c.args["optionId"] === null)).toBe(true);
    expect(fake.calls.some((c) => c.cmd === "acp_cancel")).toBe(true);
    release("cancelled");
    await sent;
    expect(s.entries.value.at(-1)).toEqual({ kind: "note", tone: "info", text: "Stopped." });
  });

  it("queues permission requests that come together, and refuses the rest when the turn ends", async () => {
    let release: (v: string) => void = () => undefined;
    const fake = fakeBridge({ acp_prompt: () => new Promise<string>((r) => (release = r)) });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => 1 });
    const sent = s.send("codex", "go");
    await new Promise((r) => setTimeout(r, 0));
    const asking = (id: string) => ({ id, request: { toolCall: { title: id }, options: [] } });
    fake.emit(AGENT_PERMISSION, asking("a"));
    fake.emit(AGENT_PERMISSION, asking("b"));
    fake.emit(AGENT_PERMISSION, asking("c"));
    expect(s.permission.value?.title).toBe("a");
    await s.answer("ok");
    expect(fake.calls.at(-1)).toEqual({ cmd: "acp_permission", args: { id: "a", optionId: "ok" } });
    expect(s.permission.value?.title).toBe("b");
    release("end_turn");
    await sent;
    expect(s.permission.value).toBeNull();
    const refused = fake.calls.filter((c) => c.cmd === "acp_permission" && c.args["optionId"] === null).map((c) => c.args["id"]);
    expect(refused).toEqual(["b", "c"]);
  });

  it("after Stop, the next message waits for the cancelled turn to end, and drops what it still says", async () => {
    const ends: ((v: string) => void)[] = [];
    const fake = fakeBridge({ acp_prompt: () => new Promise<string>((r) => ends.push(r)) });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => 1 });
    const tick = () => new Promise((r) => setTimeout(r, 0));
    const first = s.send("codex", "one");
    await tick();
    s.stop();
    const second = s.send("codex", "two");
    await tick();
    expect(fake.calls.map((c) => c.cmd)).toEqual(["acp_start", "acp_prompt", "acp_cancel"]);
    // The cancelled turn still talks and asks: neither reaches the new one.
    fake.emit(AGENT_UPDATE, { sessionUpdate: "agent_message_chunk", content: { type: "text", text: "late" } });
    fake.emit(AGENT_PERMISSION, { id: "old", request: { toolCall: { title: "Old" }, options: [] } });
    expect(s.permission.value).toBeNull();
    expect(fake.calls.at(-1)).toEqual({ cmd: "acp_permission", args: { id: "old", optionId: null } });
    ends[0]?.("cancelled");
    await first;
    await tick();
    expect(fake.calls.filter((c) => c.cmd === "acp_prompt")).toHaveLength(2);
    fake.emit(AGENT_UPDATE, { sessionUpdate: "agent_message_chunk", content: { type: "text", text: "fresh" } });
    ends[1]?.("end_turn");
    await second;
    const said = s.entries.value.filter((e) => e.kind === "assistant").map((e) => (e as { text: string }).text);
    expect(said).toEqual(["fresh"]);
  });

  it("stops a start that a new project overtook, and never prompts it", async () => {
    let finish: () => void = () => undefined;
    let root = 1;
    const fake = fakeBridge({ acp_start: (a) => (a["rootId"] === 1 ? new Promise<void>((r) => (finish = r)) : null), acp_prompt: () => "end_turn" });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => root });
    const first = s.send("claude", "old project");
    await new Promise((r) => setTimeout(r, 0));
    root = 2;
    s.reset();
    const second = s.send("claude", "new project");
    finish();
    await Promise.all([first, second]);
    const cmds = fake.calls.map((c) => (c.cmd === "acp_start" ? `start ${String(c.args["rootId"])}` : c.cmd === "acp_prompt" ? `prompt ${String(c.args["text"])}` : c.cmd));
    // reset stops the start under way; once it ends anyway, it stops its agent itself.
    expect(cmds).toEqual(["start 1", "acp_stop", "acp_stop", "start 2", "prompt new project"]);
    expect(s.running.value).toBe("claude");
    expect(s.busy.value).toBe(false);
    expect(s.entries.value.filter((e) => e.kind === "user").map((e) => (e.kind === "user" ? e.text : ""))).toEqual(["new project"]);
  });

  it("Stop during a start stops the agent once it is up and never sends the message", async () => {
    let finish: () => void = () => undefined;
    const fake = fakeBridge({ acp_start: () => new Promise<void>((r) => (finish = r)), acp_prompt: () => "end_turn" });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => 1 });
    expect(s.live()).toBe(false);
    const sent = s.send("claude", "edit things");
    await new Promise((r) => setTimeout(r, 0));
    expect(s.running.value).toBeNull();
    expect(s.live()).toBe(true);
    s.stop();
    expect(s.busy.value).toBe(false);
    finish();
    await sent;
    await new Promise((r) => setTimeout(r, 0));
    expect(fake.calls.map((c) => c.cmd)).toEqual(["acp_start", "acp_stop", "acp_stop"]);
    expect(s.running.value).toBeNull();
    expect(s.live()).toBe(false);
    expect(s.entries.value.at(-1)).toEqual({ kind: "note", tone: "info", text: "Stopped." });
  });

  it("says why the agent did not start, and that it stopped", async () => {
    const fake = fakeBridge({
      acp_start: () => {
        throw { name: "AgentError", message: "The agent did not start (not signed in)." };
      },
    });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => 1 });
    await s.send("gemini", "hi");
    expect(s.entries.value.at(-1)).toEqual({ kind: "note", tone: "error", text: "The agent did not start (not signed in)." });
    expect(s.running.value).toBeNull();

    const none = createLocalSession({ bridge: fakeBridge().bridge, rootId: () => null });
    await none.send("gemini", "hi");
    expect(none.entries.value.at(-1)?.kind).toBe("note");

    const ok = fakeBridge({ acp_prompt: () => "end_turn" });
    const t = createLocalSession({ bridge: ok.bridge, rootId: () => 1 });
    await t.send("gemini", "hi");
    ok.emit(AGENT_EXIT, null);
    expect(t.running.value).toBeNull();
    expect(t.entries.value.at(-1)).toMatchObject({ kind: "note", tone: "info" });
    t.reset();
    expect(t.entries.value).toEqual([]);
  });

  it("reset stops a running agent", async () => {
    const fake = fakeBridge({ acp_prompt: () => "end_turn" });
    const s = createLocalSession({ bridge: fake.bridge, rootId: () => 1 });
    await s.send("claude", "hi");
    s.reset();
    expect(fake.calls.at(-1)?.cmd).toBe("acp_stop");
    expect(s.running.value).toBeNull();
  });
});
