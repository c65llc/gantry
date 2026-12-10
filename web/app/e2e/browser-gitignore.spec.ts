// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

import { referenceSlice } from "./fixtures/reference-slice.ts";
import { lintPill } from "./helpers.ts";
import { expect, test } from "./test.ts";

test("Chromium lists regular ignore files but omits symlinked ignore files", async ({ browserName, context, page }) => {
  test.skip(browserName !== "chromium", "Needs Chromium's File System Access handles and CDP drag events");
  test.skip(process.platform === "win32", "Creating local symlinks on Windows may require extra privileges");

  const root = mkdtempSync(join(tmpdir(), "gantry-browser-gitignore-"));
  try {
    const files = {
      ...referenceSlice(),
      "rules.txt": "scratch/\n",
      "scratch/copy.md": "old.md\n",
      "ordinary/.gitignore": "skip/\n",
      "ordinary/skip/copy.md": "old.md\n",
      "ordinary/keep.md": "old.md\n",
    };
    for (const [path, text] of Object.entries(files)) {
      const file = join(root, path);
      mkdirSync(dirname(file), { recursive: true });
      writeFileSync(file, path === "gantry.yaml" ? `${text}\nlint:\n  retiredPaths: {old.md: new.md}\n` : text);
    }
    symlinkSync("rules.txt", join(root, ".gitignore"));

    await page.goto("./");
    await page.evaluate(() => {
      // Feed a real FileSystemDirectoryHandle from a native drag to the
      // app's picker. The automation bypasses only the OS picker dialog.
      const picked = Promise.withResolvers<FileSystemHandle>();
      window.addEventListener("dragover", (e) => e.preventDefault(), { capture: true });
      window.addEventListener("drop", (e) => {
        e.preventDefault();
        e.stopImmediatePropagation();
        const item = e.dataTransfer?.items[0] as (DataTransferItem & {
          getAsFileSystemHandle(): Promise<FileSystemHandle>;
        }) | undefined;
        if (!item) picked.reject(new Error("The drag had no directory."));
        else void item.getAsFileSystemHandle().then(picked.resolve, picked.reject);
      }, { capture: true, once: true });
      Object.defineProperty(window, "showDirectoryPicker", { value: () => picked.promise });
    });
    const cdp = await context.newCDPSession(page);
    await cdp.send("Input.dispatchDragEvent", { type: "dragEnter", x: 20, y: 20, data: { items: [], files: [root], dragOperationsMask: 1 } });
    await cdp.send("Input.dispatchDragEvent", { type: "dragOver", x: 20, y: 20, data: { items: [], files: [root], dragOperationsMask: 1 } });
    await cdp.send("Input.dispatchDragEvent", { type: "drop", x: 20, y: 20, data: { items: [], files: [root], dragOperationsMask: 1 } });

    await page.getByRole("button", { name: "Open Folder…" }).click();
    await lintPill(page, /^Lint:/).click();
    const findings = page.locator(".finding").filter({ hasText: "retired-path-cited" });
    await expect(findings).toHaveCount(2);
    await expect(findings.filter({ hasText: "scratch/copy.md" })).toHaveCount(1);
    await expect(findings.filter({ hasText: "ordinary/keep.md" })).toHaveCount(1);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
