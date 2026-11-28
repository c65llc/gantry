// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The real gantry.wasm for the app's unit tests, run in a worker thread
// through the same client the browser uses (web/core's node transport),
// and the fixtures they read it on. Needs `make wasm` and a build of
// web/core, as `make web-test` does first.

import { mkdirSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { Worker } from "node:worker_threads";

import { createClient } from "@c65llc/gantry-core";
import type { Files, GantryCore, TransportFactory } from "@c65llc/gantry-core";

import { HEAD_BYTES } from "../../src/host/host.ts";

const here = dirname(fileURLToPath(import.meta.url));
const coreDir = join(here, "../../../core");

/**
 * transport is web/core's node transport (test/node-transport.ts), with
 * its paths worked out from here: under jsdom, Vitest gives a module
 * outside web/app an http: import.meta.url, which a worker thread cannot
 * load, but this file keeps its file: one.
 */
const transport: TransportFactory = (events) => {
  const worker = new Worker(join(coreDir, "test/node-worker.ts"));
  worker.on("message", events.message);
  worker.on("error", events.crash);
  worker.on("exit", (code) => events.crash(new Error(`worker exited with code ${code}`)));
  worker.postMessage({
    type: "init",
    wasmUrl: pathToFileURL(join(coreDir, "dist/gantry.wasm")).href,
    wasmExecUrl: pathToFileURL(join(coreDir, "dist/wasm_exec.js")).href,
  });
  return {
    post: (msg) => worker.postMessage(msg),
    terminate: () => void worker.terminate(),
  };
};

export function realCore(): GantryCore {
  return createClient(transport);
}

/** The repository's examples/ directory: a path, not a URL, as under jsdom the global URL is jsdom's. */
export const examples = join(here, "../../../../examples");

/** readTree is every file under dir, by slash path, as bytes. */
export function readTree(dir: string): Map<string, Uint8Array> {
  const out = new Map<string, Uint8Array>();
  for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue;
    const abs = join(entry.parentPath, entry.name);
    out.set(relative(dir, abs).split(sep).join("/"), new Uint8Array(readFileSync(abs)));
  }
  return out;
}

/** writeTree writes files (text or bytes) under a new temporary directory and returns it. */
export function writeTree(files: Record<string, string | Uint8Array>): string {
  const dir = mkdtempSync(join(tmpdir(), "gantry-app-"));
  for (const [name, data] of Object.entries(files)) {
    mkdirSync(join(dir, ...name.split("/").slice(0, -1)), { recursive: true });
    writeFileSync(join(dir, ...name.split("/")), data);
  }
  return dir;
}

const decoder = new TextDecoder();

/**
 * scopedByHand reads the folder all as docs/reference/core.md says a host
 * does, written out step by step: list it with only gantry.yaml (and
 * starboard.yaml, airframe.yaml) read, scope, read the manifest in when it is listed and
 * scope again, then read each of read in full and each of heads to
 * HEAD_BYTES.
 */
export async function scopedByHand(core: GantryCore, all: ReadonlyMap<string, Uint8Array>): Promise<Files> {
  const text = (name: string) => decoder.decode(all.get(name) ?? new Uint8Array());
  const listing: Files = {};
  for (const name of all.keys()) listing[name] = "";
  for (const name of ["gantry.yaml", "starboard.yaml", "airframe.yaml"]) if (all.has(name)) listing[name] = text(name);
  let scope = await core.scope(listing);
  const manifest = `${scope.content}/evidence/manifest.yaml`;
  if (manifest in listing) {
    listing[manifest] = text(manifest);
    scope = await core.scope(listing);
  }
  const out: Files = {};
  for (const name of scope.read) out[name] = text(name);
  for (const name of scope.heads) out[name] = decoder.decode((all.get(name) ?? new Uint8Array()).slice(0, HEAD_BYTES));
  return out;
}

/** The first bytes of a PNG, then filler: a "pulled" evidence image longer than HEAD_BYTES. */
export function png(size = 3000): Uint8Array {
  const bytes = new Uint8Array(size).fill(7);
  bytes.set([137, 80, 78, 71, 13, 10, 26, 10]);
  return bytes;
}

/** An LFS pointer for oid, as `git lfs` leaves a blob not yet pulled. */
export function pointer(oid: string, size: number): string {
  return `version https://git-lfs.github.com/spec/v1\noid sha256:${oid}\nsize ${size}\n`;
}
