// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { test, expect } from "./test.ts";

const golden = JSON.parse(readFileSync(new URL("../test/fixtures/defect-new-golden.json", import.meta.url), "utf8")) as {
  manifest: Record<string, string>;
  op: { title: string; class: string; severity: string; rulings: string[]; platforms: string[]; apps: string[]; frames: string[] };
};

test("read-only changes remain downloadable below a narrow toolbar", async ({ page }, testInfo) => {
  const temporary = mkdtempSync(join(tmpdir(), "gantry-pending-"));
  const folder = join(temporary, "fixture");
  try {
    for (const [name, text] of Object.entries({ ...referenceSlice(), ...golden.manifest })) {
      const file = join(folder, name); mkdirSync(dirname(file), { recursive: true }); writeFileSync(file, text);
    }
    await page.addInitScript(() => { delete (window as unknown as Record<string, unknown>)["showDirectoryPicker"]; });
    await page.goto("./"); await page.locator('input[type="file"]').setInputFiles(folder);
    await expect(page.getByRole("banner")).toContainText("View only");
    await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
    await page.getByRole("button", { name: "New defect" }).click();
    const dialog = page.getByRole("dialog", { name: "New defect" });
    await dialog.getByLabel("Title", { exact: true }).fill(golden.op.title);
    await dialog.getByLabel("Class", { exact: true }).selectOption(golden.op.class);
    await dialog.getByLabel("Severity", { exact: true }).selectOption(golden.op.severity);
    for (const [group, values] of [["Rulings", golden.op.rulings], ["Platforms", golden.op.platforms], ["Apps", golden.op.apps], ["Frames", golden.op.frames]] as const) {
      for (const value of values) await dialog.getByRole("group", { name: group }).getByRole("checkbox", { name: new RegExp(`\\b${value}\\b`, "i") }).check();
    }
    const save = dialog.getByRole("button", { name: "Queue defect for download" });
    await expect(save).toBeEnabled(); await save.click(); await expect(dialog).toBeHidden();

    const pending = page.getByRole("banner").getByRole("button", { name: /^Not saved to disk/ });
    await expect(pending).toBeVisible();
    for (const width of [900, 390]) {
      await page.setViewportSize({ width, height: 844 });
      await pending.click();
      const panel = page.getByRole("region", { name: "Changes not saved to disk", exact: true });
      // The defect, and the generated pages it changes.
      const download = panel.getByRole("button", { name: /^Download \d+ changed files$/ });
      await expect(download).toBeInViewport({ ratio: 1 });
      await testInfo.attach(`pending-${width}`, { body: await page.screenshot(), contentType: "image/png" });
      if (width === 900) {
        await panel.press("Escape"); await expect(panel).toBeHidden();
      } else {
        await panel.press("Escape"); await expect(panel).toBeHidden();
        await expect(pending).toBeFocused();
        await pending.press("Enter");
        await expect(download).toBeInViewport({ ratio: 1 });
        const started = page.waitForEvent("download"); await download.click();
        expect(await (await started).failure()).toBeNull();
      }
    }
  } finally { rmSync(temporary, { recursive: true, force: true }); }
});
