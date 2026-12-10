// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The agent panel's settings. The provider, address and model are kept in
// local storage; the key is not, unless the user asks: by default it lives
// in this tab's memory and is gone when the tab closes.

import { signal } from "@preact/signals";

import { DEFAULT_BASE_URLS, DEFAULT_MODELS } from "./providers.ts";
import type { ProviderKind } from "./providers.ts";

export interface AgentSettings {
  kind: ProviderKind;
  baseUrl: string;
  model: string;
}

const SETTINGS_KEY = "gantry.agent.settings";
const KEY_KEY = "gantry.agent.key";

export function defaultSettings(kind: ProviderKind = "anthropic"): AgentSettings {
  return {
    kind,
    baseUrl: DEFAULT_BASE_URLS[kind],
    model: DEFAULT_MODELS[kind],
  };
}

/** parseSettings reads stored settings, falling back to the defaults for anything missing or malformed. */
export function parseSettings(raw: string | null): AgentSettings {
  try {
    const v: unknown = raw ? JSON.parse(raw) : null;
    if (typeof v !== "object" || v === null) return defaultSettings();
    const o = v as Record<string, unknown>;
    const kind: ProviderKind = o["kind"] === "openai" ? "openai" : "anthropic";
    const base = defaultSettings(kind);
    return {
      kind,
      baseUrl: typeof o["baseUrl"] === "string" && o["baseUrl"] !== "" ? o["baseUrl"] : base.baseUrl,
      model: typeof o["model"] === "string" ? o["model"] : base.model,
    };
  } catch {
    return defaultSettings();
  }
}

/** Storage is local storage, or a stand-in where there is none. */
type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">;

function storage(): Store | null {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null; // storage refused, as in some private windows
  }
}

export function createAgentSettings(store: Store | null = storage()) {
  const settings = signal<AgentSettings>(parseSettings(store?.getItem(SETTINGS_KEY) ?? null));
  const remembered = store?.getItem(KEY_KEY) ?? "";
  const key = signal(remembered);
  const rememberKey = signal(remembered !== "");

  /** save keeps the provider, address and model. */
  function save(next: AgentSettings): void {
    settings.value = next;
    store?.setItem(SETTINGS_KEY, JSON.stringify(next));
  }

  /** saveKey keeps the browser's key in memory, and in storage only when remember is set. */
  function saveKey(nextKey: string, remember: boolean): void {
    key.value = nextKey;
    rememberKey.value = remember;
    if (remember && nextKey) store?.setItem(KEY_KEY, nextKey);
    else store?.removeItem(KEY_KEY);
  }

  return { settings, key, rememberKey, save, saveKey };
}

export type AgentSettingsStore = ReturnType<typeof createAgentSettings>;
