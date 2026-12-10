// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The browser's way to reach a provider: fetch, with the key the user typed
// added here and nowhere else. The page's CSP (vite.config.ts) lets fetch
// reach only the providers' own hosts and the user's own machine.

import type { ProviderRequest, ProviderResponse, Transport } from "./providers.ts";

/** The base URL is not one the panel will send a key to. */
export class BaseUrlError extends Error {
  override name = "BaseUrlError";
}

/**
 * checkBaseUrl returns url without a trailing slash, or throws BaseUrlError
 * unless it is https, or http to this machine (a local model server).
 */
export function checkBaseUrl(url: string): string {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    throw new BaseUrlError(`${JSON.stringify(url)} is not a URL; give the provider's API address, such as https://api.openai.com/v1.`);
  }
  const local = ["localhost", "127.0.0.1", "[::1]"].includes(parsed.hostname);
  if (parsed.protocol !== "https:" && !(parsed.protocol === "http:" && local)) {
    throw new BaseUrlError(`${parsed.origin} is not https; Gantry sends keys only over https, or to a model server on this machine.`);
  }
  if (parsed.username || parsed.password || parsed.search || parsed.hash) {
    throw new BaseUrlError("The API address must not hold a user name, password, query or fragment.");
  }
  return parsed.href.replace(/\/+$/, "");
}

/** keyHeaders are the headers that carry key for a provider of kind. */
export function keyHeaders(kind: ProviderRequest["kind"], key: string): Record<string, string> {
  if (kind === "anthropic") {
    // The header Anthropic requires before it answers a page directly.
    return {
      "x-api-key": key,
      "anthropic-dangerous-direct-browser-access": "true",
    };
  }
  return { authorization: `Bearer ${key}` };
}

/** fetchTransport sends requests with fetch, adding the key getKey gives. */
export function fetchTransport(getKey: () => string, doFetch: typeof fetch = (...a) => fetch(...a)): Transport {
  return async (req: ProviderRequest): Promise<ProviderResponse> => {
    const key = getKey();
    if (!key) throw new Error("No API key is set: open the agent's settings and paste one.");
    const res = await doFetch(`${checkBaseUrl(req.baseUrl)}${req.path}`, {
      method: "POST",
      headers: { ...req.headers, ...keyHeaders(req.kind, key) },
      body: JSON.stringify(req.body),
      credentials: "omit",
      referrerPolicy: "no-referrer",
    });
    let body: unknown;
    const text = await res.text();
    try {
      body = text === "" ? null : JSON.parse(text);
    } catch {
      body = { error: text.slice(0, 500) };
    }
    return { status: res.status, body };
  };
}
