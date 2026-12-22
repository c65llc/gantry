// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Live demos: /app/?demo=<name> opens one of the suite's example projects,
// which uijig.com publishes as one JSON document at /demos/<name>.json
// ({name, files, blobs}; ui-jig's scripts/bundle-demo.mjs writes them). The
// walkthroughs embed the app this way, so a reader can click through the
// example they are reading about. The project opens in memory, as the
// bundled example does: edits stay in the tab. Only that one origin is ever
// read, and only a plain name is accepted, so the address cannot point the
// app at anything else.

import type { Files } from "@c65llc/gantry-core";

export const DEMO_ORIGIN = "https://uijig.com";

const NAME = /^[a-z0-9][a-z0-9-]{0,63}$/;

export interface Demo {
  name: string;
  files: Files;
  /** Binary files by path, as bytes (base64 in the document). */
  blobs: Record<string, Uint8Array>;
}

/** demoName is the ?demo= of a location's search, or null when it has none or it is not a plain name. */
export function demoName(search: string): string | null {
  const name = new URLSearchParams(search).get("demo");
  return name && NAME.test(name) ? name : null;
}

// The demo each project opened from one holds. By project, not by the address:
// ?demo= stays there after the demo is closed and another project is opened.
const demoOf = new WeakMap<object, string>();

/** holdsDemo records that host holds the demo name, and returns host. */
export function holdsDemo<H extends object>(host: H, name: string): H {
  demoOf.set(host, name);
  return host;
}

/** demoIn is the demo host holds, or null when it holds a project of another kind. */
export function demoIn(host: object | null): string | null {
  return (host && demoOf.get(host)) ?? null;
}

/** fetchDemo reads the demo's document from uijig.com and checks its shape. Its errors say what to do next. */
export async function fetchDemo(name: string, get: typeof fetch = fetch, origin: string = DEMO_ORIGIN): Promise<Demo> {
  if (!NAME.test(name)) throw new Error(`"${name}" is not a demo name. Check the link's ?demo= part.`);
  const url = `${origin}/demos/${name}.json`;
  let res: Response;
  try {
    res = await get(url, { credentials: "omit" });
  } catch (err) {
    throw new Error(`The ${name} demo could not be downloaded from ${url} (${String(err)}). Check your connection and reload.`, { cause: err });
  }
  if (!res.ok) throw new Error(`There is no ${name} demo at ${url} (HTTP ${res.status}). Check the link's ?demo= part.`);
  const doc: unknown = await res.json().catch(() => null);
  if (!isBundle(doc)) throw new Error(`The ${name} demo at ${url} is not a project the app can open. Reload, or open the example from its download instead.`);
  const blobs: Record<string, Uint8Array> = {};
  for (const [path, b64] of Object.entries(doc.blobs ?? {})) blobs[path] = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
  return { name: doc.name, files: doc.files, blobs };
}

interface Bundle {
  name: string;
  files: Record<string, string>;
  blobs?: Record<string, string>;
}

function isBundle(doc: unknown): doc is Bundle {
  if (typeof doc !== "object" || doc === null) return false;
  const d = doc as Record<string, unknown>;
  const strings = (v: unknown) => typeof v === "object" && v !== null && Object.values(v).every((s) => typeof s === "string");
  return typeof d.name === "string" && NAME.test(d.name) && strings(d.files) && (d.blobs === undefined || strings(d.blobs));
}
