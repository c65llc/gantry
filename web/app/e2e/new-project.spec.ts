// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// New Project (File → New Project…, `gantry init`): the profile dialog, an
// empty folder written with exactly the files `gantry init` writes, and the
// new project opened. The browser path writes into a real folder handle
// (the origin-private file system, standing in for the picker's folder);
// the desktop path runs over the e2e hook's stand-in for Rust.

import { execFileSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

import type { Page } from "@playwright/test";

import { cspViolations, expectNoAxeViolations, lintPill } from "./helpers.ts";
import { expect, test } from "./test.ts";

const cli = fileURLToPath(new URL(`../../../bin/${process.platform === "win32" ? "gantry.exe" : "gantry"}`, import.meta.url));

/** gantryInit is what `gantry init --profile profile` writes into an empty folder. */
function gantryInit(profile: string): Record<string, string> {
  const dir = mkdtempSync(join(tmpdir(), "gantry-new-project-"));
  try {
    execFileSync(cli, ["--dir", dir, "init", "--profile", profile]);
    const out: Record<string, string> = {};
    for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
      if (entry.isFile()) out[relative(dir, join(entry.parentPath, entry.name)).split(sep).join("/")] = readFileSync(join(entry.parentPath, entry.name), "utf8");
    }
    return out;
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/** picker stands in for showDirectoryPicker with a folder of the origin-private file system, empty unless occupied. */
async function picker(page: Page, occupied = false): Promise<void> {
  await page.addInitScript((occupied) => {
    Object.defineProperty(globalThis, "showDirectoryPicker", {
      configurable: true,
      value: async () => {
        const root = await navigator.storage.getDirectory();
        const dir = await root.getDirectoryHandle("new-project", { create: true });
        if (occupied) await dir.getFileHandle(".keep", { create: true });
        return dir;
      },
    });
  }, occupied);
}

/** written reads back every file in the picked folder. */
function written(page: Page): Promise<Record<string, string>> {
  return page.evaluate(async () => {
    interface Dir {
      kind: "directory";
      name: string;
      values(): AsyncIterable<Dir | { kind: "file"; name: string; getFile(): Promise<File> }>;
    }
    const root = await navigator.storage.getDirectory();
    const out: Record<string, string> = {};
    const walk = async (dir: Dir, prefix: string): Promise<void> => {
      for await (const entry of dir.values()) {
        if (entry.kind === "directory") await walk(entry, `${prefix}${entry.name}/`);
        else out[prefix + entry.name] = await (await entry.getFile()).text();
      }
    };
    await walk((await root.getDirectoryHandle("new-project")) as unknown as Dir, "");
    return out;
  });
}

test.describe("New Project", () => {
  test("writes gantry init's files into an empty browser folder and opens it", async ({ page, browserName }) => {
    test.skip(browserName !== "chromium", "Writing a folder needs the File System Access API (Chromium).");
    await picker(page);
    const csp = cspViolations(page);
    await page.goto("./");
    await page.getByRole("button", { name: "New Project…", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "New project" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("radio", { name: /Minimal/ })).toBeChecked();
    await expectNoAxeViolations(page);
    await dialog.getByRole("radio", { name: /Reference/ }).check();
    await dialog.getByRole("button", { name: "Choose Empty Folder…" }).click();
    await expect(page).toHaveURL(/#\/ledger$/);
    await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
    expect(await written(page)).toEqual(gantryInit("reference"));
    expect(csp).toEqual([]);
  });

  test("refuses a folder that is not empty and writes nothing", async ({ page, browserName }) => {
    test.skip(browserName !== "chromium", "Writing a folder needs the File System Access API (Chromium).");
    await picker(page, true);
    await page.goto("./");
    await page.getByRole("button", { name: "New Project…", exact: true }).click();
    await page.getByRole("dialog", { name: "New project" }).getByRole("button", { name: "Choose Empty Folder…" }).click();
    await expect(page.getByText("already holds .keep. Choose an empty folder and retry New Project.")).toBeVisible();
    expect(await written(page)).toEqual({ ".keep": "" });
  });

  test("Cancel shuts the dialog and writes nothing", async ({ page, browserName }) => {
    test.skip(browserName !== "chromium", "The start screen offers New Project only where a folder can be written.");
    await picker(page);
    await page.goto("./");
    await page.getByRole("button", { name: "New Project…", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "New project" });
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Gantry");
  });

  test("is not offered where folders open view only", async ({ page }) => {
    await page.addInitScript(() => {
      delete (window as unknown as Record<string, unknown>)["showDirectoryPicker"];
    });
    await page.goto("./");
    await expect(page.getByRole("button", { name: "Open Example Project" })).toBeVisible();
    await expect(page.getByRole("button", { name: "New Project…", exact: true })).toHaveCount(0);
  });

  test("the desktop app writes the files through Rust and opens the project", async ({ page }) => {
    await page.goto("./");
    await page.waitForFunction(() => "__gantryE2E" in globalThis);
    await page.evaluate(() =>
      (globalThis as unknown as { __gantryE2E: { newDesktopProject(profile: string, name: string): Promise<void> } }).__gantryE2E.newDesktopProject("minimal", "fresh"),
    );
    await expect(page).toHaveURL(/#\/ledger$/);
    await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
    const writes = await page.evaluate(() => (globalThis as unknown as { __gantryE2E: { desktopWrites(): { files: Record<string, string> } | null } }).__gantryE2E.desktopWrites());
    expect(writes?.files).toEqual(gantryInit("minimal"));
  });
});
