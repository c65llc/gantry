// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Where the agent panel's key lives, and so how its requests are sent. In
// the browser the key is the page's (settings.ts) and fetch carries it; in
// the desktop app it is in the OS keychain, which only Rust reads, and
// Rust sends each request (web/desktop/src-tauri/src/agent.rs): the page
// never holds it.

import type { ProviderRequest, ProviderResponse, Transport } from "./providers.ts";
import type { AgentSettingsStore } from "./settings.ts";
import { checkBaseUrl, fetchTransport } from "./transport.ts";

export interface KeyBackend {
  /** True when keys live outside the page, in the OS keychain. */
  external: boolean;
  transport: Transport;
  /** Whether a key is ready for baseUrl. */
  hasKey(baseUrl: string): Promise<boolean>;
  /** Saves key for baseUrl; remember is the browser's choice to keep it past the tab. */
  saveKey(baseUrl: string, key: string, remember: boolean): Promise<void>;
  /** Logs a tool call's audit line: the browser's console, or the desktop app's stderr. */
  audit(line: string): void;
}

/** browserKeys keeps the key in the page, in memory or (when asked) local storage. */
export function browserKeys(settings: AgentSettingsStore, doFetch?: typeof fetch): KeyBackend {
  return {
    external: false,
    transport: fetchTransport(() => settings.key.value, doFetch),
    hasKey: () => Promise.resolve(settings.key.value !== ""),
    saveKey: (_baseUrl, key, remember) => {
      settings.saveKey(key, remember);
      return Promise.resolve();
    },
    audit: (line) => console.info(line),
  };
}

/** The one end of Tauri the desktop backend needs. */
export interface Invoker {
  invoke(cmd: string, args?: Record<string, unknown>): Promise<unknown>;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/** asError is Rust's refusal ({name, message}) as an Error with that message. */
function asError(err: unknown): Error {
  if (isRecord(err) && typeof err["message"] === "string") return new Error(err["message"]);
  return err instanceof Error ? err : new Error(String(err));
}

async function call(bridge: Invoker, cmd: string, args: Record<string, unknown>): Promise<unknown> {
  try {
    return await bridge.invoke(cmd, args);
  } catch (err) {
    throw asError(err);
  }
}

/** desktopKeys leaves the key to Rust and the keychain. */
export function desktopKeys(bridge: Invoker): KeyBackend {
  return {
    external: true,
    transport: async (req: ProviderRequest): Promise<ProviderResponse> => {
      const res = await call(bridge, "agent_request", { request: req });
      if (!isRecord(res) || typeof res["status"] !== "number") throw new Error("The desktop app gave no answer from the provider.");
      return { status: res["status"], body: res["body"] ?? null };
    },
    hasKey: async (baseUrl) => (await call(bridge, "agent_key_status", { baseUrl: checkBaseUrl(baseUrl) })) === true,
    saveKey: async (baseUrl, key) => {
      await call(bridge, "agent_key_set", { baseUrl: checkBaseUrl(baseUrl), key });
    },
    audit: (line) => void call(bridge, "agent_audit", { line }).catch(() => console.info(line)),
  };
}
