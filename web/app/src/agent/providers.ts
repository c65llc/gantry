// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The model side of the agent chat panel: one Conversation per chat, kept
// in the provider's own message format so nothing a provider returns is
// lost between turns (Anthropic's thinking blocks must go back unchanged).
// Requests go through a Transport, never fetch directly: in the browser the
// transport adds the key the user typed; in the desktop app Rust holds the
// key and adds it itself, so the page never sees it (docs/specs/2026-12-10-agent-chat-panel-design.md).

import type { AgentTool } from "@c65llc/gantry-core";

/** Which wire format a provider speaks. */
export type ProviderKind = "anthropic" | "openai";

/** One HTTP request to a provider, without its key: the transport adds that. */
export interface ProviderRequest {
  kind: ProviderKind;
  /** The provider's base URL, as the settings name it. */
  baseUrl: string;
  /** The path under baseUrl, such as /v1/messages. */
  path: string;
  /** Headers other than the key's. */
  headers: Record<string, string>;
  body: unknown;
}

/** A provider's answer: its HTTP status and parsed JSON body. */
export interface ProviderResponse {
  status: number;
  body: unknown;
}

/** Sends one request, adding the key, and returns the answer. */
export type Transport = (req: ProviderRequest) => Promise<ProviderResponse>;

/** A tool call the model asked for. input is its parsed arguments. */
export interface ToolCall {
  id: string;
  name: string;
  input: unknown;
}

/** What the model said in one turn, and the tools it wants run. */
export interface Turn {
  text: string;
  calls: ToolCall[];
  /** The model stopped without finishing: refused, or hit its output limit. */
  stopped?: "refusal" | "length";
}

/** A tool call's result, as the model will read it. */
export interface ToolReply {
  id: string;
  text: string;
  isError: boolean;
}

/** One chat with a model, holding its history in the provider's own format. */
export interface Conversation {
  addUser(text: string): void;
  addToolReplies(replies: ToolReply[]): void;
  /** Asks the model for its next turn and appends it to the history. */
  next(): Promise<Turn>;
}

/** A provider refused a request: bad key, unknown model, rate limit… */
export class ProviderError extends Error {
  override name = "ProviderError";
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export interface ConversationOptions {
  kind: ProviderKind;
  baseUrl: string;
  model: string;
  system: string;
  tools: AgentTool[];
  transport: Transport;
}

/** startConversation begins a chat with the provider opts.kind names. */
export function startConversation(opts: ConversationOptions): Conversation {
  return opts.kind === "anthropic" ? anthropic(opts) : openai(opts);
}

/** DEFAULT_BASE_URLS are each provider's own API. */
export const DEFAULT_BASE_URLS: Record<ProviderKind, string> = {
  anthropic: "https://api.anthropic.com",
  openai: "https://api.openai.com/v1",
};

/** DEFAULT_MODELS are offered when the user names none; OpenAI-compatible endpoints vary too much to guess. */
export const DEFAULT_MODELS: Record<ProviderKind, string> = {
  anthropic: "claude-opus-5-5",
  openai: "",
};

const MAX_TOKENS = 16_000;

/**
 * Models that take Anthropic's server-side refusal fallback: a declined
 * request is re-run on a fallback model in the same call instead of
 * stopping the chat.
 */
const FALLBACK_MODELS = new Set(["claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5", "claude-fable-5-1", "claude-fable-5-2"]);
const FALLBACK_BETA = "server-side-fallback-2026-07-01";

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/** errorMessage digs the provider's own message out of an error body. */
function errorMessage(body: unknown): string {
  if (isRecord(body)) {
    const err = body["error"];
    if (isRecord(err) && typeof err["message"] === "string") return err["message"];
    if (typeof err === "string") return err;
    if (typeof body["message"] === "string") return body["message"];
  }
  return "the provider gave no reason";
}

async function send(opts: ConversationOptions, path: string, headers: Record<string, string>, body: unknown): Promise<unknown> {
  const res = await opts.transport({
    kind: opts.kind,
    baseUrl: opts.baseUrl,
    path,
    headers,
    body,
  });
  if (res.status < 200 || res.status >= 300) throw new ProviderError(res.status, `${res.status}: ${errorMessage(res.body)}`);
  return res.body;
}

function anthropic(opts: ConversationOptions): Conversation {
  const messages: { role: "user" | "assistant"; content: unknown[] }[] = [];
  const tools = opts.tools.map((t) => ({
    name: t.name,
    description: t.description,
    input_schema: t.inputSchema,
  }));
  const fallback = FALLBACK_MODELS.has(opts.model);
  return {
    addUser(text) {
      messages.push({ role: "user", content: [{ type: "text", text }] });
    },
    addToolReplies(replies) {
      // Every result of one turn goes back in one user message.
      messages.push({
        role: "user",
        content: replies.map((r) => ({
          type: "tool_result",
          tool_use_id: r.id,
          content: r.text,
          is_error: r.isError,
        })),
      });
    },
    async next() {
      const headers: Record<string, string> = {
        "anthropic-version": "2023-06-01",
        "content-type": "application/json",
      };
      if (fallback) headers["anthropic-beta"] = FALLBACK_BETA;
      const body = await send(opts, "/v1/messages", headers, {
        model: opts.model,
        max_tokens: MAX_TOKENS,
        system: opts.system,
        tools,
        messages,
        ...(fallback ? { fallbacks: "default" } : {}),
      });
      if (!isRecord(body) || !Array.isArray(body["content"])) throw new ProviderError(200, "the provider's answer had no content");
      const content = body["content"] as unknown[];
      // The whole content goes back unchanged, thinking and fallback blocks included.
      messages.push({ role: "assistant", content });
      const turn: Turn = { text: "", calls: [] };
      const texts: string[] = [];
      for (const block of content) {
        if (!isRecord(block)) continue;
        if (block["type"] === "text" && typeof block["text"] === "string") texts.push(block["text"]);
        if (block["type"] === "tool_use" && typeof block["id"] === "string" && typeof block["name"] === "string") {
          turn.calls.push({
            id: block["id"],
            name: block["name"],
            input: block["input"] ?? {},
          });
        }
      }
      turn.text = texts.join("\n\n");
      if (body["stop_reason"] === "refusal") turn.stopped = "refusal";
      if (body["stop_reason"] === "max_tokens") turn.stopped = "length";
      return turn;
    },
  };
}

function openai(opts: ConversationOptions): Conversation {
  const messages: Record<string, unknown>[] = [{ role: "system", content: opts.system }];
  const tools = opts.tools.map((t) => ({
    type: "function",
    function: {
      name: t.name,
      description: t.description,
      parameters: t.inputSchema,
    },
  }));
  return {
    addUser(text) {
      messages.push({ role: "user", content: text });
    },
    addToolReplies(replies) {
      for (const r of replies)
        messages.push({
          role: "tool",
          tool_call_id: r.id,
          content: r.isError ? `Error: ${r.text}` : r.text,
        });
    },
    async next() {
      const body = await send(opts, "/chat/completions", { "content-type": "application/json" }, { model: opts.model, messages, tools });
      const choice = isRecord(body) && Array.isArray(body["choices"]) ? (body["choices"][0] as unknown) : undefined;
      const message = isRecord(choice) ? choice["message"] : undefined;
      if (!isRecord(choice) || !isRecord(message)) throw new ProviderError(200, "the provider's answer had no message");
      messages.push(message);
      const turn: Turn = {
        text: typeof message["content"] === "string" ? message["content"] : "",
        calls: [],
      };
      for (const call of Array.isArray(message["tool_calls"]) ? message["tool_calls"] : []) {
        if (!isRecord(call) || typeof call["id"] !== "string" || !isRecord(call["function"])) continue;
        const fn = call["function"];
        if (typeof fn["name"] !== "string") continue;
        let input: unknown;
        try {
          input = typeof fn["arguments"] === "string" && fn["arguments"] !== "" ? JSON.parse(fn["arguments"]) : {};
        } catch {
          // Unparseable arguments still reach the tool, which refuses them and says why.
          input = { invalidArguments: fn["arguments"] };
        }
        turn.calls.push({ id: call["id"], name: fn["name"], input });
      }
      if (choice["finish_reason"] === "length") turn.stopped = "length";
      if (choice["finish_reason"] === "content_filter") turn.stopped = "refusal";
      return turn;
    },
  };
}
