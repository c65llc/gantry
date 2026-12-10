// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { AgentCatalog, AgentResult, Files } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { browserKeys, desktopKeys } from "../../src/agent/keys.ts";
import { diffLines } from "../../src/agent/linediff.ts";
import { ProviderError, startConversation } from "../../src/agent/providers.ts";
import type { ProviderRequest, ProviderResponse, Transport } from "../../src/agent/providers.ts";
import { createSession, MAX_STEPS, toolText } from "../../src/agent/session.ts";
import type { ApplyOutcome } from "../../src/agent/session.ts";
import { createAgentSettings, defaultSettings, parseSettings } from "../../src/agent/settings.ts";
import { BaseUrlError, checkBaseUrl, fetchTransport, keyHeaders } from "../../src/agent/transport.ts";

const tool = { name: "gantry_screen_set", title: "Set", description: "Sets a screen.", inputSchema: { type: "object" }, writes: true };

/** scripted answers each request with the next of bodies, recording the requests. */
function scripted(bodies: unknown[], status = 200): { transport: Transport; sent: ProviderRequest[] } {
  const sent: ProviderRequest[] = [];
  return {
    sent,
    transport: (req) => {
      sent.push(structuredClone(req));
      const body = bodies.shift();
      return Promise.resolve<ProviderResponse>({ status, body });
    },
  };
}

describe("anthropic conversation", () => {
  it("sends the system prompt, tools and history, and keeps the whole assistant content for the next turn", async () => {
    const thinking = { type: "thinking", thinking: "", signature: "sig" };
    const { transport, sent } = scripted([
      { content: [thinking, { type: "text", text: "On it." }, { type: "tool_use", id: "t1", name: tool.name, input: { id: "a" } }], stop_reason: "tool_use" },
      { content: [{ type: "text", text: "Done." }], stop_reason: "end_turn" },
    ]);
    const conv = startConversation({
      kind: "anthropic",
      baseUrl: "https://api.anthropic.com",
      model: "claude-opus-5-5",
      system: "sys",
      tools: [tool],
      transport,
    });
    conv.addUser("add a");
    const first = await conv.next();
    expect(first).toEqual({ text: "On it.", calls: [{ id: "t1", name: tool.name, input: { id: "a" } }] });
    conv.addToolReplies([{ id: "t1", text: "ok", isError: false }]);
    const second = await conv.next();
    expect(second.text).toBe("Done.");

    const req = sent[1] as ProviderRequest;
    expect(req.path).toBe("/v1/messages");
    expect(req.headers["anthropic-version"]).toBe("2023-06-01");
    expect(req.headers["anthropic-beta"]).toBe("server-side-fallback-2026-07-01");
    const body = req.body as Record<string, unknown>;
    expect(body["system"]).toBe("sys");
    expect(body["fallbacks"]).toBe("default");
    expect(body["tools"]).toEqual([{ name: tool.name, description: tool.description, input_schema: tool.inputSchema }]);
    const messages = body["messages"] as { role: string; content: unknown[] }[];
    expect(messages[1]?.content[0]).toEqual(thinking);
    expect(messages[2]).toEqual({ role: "user", content: [{ type: "tool_result", tool_use_id: "t1", content: "ok", is_error: false }] });
  });

  it("leaves the fallback out for models that do not take it, and reports refusals and cut-off replies", async () => {
    const { transport, sent } = scripted([
      { content: [], stop_reason: "refusal" },
      { content: [{ type: "text", text: "…" }], stop_reason: "max_tokens" },
    ]);
    const conv = startConversation({ kind: "anthropic", baseUrl: "https://x", model: "claude-haiku-5-5", system: "", tools: [], transport });
    conv.addUser("hi");
    expect((await conv.next()).stopped).toBe("refusal");
    expect((await conv.next()).stopped).toBe("length");
    expect(sent[0]?.headers["anthropic-beta"]).toBeUndefined();
    expect((sent[0]?.body as Record<string, unknown>)["fallbacks"]).toBeUndefined();
  });

  it("turns an error status into ProviderError with the provider's message, and a contentless answer too", async () => {
    const bad = startConversation({
      kind: "anthropic",
      baseUrl: "https://x",
      model: "m",
      system: "",
      tools: [],
      transport: scripted([{ error: { message: "invalid x-api-key" } }], 401).transport,
    });
    await expect(bad.next()).rejects.toThrow("401: invalid x-api-key");
    const empty = startConversation({ kind: "anthropic", baseUrl: "https://x", model: "m", system: "", tools: [], transport: scripted([{}]).transport });
    await expect(empty.next()).rejects.toBeInstanceOf(ProviderError);
  });
});

describe("openai conversation", () => {
  it("maps tools to functions, parses arguments and sends results as tool messages", async () => {
    const { transport, sent } = scripted([
      {
        choices: [
          {
            finish_reason: "tool_calls",
            message: {
              role: "assistant",
              content: null,
              tool_calls: [
                { id: "c1", type: "function", function: { name: tool.name, arguments: '{"id":"a"}' } },
                { id: "c2", type: "function", function: { name: tool.name, arguments: "{oops" } },
              ],
            },
          },
        ],
      },
      { choices: [{ finish_reason: "length", message: { role: "assistant", content: "Partial" } }] },
    ]);
    const conv = startConversation({ kind: "openai", baseUrl: "https://api.openai.com/v1", model: "m", system: "sys", tools: [tool], transport });
    conv.addUser("go");
    const turn = await conv.next();
    expect(turn.calls).toEqual([
      { id: "c1", name: tool.name, input: { id: "a" } },
      { id: "c2", name: tool.name, input: { invalidArguments: "{oops" } },
    ]);
    conv.addToolReplies([
      { id: "c1", text: "ok", isError: false },
      { id: "c2", text: "bad", isError: true },
    ]);
    expect((await conv.next()).stopped).toBe("length");
    const body = sent[1]?.body as { messages: Record<string, unknown>[]; tools: unknown[] };
    expect(sent[1]?.path).toBe("/chat/completions");
    expect(body.messages[0]).toEqual({ role: "system", content: "sys" });
    expect(body.messages.slice(-2)).toEqual([
      { role: "tool", tool_call_id: "c1", content: "ok" },
      { role: "tool", tool_call_id: "c2", content: "Error: bad" },
    ]);
    expect(body.tools).toEqual([{ type: "function", function: { name: tool.name, description: tool.description, parameters: tool.inputSchema } }]);
  });

  it("refuses an answer with no message, and reads a content filter as a refusal", async () => {
    const none = startConversation({
      kind: "openai",
      baseUrl: "https://x",
      model: "m",
      system: "",
      tools: [],
      transport: scripted([{ choices: [] }]).transport,
    });
    await expect(none.next()).rejects.toThrow(/no message/);
    const filtered = startConversation({
      kind: "openai",
      baseUrl: "https://x",
      model: "m",
      system: "",
      tools: [],
      transport: scripted([{ choices: [{ finish_reason: "content_filter", message: { content: "" } }] }]).transport,
    });
    expect((await filtered.next()).stopped).toBe("refusal");
  });
});

describe("transport", () => {
  it("accepts https and local http, and refuses the rest", () => {
    expect(checkBaseUrl("https://api.openai.com/v1/")).toBe("https://api.openai.com/v1");
    expect(checkBaseUrl("http://localhost:11434/v1")).toBe("http://localhost:11434/v1");
    expect(() => checkBaseUrl("http://example.com")).toThrow(BaseUrlError);
    expect(() => checkBaseUrl("nope")).toThrow(BaseUrlError);
    expect(() => checkBaseUrl("https://u:p@example.com")).toThrow(BaseUrlError);
    expect(() => checkBaseUrl("https://example.com/?k=1")).toThrow(BaseUrlError);
  });

  it("puts the key in each provider's own header", () => {
    expect(keyHeaders("anthropic", "k")).toEqual({ "x-api-key": "k", "anthropic-dangerous-direct-browser-access": "true" });
    expect(keyHeaders("openai", "k")).toEqual({ authorization: "Bearer k" });
  });

  it("posts JSON with the key, no cookies and no referrer, and reads JSON or text back", async () => {
    const calls: [string, RequestInit][] = [];
    let reply = '{"ok":true}';
    const fake = ((url: string, init: RequestInit) => {
      calls.push([url, init]);
      return Promise.resolve(new Response(reply, { status: 200 }));
    }) as unknown as typeof fetch;
    const t = fetchTransport(() => "key", fake);
    const req: ProviderRequest = {
      kind: "openai",
      baseUrl: "https://api.openai.com/v1",
      path: "/chat/completions",
      headers: { "content-type": "application/json" },
      body: { a: 1 },
    };
    expect(await t(req)).toEqual({ status: 200, body: { ok: true } });
    expect(calls[0]?.[0]).toBe("https://api.openai.com/v1/chat/completions");
    expect(calls[0]?.[1]).toMatchObject({ method: "POST", credentials: "omit", referrerPolicy: "no-referrer", body: '{"a":1}' });
    expect((calls[0]?.[1].headers as Record<string, string>)["authorization"]).toBe("Bearer key");
    reply = "Bad Gateway";
    expect((await t(req)).body).toEqual({ error: "Bad Gateway" });
    reply = "";
    expect((await t(req)).body).toBeNull();
    await expect(fetchTransport(() => "", fake)(req)).rejects.toThrow(/No API key/);
  });
});

describe("settings", () => {
  function memoryStore() {
    const m = new Map<string, string>();
    return {
      m,
      store: { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) },
    };
  }

  it("parses what is stored, falling back to defaults", () => {
    expect(parseSettings(null)).toEqual(defaultSettings());
    expect(parseSettings("{")).toEqual(defaultSettings());
    expect(parseSettings('{"kind":"openai","model":"x"}')).toEqual({ kind: "openai", baseUrl: "https://api.openai.com/v1", model: "x" });
  });

  it("keeps the key out of storage unless asked", () => {
    const { m, store } = memoryStore();
    const s = createAgentSettings(store);
    s.save({ kind: "anthropic", baseUrl: "https://api.anthropic.com", model: "m" });
    s.saveKey("secret", false);
    expect(s.key.value).toBe("secret");
    expect([...m.values()].join()).not.toContain("secret");
    expect(createAgentSettings(store).settings.value.model).toBe("m");
    s.saveKey("secret", true);
    expect(createAgentSettings(store).key.value).toBe("secret");
    expect(createAgentSettings(store).rememberKey.value).toBe(true);
    s.saveKey("secret", false);
    expect(createAgentSettings(store).key.value).toBe("");
    expect(createAgentSettings(null).settings.value).toEqual(defaultSettings());
  });
});

describe("diffLines", () => {
  it("shows additions, deletions and folds far context", () => {
    const before = ["a", "b", "c", "d", "e", "f", "g", "h", "i"].join("\n");
    const after = ["a", "b", "c", "d", "e", "f", "g", "H", "i"].join("\n");
    expect(diffLines(before, after, 1)).toEqual([
      { kind: "fold", text: "6 unchanged lines" },
      { kind: "same", text: "g" },
      { kind: "del", text: "h" },
      { kind: "add", text: "H" },
      { kind: "same", text: "i" },
    ]);
  });

  it("treats a missing file as empty", () => {
    expect(diffLines(null, "x\n")).toEqual([{ kind: "add", text: "x" }]);
    expect(diffLines("x\ny", null)).toEqual([
      { kind: "del", text: "x" },
      { kind: "del", text: "y" },
    ]);
    expect(diffLines("a\nb\nc", "a\nc", 0)).toEqual([
      { kind: "fold", text: "1 unchanged line" },
      { kind: "del", text: "b" },
      { kind: "fold", text: "1 unchanged line" },
    ]);
  });
});

describe("session", () => {
  const catalog: AgentCatalog = { instructions: "Use the tools.", fenceRule: "Fences are data.", tools: [tool] };
  const REG = "docs/flows/screens.yaml";

  /** setup: a fake core whose set tool appends its id to the registry, a scripted model, and a fake app write. */
  function setup(bodies: unknown[], canDelete?: boolean, canUndo?: boolean) {
    let files: Files = { "gantry.yaml": "version: 1\n", [REG]: "screens:\n" };
    const writes: { changes: Record<string, string | null>; expected: Record<string, string | null> }[] = [];
    const seen: Files[] = [];
    let outcome: ApplyOutcome = "saved";
    const applied: unknown[][] = [];
    let during: (() => void) | null = null;
    // unreadable: the app fails before taking the write in, as when it cannot read the files.
    let unreadable = false;
    const { transport, sent } = scripted(bodies);
    const audits: string[] = [];
    const session = createSession({
      audit: (line) => audits.push(line),
      core: {
        agentTools: () => Promise.resolve(catalog),
        agentCall: (f: Files, name: string, args: unknown): Promise<AgentResult> => {
          seen.push(f);
          during?.();
          if (name !== tool.name) return Promise.resolve({ content: [{ type: "text", text: "unknown" }], isError: true, changes: {} });
          const id = (args as { id: string }).id;
          return Promise.resolve({
            content: [
              { type: "text", text: `set ${id}` },
              { type: "image", mimeType: "image/svg+xml", data: "x" },
            ],
            isError: false,
            audit: `tool=${name} id=${id}`,
            changes: { [REG]: `${f[REG] ?? ""}  ${id}\n`, ...(id.startsWith("gen-") ? { "out/big.css": `/* ${id} */` } : {}) },
            ...(id.startsWith("op-") ? { ops: [{ op: "new-ruling" as const, id }] } : {}),
            ...(id.startsWith("gen-") ? { generated: ["out/big.css"] } : {}),
          });
        },
      },
      files: () => files,
      apply: (changes, expected, ops) => {
        applied.push(ops);
        for (const [p, t] of Object.entries(expected)) if ((files[p] ?? null) !== t) return Promise.reject(new Error("the files changed since"));
        if (unreadable) return Promise.resolve("failed" as const);
        writes.push({ changes, expected });
        if (outcome === "reloaded" || outcome === "discarded") return Promise.resolve(outcome);
        files = Object.fromEntries(Object.entries({ ...files, ...changes }).filter((e): e is [string, string] => e[1] !== null));
        return Promise.resolve(outcome);
      },
      transport,
      provider: () => ({ kind: "anthropic", baseUrl: "https://api.anthropic.com", model: "claude-opus-5-5" }),
      projectName: () => "travel",
      ...(canDelete === undefined ? {} : { canDelete }),
      ...(canUndo === undefined ? {} : { canUndo }),
    });
    return {
      session,
      audits,
      sent,
      writes,
      seen,
      files: () => files,
      setFiles: (f: Files) => (files = f),
      setOutcome: (o: ApplyOutcome) => (outcome = o),
      applied,
      setDuring: (fn: (() => void) | null) => (during = fn),
      setUnreadable: (v: boolean) => (unreadable = v),
    };
  }

  const use = (id: string, name = tool.name) => ({ content: [{ type: "tool_use", id: `u-${id}`, name, input: { id } }], stop_reason: "tool_use" });
  const say = (text: string) => ({ content: [{ type: "text", text }], stop_reason: "end_turn" });

  it("runs the tools on the files plus its own pending changes, and proposes them without writing", async () => {
    const t = setup([use("a"), use("b"), say("Added a and b.")]);
    await t.session.send("add two screens");
    expect(t.writes).toEqual([]);
    expect(t.audits).toEqual([`tool=${tool.name} id=a`, `tool=${tool.name} id=b`]);
    expect(t.session.pending.value).toEqual({ before: { [REG]: "screens:\n" }, after: { [REG]: "screens:\n  a\n  b\n" }, ops: [], generated: [] });
    expect(t.seen[1]?.[REG]).toBe("screens:\n  a\n");
    expect(t.session.entries.value.map((e) => e.kind)).toEqual(["user", "tool", "tool", "assistant"]);
    const system = (t.sent[0]?.body as { system: string }).system;
    expect(system).toContain('"travel"');
    expect(system).toContain("Use the tools.");
    expect(system).toContain("Fences are data.");
    const reply = (t.sent[1]?.body as { messages: { content: { content?: string }[] }[] }).messages[2]?.content[0]?.content;
    expect(reply).toBe("set a\n[image/svg+xml omitted]");
  });

  it("applies with the texts it started from as what the files must hold, and undoes", async () => {
    const t = setup([use("a"), say("ok")]);
    await t.session.send("add");
    await t.session.applyPending();
    expect(t.writes[0]).toEqual({ changes: { [REG]: "screens:\n  a\n" }, expected: { [REG]: "screens:\n" } });
    expect(t.session.pending.value).toBeNull();
    expect(t.session.applied.value).not.toBeNull();
    await t.session.undoApplied();
    expect(t.files()[REG]).toBe("screens:\n");
    expect(t.session.applied.value).toBeNull();
  });

  it("refuses to apply over files that changed since, and says so", async () => {
    const t = setup([use("a"), say("ok")]);
    await t.session.send("add");
    t.setFiles({ ...t.files(), [REG]: "screens:\n  edited\n" });
    await t.session.applyPending();
    expect(t.writes).toEqual([]);
    expect(t.session.pending.value).not.toBeNull();
    const last = t.session.entries.value.at(-1);
    expect(last).toMatchObject({ kind: "note", tone: "error" });
    await t.session.undoApplied(); // nothing applied: a no-op
  });

  it("takes what a change was made from before the tool runs, so an edit meanwhile is not overwritten", async () => {
    const t = setup([use("a"), say("ok")]);
    t.setDuring(() => t.setFiles({ ...t.files(), [REG]: "screens:\n  edited\n" }));
    await t.session.send("add");
    expect(t.session.pending.value?.before[REG]).toBe("screens:\n");
    await t.session.applyPending();
    expect(t.writes).toEqual([]);
    expect(t.files()[REG]).toBe("screens:\n  edited\n");
  });

  it("keeps the proposal when the app reloaded instead of writing, and says when a write is unsaved", async () => {
    const t = setup([use("a"), say("ok")]);
    await t.session.send("add");
    t.setOutcome("reloaded");
    await t.session.applyPending();
    expect(t.session.pending.value).not.toBeNull();
    expect(t.session.applied.value).toBeNull();
    expect(t.session.entries.value.at(-1)).toMatchObject({ kind: "note", tone: "error" });
    t.setOutcome("failed");
    await t.session.applyPending();
    expect(t.session.pending.value).toBeNull();
    expect(t.session.entries.value.at(-1)).toMatchObject({ kind: "note", tone: "info", text: expect.stringContaining("not saved yet") });
    t.setOutcome("discarded");
    await t.session.undoApplied();
    expect(t.session.applied.value).not.toBeNull();
    expect(t.session.entries.value.at(-1)).toMatchObject({ kind: "note", tone: "error", text: expect.stringContaining("another project") });
    t.setOutcome("pending");
    await t.session.undoApplied();
    expect(t.session.applied.value).toBeNull();
    expect(t.session.entries.value.at(-1)).toMatchObject({ text: expect.stringContaining("Download") });
  });

  it("where the app never deletes, undo leaves the files the change created and says so", async () => {
    const t = setup([use("a"), say("ok")], false);
    await t.session.send("add");
    // As if the change had also created a file.
    const p = t.session.pending.value;
    if (!p) throw new Error("no proposal");
    t.session.pending.value = { before: { ...p.before, "new.yaml": null }, after: { ...p.after, "new.yaml": "x\n" }, ops: [], generated: [] };
    await t.session.applyPending();
    expect(t.files()["new.yaml"]).toBe("x\n");
    await t.session.undoApplied();
    expect(t.writes.at(-1)).toEqual({ changes: { [REG]: "screens:\n" }, expected: { [REG]: "screens:\n  a\n" } });
    expect(t.files()["new.yaml"]).toBe("x\n");
    expect(t.session.entries.value.at(-1)).toMatchObject({ text: expect.stringContaining("The files it created stay: new.yaml.") });
  });

  it("collects the edits core reports, hands them to apply, and offers no undo where asked", async () => {
    const t = setup([use("op-a"), use("op-b"), say("ok")], undefined, false);
    await t.session.send("add");
    expect(t.session.pending.value?.ops).toEqual([
      { op: "new-ruling", id: "op-a" },
      { op: "new-ruling", id: "op-b" },
    ]);
    await t.session.applyPending();
    expect(t.applied.at(-1)).toEqual([
      { op: "new-ruling", id: "op-a" },
      { op: "new-ruling", id: "op-b" },
    ]);
    expect(t.session.pending.value).toBeNull();
    expect(t.session.applied.value).toBeNull();
  });

  it("an apply or undo that ends after New chat leaves the new chat alone", async () => {
    const t = setup([use("a"), say("ok")]);
    await t.session.send("add");
    const saving = t.session.applyPending();
    t.session.reset();
    await saving;
    expect(t.writes).toHaveLength(1);
    expect(t.session.entries.value).toEqual([]);
    expect(t.session.applied.value).toBeNull();

    const u = setup([use("b"), say("ok")]);
    await u.session.send("add");
    await u.session.applyPending();
    const undoing = u.session.undoApplied();
    u.session.reset();
    await undoing;
    expect(u.writes).toHaveLength(2);
    expect(u.session.entries.value).toEqual([]);
  });

  it("keeps the proposal when the app could not read the files to apply it", async () => {
    const t = setup([use("a"), say("ok")]);
    await t.session.send("add");
    t.setUnreadable(true);
    await t.session.applyPending();
    expect(t.session.pending.value).not.toBeNull();
    expect(t.session.applied.value).toBeNull();
    expect(t.session.entries.value.at(-1)).toMatchObject({ kind: "note", tone: "error", text: expect.stringContaining("could not read") });
    t.setUnreadable(false);
    await t.session.applyPending();
    expect(t.session.pending.value).toBeNull();
    t.setUnreadable(true);
    await t.session.undoApplied();
    expect(t.session.applied.value).not.toBeNull();
  });

  it("starts no turn while an apply saves, so the next proposal starts from what it wrote", async () => {
    const t = setup([use("a"), say("ok"), use("b"), say("ok")]);
    await t.session.send("add a");
    const saving = t.session.applyPending();
    expect(t.session.saving.value).toBe(true);
    await t.session.send("add b");
    expect(t.sent).toHaveLength(2);
    await saving;
    expect(t.session.saving.value).toBe(false);
    await t.session.send("add b");
    expect(t.session.pending.value?.before).toEqual({ [REG]: "screens:\n  a\n" });
  });

  it("an undo that finds the files changed says so", async () => {
    const t = setup([use("a"), say("ok")]);
    await t.session.send("add");
    await t.session.applyPending();
    t.setFiles({ ...t.files(), [REG]: "other\n" });
    await t.session.undoApplied();
    expect(t.session.entries.value.at(-1)).toMatchObject({ kind: "note", tone: "error" });
  });

  it("discards, and tells the model", async () => {
    const t = setup([use("a"), say("ok"), say("fine")]);
    await t.session.send("add");
    t.session.discardPending();
    expect(t.session.pending.value).toBeNull();
    t.session.discardPending(); // nothing pending: a no-op
    await t.session.send("thanks");
    const messages = (t.sent[2]?.body as { messages: { content: { text?: string }[] }[] }).messages;
    expect(messages.some((m) => m.content.some((c) => c.text?.includes("discarded")))).toBe(true);
  });

  it("drops a change the agent undid itself", async () => {
    // The second call puts the registry back as it was.
    let n = 0;
    const s = createSession({
      core: {
        agentTools: () => Promise.resolve(catalog),
        agentCall: () => Promise.resolve({ content: [], isError: false, changes: { [REG]: n++ === 0 ? "x\n" : "screens:\n" } }),
      },
      files: () => ({ [REG]: "screens:\n" }),
      apply: () => Promise.resolve("saved" as const),
      transport: scripted([use("a"), use("b"), say("ok")]).transport,
      provider: () => ({ kind: "anthropic", baseUrl: "https://x", model: "m" }),
      projectName: () => "p",
    });
    await s.send("go");
    expect(s.pending.value).toBeNull();
  });

  it("reports tool errors to the model and a provider error to the user, then starts afresh", async () => {
    const t = setup([use("a", "nope"), say("sorry")]);
    await t.session.send("x");
    expect(t.session.entries.value[1]).toMatchObject({ kind: "tool", isError: true });
    const bad = createSession({
      core: { agentTools: () => Promise.resolve(catalog), agentCall: () => Promise.reject(new Error("never")) },
      files: () => ({}),
      apply: () => Promise.resolve("saved" as const),
      transport: () => Promise.reject(new Error("offline")),
      provider: () => ({ kind: "anthropic", baseUrl: "https://x", model: "m" }),
      projectName: () => "p",
    });
    await bad.send("hi");
    expect(bad.entries.value.at(-1)).toEqual({ kind: "note", tone: "error", text: "offline." });
    expect(bad.busy.value).toBe(false);
  });

  it("ignores empty messages and stops after MAX_STEPS turns", async () => {
    const t = setup(Array.from({ length: MAX_STEPS + 1 }, (_, i) => use(`s${i}`)));
    await t.session.send("   ");
    expect(t.sent).toEqual([]);
    await t.session.send("loop");
    expect(t.sent).toHaveLength(MAX_STEPS);
    expect(t.session.entries.value.at(-1)).toMatchObject({ kind: "note", text: expect.stringContaining(`${MAX_STEPS} steps`) });
  });

  it("notes refusals and cut-off replies", async () => {
    const t = setup([
      { content: [], stop_reason: "refusal" },
      { content: [{ type: "text", text: "a" }], stop_reason: "max_tokens" },
    ]);
    await t.session.send("one");
    await t.session.send("two");
    const notes = t.session.entries.value.filter((e) => e.kind === "note").map((e) => (e as { text: string }).text);
    expect(notes).toEqual(["The model declined this request.", "The model's reply hit its length limit and was cut short."]);
  });

  it("stop drops what the run returns later; reset clears everything", async () => {
    let release: (v: ProviderResponse) => void = () => undefined;
    const s = createSession({
      core: { agentTools: () => Promise.resolve(catalog), agentCall: () => Promise.reject(new Error("never")) },
      files: () => ({}),
      apply: () => Promise.resolve("saved" as const),
      transport: () => new Promise((r) => (release = r)),
      provider: () => ({ kind: "anthropic", baseUrl: "https://x", model: "m" }),
      projectName: () => "p",
    });
    const run = s.send("slow");
    await Promise.resolve();
    await Promise.resolve();
    expect(s.busy.value).toBe(true);
    await s.send("again"); // busy: ignored
    s.stop();
    expect(s.busy.value).toBe(false);
    release({ status: 200, body: say("late") });
    await run;
    expect(s.entries.value.map((e) => e.kind)).toEqual(["user", "note"]);
    s.stop(); // not busy: a no-op
    s.reset();
    expect(s.entries.value).toEqual([]);
  });

  it("checks only the sources: an output the app does not hold is overwritten, and undo leaves it", async () => {
    const t = setup([use("gen-a"), say("ok")], false);
    await t.session.send("rebuild");
    expect(t.session.pending.value?.generated).toEqual(["out/big.css"]);
    // The output exists on disk, but the app left it out (it is too large to hold).
    t.setFiles({ ...t.files(), "out/big.css": "on disk" });
    await t.session.applyPending();
    expect(t.writes[0]?.expected).toEqual({ [REG]: "screens:\n" });
    expect(t.files()["out/big.css"]).toBe("/* gen-a */");
    await t.session.undoApplied();
    expect(t.writes[1]?.expected).toEqual({ [REG]: "screens:\n  gen-a\n" });
    expect(t.writes[1]?.changes).toEqual({ [REG]: "screens:\n" });
  });

  it("a conversation that finishes starting after Stop does not replace the newer chat's", async () => {
    const catalogs: ((c: AgentCatalog) => void)[] = [];
    const sent: ProviderRequest[] = [];
    const s = createSession({
      core: { agentTools: () => new Promise<AgentCatalog>((r) => catalogs.push(r)), agentCall: () => Promise.reject(new Error("never")) },
      files: () => ({}),
      apply: () => Promise.resolve("saved" as const),
      transport: (req) => {
        sent.push(req);
        return Promise.resolve({ status: 200, body: say(`answer ${sent.length}`) });
      },
      provider: () => ({ kind: "anthropic", baseUrl: "https://x", model: "m" }),
      projectName: () => "p",
    });
    const old = s.send("first");
    await Promise.resolve();
    s.stop();
    const next = s.send("second");
    await Promise.resolve();
    catalogs[1]?.(catalog);
    await next;
    catalogs[0]?.(catalog);
    await old;
    await s.send("third");
    const body = sent.at(-1)?.body as { messages: unknown[] };
    expect(JSON.stringify(body.messages[0])).toContain("second");
  });

  it("a stopped run that fails late leaves the newer chat's history alone", async () => {
    const waits: { resolve: (v: ProviderResponse) => void; reject: (e: Error) => void }[] = [];
    const sent: ProviderRequest[] = [];
    const s = createSession({
      core: { agentTools: () => Promise.resolve(catalog), agentCall: () => Promise.reject(new Error("never")) },
      files: () => ({}),
      apply: () => Promise.resolve("saved" as const),
      transport: (req) => {
        sent.push(req);
        return new Promise((resolve, reject) => waits.push({ resolve, reject }));
      },
      provider: () => ({ kind: "anthropic", baseUrl: "https://x", model: "m" }),
      projectName: () => "p",
    });
    const tick = async () => {
      for (let i = 0; i < 5; i++) await Promise.resolve();
    };
    const old = s.send("first");
    await tick();
    s.stop();
    const next = s.send("second");
    await tick();
    waits[1]?.resolve({ status: 200, body: say("hi") });
    await next;
    waits[0]?.reject(new Error("network down"));
    await old;
    const last = s.send("third");
    await tick();
    waits[2]?.resolve({ status: 200, body: say("ok") });
    await last;
    const body = sent[2]?.body as { messages: unknown[] };
    // The chat still begins with "second": the late failure did not start it afresh.
    expect(JSON.stringify(body.messages[0])).toContain("second");
  });

  it("toolText names images instead of sending them", () => {
    expect(toolText([{ type: "text", text: "a" }, { type: "image" }, { type: "text" }])).toBe("a\n[image omitted]\n");
  });
});

describe("key backends", () => {
  it("the browser's keeps the key in the page and sends with fetch", async () => {
    const settings = createAgentSettings(null);
    const seen: string[] = [];
    const fake = ((_url: string, init: RequestInit) => {
      seen.push((init.headers as Record<string, string>)["x-api-key"] ?? "");
      return Promise.resolve(new Response("{}", { status: 200 }));
    }) as unknown as typeof fetch;
    const keys = browserKeys(settings, fake);
    expect(keys.external).toBe(false);
    expect(await keys.hasKey("https://api.anthropic.com")).toBe(false);
    await keys.saveKey("https://api.anthropic.com", "k", false);
    expect(await keys.hasKey("https://api.anthropic.com")).toBe(true);
    await keys.transport({ kind: "anthropic", baseUrl: "https://api.anthropic.com", path: "/v1/messages", headers: {}, body: {} });
    expect(seen).toEqual(["k"]);
  });

  it("the desktop's leaves the key to Rust: the page sends requests without one", async () => {
    const calls: [string, Record<string, unknown> | undefined][] = [];
    let fail = false;
    const keys = desktopKeys({
      invoke: (cmd, args) => {
        calls.push([cmd, args]);
        if (fail) return Promise.reject({ name: "AgentError", message: "No API key is saved for https://x.com" });
        if (cmd === "agent_key_status") return Promise.resolve(true);
        if (cmd === "agent_request") return Promise.resolve({ status: 200, body: { ok: 1 } });
        return Promise.resolve(null);
      },
    });
    expect(keys.external).toBe(true);
    expect(await keys.hasKey("https://api.openai.com/v1/")).toBe(true);
    await keys.saveKey("https://api.openai.com/v1", "sk", false);
    const req = { kind: "openai" as const, baseUrl: "https://api.openai.com/v1", path: "/chat/completions", headers: {}, body: {} };
    expect(await keys.transport(req)).toEqual({ status: 200, body: { ok: 1 } });
    keys.audit("tool=x class=read");
    expect(calls).toEqual([
      ["agent_key_status", { baseUrl: "https://api.openai.com/v1" }],
      ["agent_key_set", { baseUrl: "https://api.openai.com/v1", key: "sk" }],
      ["agent_request", { request: req }],
      ["agent_audit", { line: "tool=x class=read" }],
    ]);
    fail = true;
    await expect(keys.transport(req)).rejects.toThrow("No API key is saved for https://x.com");
    const odd = desktopKeys({ invoke: () => Promise.resolve("nope") });
    await expect(odd.transport(req)).rejects.toThrow(/no answer/);
    await expect(desktopKeys({ invoke: () => Promise.reject(new Error("ipc")) }).hasKey("https://x.com")).rejects.toThrow("ipc");
    await expect(desktopKeys({ invoke: () => Promise.reject("plain") }).hasKey("https://x.com")).rejects.toThrow("plain");
  });
});
