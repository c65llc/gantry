// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The PWA, served from /app/ beside the site. Preact's JSX is compiled by
// Vite itself (tsconfig's jsxImportSource), so no Preact plugin is needed.
// The build adds the Content-Security-Policy the deployment sends as a
// meta tag, and `vite preview` also sends it as a header, as the deployment
// will: a meta tag does not reach workers, so only the header puts the
// core's worker under it in the e2e tests.

import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { relative } from "node:path";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";

import { defineConfig } from "vite";
import type { Plugin, Rollup } from "vite";
import { VitePWA } from "vite-plugin-pwa";

const base = "/app/";

// The version the header shows, chosen as website/scripts/version.mjs
// chooses the site's: GANTRY_VERSION, which a release build sets to the
// release tag; else the newest stable release tag merged into HEAD; else
// "dev". Never package.json's version, which no release bumps.
const RELEASE = /^v\d+\.\d+\.\d+$/;
function appVersion(): string {
  const env = process.env.GANTRY_VERSION?.trim();
  if (env) {
    if (!RELEASE.test(env) && env !== "dev") throw new Error(`GANTRY_VERSION must be vX.Y.Z or dev, got ${env}`);
    return env;
  }
  try {
    const tags = execFileSync("git", ["tag", "--merged", "HEAD", "--sort=-v:refname"], {
      cwd: fileURLToPath(new URL(".", import.meta.url)),
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    }).split("\n");
    const tag = tags.map((t) => t.trim()).find((t) => RELEASE.test(t));
    if (tag) return tag;
  } catch {
    // Not a git checkout, or no commit yet.
  }
  return "dev";
}

// img-src and media-src take blob: for evidence images and clips, read from
// the folder and shown through object URLs.
export const CSP = [
  "default-src 'self'",
  "script-src 'self' 'wasm-unsafe-eval'",
  "style-src 'self'",
  "img-src 'self' data: blob:",
  "media-src 'self' blob:",
  "font-src 'self'",
  // uijig.com: the example projects ?demo=<name> opens (src/demo.ts).
  "connect-src 'self' https://uijig.com https://api.anthropic.com https://api.openai.com https://openrouter.ai http://localhost:* http://127.0.0.1:*",
  "worker-src 'self'",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'none'",
].join("; ");

/** cspMeta puts the CSP first in <head> of the built page. */
function cspMeta(): Plugin {
  return {
    name: "gantry-csp-meta",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler: (html) =>
        html.replace("<head>", `<head>\n    <meta http-equiv="Content-Security-Policy" content="${CSP}" />`),
    },
  };
}

/**
 * coreAssets serves and emits gantry.wasm and wasm_exec.js as
 * <base>core/…, side by side as @c65llc/gantry-core expects: wasm_exec.js
 * must sit beside the module, so neither is content-hashed (the service
 * worker's precache revisions version them instead).
 */
function coreAssets(): Plugin {
  const files: Record<string, string> = {
    "gantry.wasm": "application/wasm",
    "wasm_exec.js": "text/javascript",
  };
  const source = (name: string) => fileURLToPath(import.meta.resolve(`@c65llc/gantry-core/${name}`));
  return {
    name: "gantry-core-assets",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const name = req.url?.startsWith(`${base}core/`) ? req.url.slice(`${base}core/`.length).split("?")[0] : undefined;
        const type = name ? files[name] : undefined;
        if (!name || !type) return next();
        res.setHeader("Content-Type", type);
        res.end(readFileSync(source(name)));
      });
    },
    generateBundle() {
      for (const name of Object.keys(files)) {
        this.emitFile({ type: "asset", fileName: `core/${name}`, source: readFileSync(source(name)) });
      }
    },
  };
}

/** One module of a chunk as chunkModules records it. */
export interface ChunkModule {
  /** The module's id relative to web/app, e.g. "src/store.ts" or "../node_modules/.pnpm/…". */
  id: string;
  /** The gzip size of the module's code as rendered into the chunk. */
  gzip: number;
}

/**
 * chunkModules writes dist/.vite/chunk-modules.json: for each JS chunk, the
 * modules in it and the gzip size of each one's rendered code, so a budget
 * test can tell app code from a library's by module id (the Vite manifest
 * names only a chunk's entry module). Ids are relative, so no local path
 * ships. Each module gzipped alone overstates its share slightly, which
 * errs toward the budget.
 */
function chunkModules(): Plugin {
  const root = fileURLToPath(new URL(".", import.meta.url));
  return {
    name: "gantry-chunk-modules",
    apply: "build",
    generateBundle(_, bundle: Rollup.OutputBundle) {
      const out: Record<string, ChunkModule[]> = {};
      for (const item of Object.values(bundle)) {
        if (item.type !== "chunk") continue;
        out[item.fileName] = Object.entries(item.modules)
          .filter(([, m]) => m.code)
          .map(([id, m]) => ({ id: relative(root, id.replace(/^\0/, "")), gzip: gzipSync(m.code ?? "", { level: 9 }).length }));
      }
      this.emitFile({ type: "asset", fileName: ".vite/chunk-modules.json", source: JSON.stringify(out) });
    },
  };
}

export default defineConfig({
  base,
  define: { __APP_VERSION__: JSON.stringify(appVersion()) },
  // examples/reference-slice is bundled from outside web/app.
  server: { fs: { allow: [fileURLToPath(new URL("../..", import.meta.url))] } },
  preview: { headers: { "Content-Security-Policy": CSP } },
  worker: { format: "es" },
  // assetsInlineLimit 0: no asset becomes a data: URL, which the CSP's
  // font-src 'self' would refuse. The manifest (dist/.vite/manifest.json)
  // is what a budget test measures the app shell by.
  build: { target: "es2022", sourcemap: true, assetsInlineLimit: 0, manifest: true },
  plugins: [
    cspMeta(),
    coreAssets(),
    chunkModules(),
    VitePWA({
      registerType: "prompt",
      injectRegister: false,
      includeAssets: ["favicon.svg", "gantry-mark.svg", "gantry-icon.svg", "icons/*.png"],
      manifest: {
        name: "Gantry",
        short_name: "Gantry",
        description: "Read and edit a product's design ledger: its rulings, defects, passes and evidence, kept as plain text in its repository.",
        start_url: base,
        scope: base,
        display: "standalone",
        background_color: "#ffffff",
        theme_color: "#ffffff",
        icons: [
          { src: "gantry-icon.svg", sizes: "any", type: "image/svg+xml" },
          { src: "icons/icon-192.png", sizes: "192x192", type: "image/png" },
          { src: "icons/icon-512.png", sizes: "512x512", type: "image/png" },
          { src: "icons/icon-maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
        ],
      },
      workbox: {
        // The app and the WebAssembly core; the chrome uses the system's
        // own fonts (@ruling:chrome-system-fonts), so none ship.
        globPatterns: ["**/*.{js,css,html,svg,png,webmanifest,wasm}"],
        maximumFileSizeToCacheInBytes: 12 * 1024 * 1024,
        cleanupOutdatedCaches: true,
        navigateFallback: `${base}index.html`,
      },
    }),
  ],
});
