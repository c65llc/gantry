// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The embed build: src/embed.tsx, the Ruling and Pass views for VS Code's
// webview, into dist-embed/ as embed.js and embed.css (fixed names, which
// the extension's panel page links) with the fonts under assets/. It is a
// build of its own, so the PWA's bundle is untouched. Two modules are
// swapped in: src/core.ts becomes src/embed/core.ts (core is the
// extension's, over postMessage, so no wasm ships here) and
// virtual:pwa-register a stub (a webview has no service worker).
// web/vscode's esbuild.mjs runs this build and copies dist-embed/ into
// the extension.

import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { defaultClientConditions, defineConfig } from "vite";
import type { Plugin } from "vite";

const pkg = JSON.parse(readFileSync(new URL("package.json", import.meta.url), "utf8")) as { version: string };
const src = (path: string) => fileURLToPath(new URL(`src/${path}`, import.meta.url));

/** embedModules swaps the PWA's core and service-worker modules for the embed's. */
function embedModules(): Plugin {
  const core = src("core.ts");
  return {
    name: "gantry-embed-modules",
    enforce: "pre",
    async resolveId(source, importer, options) {
      if (source === "virtual:pwa-register") return src("embed/pwa-register.ts");
      const resolved = await this.resolve(source, importer, { ...options, skipSelf: true });
      return resolved?.id === core ? src("embed/core.ts") : null;
    },
  };
}

export default defineConfig({
  base: "./",
  define: { __APP_VERSION__: JSON.stringify(`v${pkg.version}`) },
  publicDir: false,
  // @c65llc/gantry-core from its TypeScript sources, as the extension's
  // esbuild bundles it, so the embed builds without web/core's dist/.
  resolve: { conditions: ["source", ...defaultClientConditions] },
  plugins: [embedModules()],
  build: {
    target: "es2022",
    outDir: "dist-embed",
    emptyOutDir: true,
    // No data: URLs (the panel's CSP refuses them for fonts) and no
    // modulepreload polyfill, which would fetch.
    assetsInlineLimit: 0,
    modulePreload: false,
    rollupOptions: {
      input: src("embed.tsx"),
      output: {
        entryFileNames: "embed.js",
        chunkFileNames: "assets/[name]-[hash].js",
        assetFileNames: (info) => (info.names.some((n) => n.endsWith(".css")) ? "embed.css" : "assets/[name]-[hash][extname]"),
      },
    },
  },
});
