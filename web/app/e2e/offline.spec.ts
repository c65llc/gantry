// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Works offline: after one load the service worker holds the app, the
// WebAssembly core and the example, so with the network gone a reload still
// shows the app, and the example project opens and lints clean. On
// Chromium the last project opened is remembered in IndexedDB (Recent), and
// with the network gone it reopens from there too.

import type { Page } from "@playwright/test";

import { expect, test } from "./test.ts";
import { lintPill, openExample } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";

/** underWorker loads the app once, so the worker installs and precaches, and reloads it under the worker. */
async function underWorker(page: Page): Promise<void> {
  // The first visit installs the worker (precaching everything); ready
  // resolves once it is active. The page it installed from is not yet
  // controlled, so one reload brings it under the worker.
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
  });
  await page.reload();
  await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
}

test("after one load, the app reloads and lints the example with the network off", async ({ page, context }) => {
  await page.goto("./");
  await underWorker(page);

  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Open a Gantry project");
  await openExample(page);
  await expect(page.getByRole("banner")).toContainText("reference-slice");
});

test("with the network off, the last project reopens from Recent", async ({ page, context, browserName }) => {
  test.skip(browserName !== "chromium", "Recent keeps folder handles, which need the File System Access API");
  // Playwright cannot drive the native picker, so the folder is one in the
  // origin-private file system, holding reference-slice, remembered in
  // IndexedDB as Recent stores it (as e2e/recent.spec.ts does); the
  // permission prompt a reload brings is answered yes.
  await page.addInitScript(() => {
    const proto = (globalThis as unknown as { FileSystemHandle: { prototype: Record<string, unknown> } }).FileSystemHandle
      .prototype;
    proto["queryPermission"] = () => Promise.resolve("prompt");
    proto["requestPermission"] = () => Promise.resolve("granted");
  });
  await page.goto("./");
  await page.evaluate(async (files) => {
    const root = await navigator.storage.getDirectory();
    const dir = await root.getDirectoryHandle("reference-slice", { create: true });
    for (const [path, text] of Object.entries(files)) {
      const parts = path.split("/");
      const name = parts.pop() as string;
      let at = dir;
      for (const part of parts) at = await at.getDirectoryHandle(part, { create: true });
      const w = await (await at.getFileHandle(name, { create: true })).createWritable();
      await w.write(text);
      await w.close();
    }
    const record = { id: "r1", name: "reference-slice", handle: dir, openedAt: Date.now() };
    await new Promise<void>((resolve, reject) => {
      const open = indexedDB.open("keyval-store");
      open.onupgradeneeded = () => open.result.createObjectStore("keyval");
      open.onerror = () => reject(open.error);
      open.onsuccess = () => {
        const tx = open.result.transaction("keyval", "readwrite");
        tx.objectStore("keyval").put([record], "gantry.recent");
        tx.oncomplete = () => {
          open.result.close();
          resolve();
        };
        tx.onerror = () => reject(tx.error);
      };
    });
  }, referenceSlice());
  await underWorker(page);

  await context.setOffline(true);
  await page.reload();
  const recent = page.getByRole("region", { name: "Recent" });
  await recent.getByRole("button", { name: "Reconnect folder reference-slice" }).click();
  await expect(page.getByRole("banner")).toContainText("reference-slice");
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ledger");
});
