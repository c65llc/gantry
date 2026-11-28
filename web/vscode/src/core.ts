// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Gantry's core in the extension host: gantry.wasm in a worker_threads
// worker, behind the same client the web app uses. The extension's dist/
// holds the worker (bundled from src/worker.ts), gantry.wasm and Go's
// wasm_exec.js beside it.

import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { Worker } from "node:worker_threads";

import { createClient } from "@c65llc/gantry-core";
import type { GantryCore, Transport, TransportFactory } from "@c65llc/gantry-core";

/** Where a node worker's script and the module it loads are on disk. */
export interface CoreFiles {
  /** The worker script: dist/worker.js, or web/core's test worker under Vitest. */
  worker: string;
  wasm: string;
  /** Go's wasm_exec.js from the toolchain that built wasm. */
  wasmExec: string;
}

/** coreFiles is dist's worker, gantry.wasm and wasm_exec.js. */
export function coreFiles(dist: string): CoreFiles {
  return {
    worker: join(dist, "worker.js"),
    wasm: join(dist, "gantry.wasm"),
    wasmExec: join(dist, "wasm_exec.js"),
  };
}

/** nodeTransport is a TransportFactory over node:worker_threads, as web/core's tests use. */
export function nodeTransport(files: CoreFiles): TransportFactory {
  return (events): Transport => {
    const worker = new Worker(files.worker);
    worker.on("message", events.message);
    worker.on("error", events.crash);
    worker.on("exit", (code) => events.crash(new Error(`worker exited with code ${code}`)));
    worker.postMessage({
      type: "init",
      wasmUrl: pathToFileURL(files.wasm).href,
      wasmExecUrl: pathToFileURL(files.wasmExec).href,
    });
    return {
      post: (msg) => worker.postMessage(msg),
      terminate: () => void worker.terminate(),
    };
  };
}

/**
 * createCore starts Gantry's core from dist on the first call. A worker
 * that crashes is replaced on the next call, as in the browser.
 */
export function createCore(dist: string): GantryCore {
  return createClient(nodeTransport(coreFiles(dist)));
}
