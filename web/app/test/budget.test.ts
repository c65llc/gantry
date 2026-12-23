// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The size budget (Global Constraints), measured on the production build in
// dist/, on Starboard's model (its test/unit/budget.test.ts). Without a
// build there is nothing to measure, so the suite skips and says so; in CI
// (CI set) a missing build fails it, so the budget is never skipped there.
//
// - The main chunk: at most 250 kB gzip of JS, the wasm excluded. It is
//   measured as the app shell, the JS every start loads: what the entry
//   loads by static imports, plus the core's worker, wasm_exec.js and the
//   service worker's registration (workbox-window), which load outside
//   that graph.
// - What loads later must not grow unseen: the app's dynamic imports are a
//   fixed list, and a new one fails until it is added here.
// - Offline: the service worker precaches the shell, the core's worker,
//   wasm_exec.js and gantry.wasm, under the /app/ base.
//
// gantry.wasm's own size budget (raw and brotli) is web/core's
// (web/core/test/core.test.ts), not repeated here.

import { existsSync, readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";

import { describe, expect, it } from "vitest";

const dist = fileURLToPath(new URL("../dist/", import.meta.url));
const manifestPath = `${dist}.vite/manifest.json`;
const built = existsSync(manifestPath);

const SHELL_GZIP_LIMIT = 250_000;

/** Every dynamic import the app makes, by source path (a library by package name). */
// src/host/tauri.ts loads only in the desktop app (store.ts), and carries
// @tauri-apps/api; src/components/Ingest.tsx, the capture prompt, only when
// the desktop app brings a capture in (App.tsx); src/host/window-chrome.ts,
// which follows the window into full screen, only in the desktop app on
// macOS (main.tsx).
const EXPECTED_LAZY_ENTRIES = ["src/components/Ingest.tsx", "src/e2e-hook.ts", "src/example.ts", "src/host/desktop-edit.ts", "src/host/tauri.ts", "src/host/window-chrome.ts", "workbox-window"];

interface ManifestChunk {
  file: string;
  src?: string;
  isEntry?: boolean;
  imports?: string[];
  dynamicImports?: string[];
}
type Manifest = Record<string, ManifestChunk>;

/** shellFiles is every JS file the entries load by static imports, and no further. */
function shellFiles(manifest: Manifest): string[] {
  const seen = new Set<string>();
  const visit = (key: string) => {
    const chunk = manifest[key];
    if (!chunk || seen.has(key)) return;
    seen.add(key);
    chunk.imports?.forEach(visit);
  };
  for (const [key, chunk] of Object.entries(manifest)) if (chunk.isEntry) visit(key);
  return [...seen].map((k) => (manifest[k] as ManifestChunk).file).filter((f) => f.endsWith(".js"));
}

/** packageOf is the npm package a module id is from, or null for the app's own code. */
function packageOf(id: string): string | null {
  const at = id.lastIndexOf("node_modules/");
  if (at < 0) return null;
  const [first = "", second = ""] = id.slice(at + "node_modules/".length).split("/");
  return first.startsWith("@") ? `${first}/${second}` : first;
}

/** lazyEntries is each dynamic import of the app's own chunks, as a source path or a package name. */
function lazyEntries(manifest: Manifest): string[] {
  const out = new Set<string>();
  for (const [key, chunk] of Object.entries(manifest)) {
    if (packageOf(key) !== null) continue; // a library's chunk: its imports are its own
    for (const target of chunk.dynamicImports ?? []) out.add(packageOf(target) ?? target);
  }
  return [...out].sort();
}

describe("the budget's helpers", () => {
  it("shellFiles follows static imports from the entries and never a dynamic import", () => {
    const manifest: Manifest = {
      "index.html": { file: "assets/index.js", isEntry: true, imports: ["_a"], dynamicImports: ["src/example.ts"] },
      _a: { file: "assets/a.js", imports: ["_b"] },
      _b: { file: "assets/b.js", imports: ["_a"] },
      "src/example.ts": { file: "assets/example.js", imports: ["_c"] },
      _c: { file: "assets/c.js" },
      "index.css": { file: "assets/index.css" },
    };
    expect(shellFiles(manifest).sort()).toEqual(["assets/a.js", "assets/b.js", "assets/index.js"]);
  });

  it("lazyEntries names the app's dynamic imports, a library by its package, and skips a library's own", () => {
    expect(packageOf("../node_modules/.pnpm/@scope+x@1/node_modules/@scope/x/i.js")).toBe("@scope/x");
    expect(packageOf("src/store.ts")).toBeNull();
    const manifest: Manifest = {
      "index.html": {
        file: "a.js",
        isEntry: true,
        dynamicImports: ["src/x.ts", "../node_modules/.pnpm/w@1/node_modules/w/i.mjs"],
      },
      "src/x.ts": { file: "x.js", dynamicImports: ["src/y.ts"] },
      "../node_modules/.pnpm/w@1/node_modules/w/i.mjs": { file: "w.js", dynamicImports: ["../node_modules/w/z.js"] },
    };
    expect(lazyEntries(manifest)).toEqual(["src/x.ts", "src/y.ts", "w"]);
  });
});

if (!built && process.env["CI"]) {
  describe("size budget", () => {
    it("has a build to measure", () => {
      expect.fail(`no build at dist/.vite/manifest.json: CI must run \`pnpm build\` before the tests`);
    });
  });
} else if (!built) {
  // The skipped suite's title says why; no console warning on every local run.
  describe.skip("size budget: skipped, no build at dist/ (run `pnpm build` in web/app first)", () => {
    it("measures nothing without a build", () => undefined);
  });
} else {
  describe("size budget", () => {
    const manifest = JSON.parse(readFileSync(manifestPath, "utf8")) as Manifest;
    const coreWorker = readdirSync(`${dist}assets`)
      .filter((f) => /^worker-[\w-]+\.js$/.test(f))
      .map((f) => `assets/${f}`);
    const registration = Object.values(manifest)
      .filter((c) => c.src?.includes("/workbox-window/"))
      .map((c) => c.file);

    it(
      "the main chunk, with what every start loads beside it, is at most 250 kB of JS gzipped",
      () => {
        const graph = shellFiles(manifest);
        expect(graph.length).toBeGreaterThan(0);
        expect(coreWorker, "the core's worker chunk").toHaveLength(1);
        expect(registration, "workbox-window's chunk").toHaveLength(1);
        const files = [...graph, ...coreWorker, "core/wasm_exec.js", ...registration];
        const sizes = files.map((f) => [f, gzipSync(readFileSync(`${dist}${f}`), { level: 9 }).length] as const);
        const total = sizes.reduce((n, [, s]) => n + s, 0);
        expect(total, `shell: ${sizes.map(([f, s]) => `${f} ${s}`).join(", ")}`).toBeLessThanOrEqual(SHELL_GZIP_LIMIT);
      },
      120_000,
    );

    it("the app's dynamic imports are the expected ones; a new one must be added to the list", () => {
      expect(lazyEntries(manifest)).toEqual([...EXPECTED_LAZY_ENTRIES].sort());
    });

    it("is built for /app/, and the service worker precaches the shell and the wasm", () => {
      const html = readFileSync(`${dist}index.html`, "utf8");
      expect(html).toMatch(/src="\/app\/assets\/index-[\w-]+\.js"/);
      const sw = readFileSync(`${dist}sw.js`, "utf8");
      const precached = [...sw.matchAll(/url:"([^"]+)"/g)].map((m) => m[1]);
      for (const f of ["index.html", "core/gantry.wasm", "core/wasm_exec.js", ...shellFiles(manifest), ...coreWorker, ...registration]) {
        expect(precached, f).toContain(f);
      }
    });
  });
}
