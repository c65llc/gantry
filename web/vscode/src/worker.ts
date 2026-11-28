// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The extension's core worker: web/core's serve loop on a worker_threads
// port, instantiating gantry.wasm from disk. esbuild bundles it to
// dist/worker.js.

import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { parentPort } from "node:worker_threads";

import { serve } from "@c65llc/gantry-core/serve";
import type { Port } from "@c65llc/gantry-core/serve";

type ToWorker = Parameters<Parameters<Port["onMessage"]>[0]>[0];

const port = parentPort;
if (port === null) {
  throw new Error("worker.js must run in a worker thread");
}

serve(
  {
    postMessage: (msg) => port.postMessage(msg),
    onMessage: (handle) => port.on("message", (msg: ToWorker) => handle(msg)),
  },
  async (url, imports) => {
    const bytes = await readFile(fileURLToPath(url));
    return (await WebAssembly.instantiate(bytes, imports)).instance;
  },
);
