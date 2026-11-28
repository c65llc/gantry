// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Bundles the extension into dist/: extension.js (the entry point VS Code
// loads), worker.js (the core's worker thread), and gantry.wasm with Go's
// wasm_exec.js, copied from web/core/dist where `make wasm` puts them;
// and dist-embed/, the record panel's page, which is web/app's embed build
// (vite.config.embed.ts), run here with web/app's own Vite and copied in.
// With --tests it also bundles the integration tests into dist-test/.

import { copyFileSync, cpSync, existsSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import process from "node:process";
import { fileURLToPath, pathToFileURL, URL } from "node:url";

import { build } from "esbuild";

const here = (path) => fileURLToPath(new URL(path, import.meta.url));
const coreDist = here("../core/dist/");

/** @type {import("esbuild").BuildOptions} */
const common = {
  bundle: true,
  platform: "node",
  format: "cjs",
  // VS Code 1.105's extension host runs Node 22.
  target: "node22",
  // Bundle @c65llc/gantry-core from its TypeScript sources.
  conditions: ["source"],
  external: ["vscode"],
  logLevel: "warning",
  // web/core's index also holds the browser's createCore, whose
  // import.meta.url is empty in CommonJS. The extension never calls it, and
  // the bundle drops it, so its warning is noise.
  logOverride: { "empty-import-meta": "silent" },
};

rmSync(here("dist"), { recursive: true, force: true });
await build({
  ...common,
  entryPoints: { extension: here("src/extension.ts"), worker: here("src/worker.ts") },
  outdir: here("dist"),
});
for (const name of ["gantry.wasm", "wasm_exec.js"]) {
  if (!existsSync(coreDist + name)) throw new Error(`web/core/dist/${name} is missing: run make wasm first`);
  copyFileSync(coreDist + name, here(`dist/${name}`));
}

// web/app's Vite, resolved from web/app, so the extension takes no
// dependency of its own on it.
const vite = await import(pathToFileURL(createRequire(here("../app/package.json")).resolve("vite")).href);
await vite.build({ configFile: here("../app/vite.config.embed.ts"), root: here("../app"), logLevel: "warn" });
rmSync(here("dist-embed"), { recursive: true, force: true });
cpSync(here("../app/dist-embed"), here("dist-embed"), { recursive: true });

if (process.argv.includes("--tests")) {
  rmSync(here("dist-test"), { recursive: true, force: true });
  await build({
    ...common,
    entryPoints: [here("test/integration/runTest.ts"), here("test/integration/suite/*.ts")],
    outbase: here("test/integration"),
    outdir: here("dist-test"),
    external: ["vscode", "mocha", "@vscode/test-electron"],
  });
}
