// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Review Focus 4: on a browser without showDirectoryPicker (WebKit,
// Firefox) a folder opens view only, an amendment made through the form is
// kept as a change not saved to disk, and the header's Download gives a
// file equal to the one Chromium writes in place: the golden
// (test/fixtures/amend-golden.json), which e2e/amend.spec.ts checks
// Chromium's write against and internal/cli's TestAppAmendGolden checks
// `gantry amend --evidence` against. An edit changes the pages
// generated from it too, so it downloads as one zip of project-relative
// paths, alone or with a new defect (whose golden is
// test/fixtures/defect-new-golden.json). The folder is a copy of examples/reference-slice
// with the goldens' evidence manifest, picked with the directory input as
// a user would. e2e/test.ts carries the Firefox workaround these role
// queries need.

import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import type { Download, Page } from "@playwright/test";
import { strFromU8, unzipSync } from "fflate";

import { cspViolations, expectNoAxeViolations } from "./helpers.ts";
import { expect, test } from "./test.ts";

interface AmendGolden {
  date: string;
  manifest: Record<string, string>;
  op: { summary: string; replaces: string; change: string; by: string; pass: string; assertions: string[]; evidence: string[] };
  file: string;
  want: string;
}

interface DefectGolden {
  op: { title: string; class: string; severity: string; rulings: string[]; platforms: string[]; apps: string[]; frames: string[] };
  file: string;
  want: string;
}

const readGolden = <T>(name: string): T =>
  JSON.parse(readFileSync(new URL(`../test/fixtures/${name}`, import.meta.url), "utf8")) as T;
const amend = readGolden<AmendGolden>("amend-golden.json");
const defect = readGolden<DefectGolden>("defect-new-golden.json");

const example = fileURLToPath(new URL("../../../examples/reference-slice", import.meta.url));

test.skip(({ browserName }) => browserName === "chromium", "Chromium edits in place; view only is WebKit's and Firefox's path");

let dir = "";

test.beforeEach(() => {
  dir = join(mkdtempSync(join(tmpdir(), "gantry-readonly-")), "reference-slice");
  cpSync(example, dir, { recursive: true });
  for (const [path, text] of Object.entries(amend.manifest)) {
    mkdirSync(dirname(join(dir, path)), { recursive: true });
    writeFileSync(join(dir, path), text);
  }
});

test.afterEach(() => {
  rmSync(join(dir, ".."), { recursive: true, force: true });
});

const onDisk = (path: string): string => readFileSync(join(dir, path), "utf8");

async function openViewOnly(page: Page): Promise<void> {
  // Noon local time, so the browser's local date is the golden's whatever its zone.
  await page.clock.setFixedTime(new Date(`${amend.date}T12:00:00`));
  await page.goto("./");
  await expect(page.getByRole("button", { name: "Open Folder (View Only)…" })).toBeVisible();
  await page.locator('input[type="file"]').setInputFiles(dir);
  const banner = page.getByRole("banner");
  await expect(banner).toContainText("View only");
  await expect(banner).toContainText("reference-slice");
  await expect(banner.getByRole("link", { name: /^Lint: / })).toBeVisible({ timeout: 30_000 });
}

/** amendThroughForm fills the Amend form as amend.spec.ts does and saves; the view-only host keeps it for download. */
async function amendThroughForm(page: Page): Promise<void> {
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  await page.getByRole("button", { name: "Amend this ruling" }).click();
  const form = page.getByRole("form", { name: "Amend mobile-tab-bar" });
  const { op } = amend;
  await form.getByLabel("Summary", { exact: true }).fill(op.summary);
  await form.getByLabel("Replaces", { exact: true }).selectOption(op.replaces);
  await form.getByLabel("Kind of change", { exact: true }).selectOption(op.change);
  await form.getByLabel("Decided by", { exact: true }).fill(op.by);
  await form.getByLabel("Pass", { exact: true }).selectOption(op.pass);
  await form.getByLabel("Assertions", { exact: true }).fill(op.assertions.join("\n"));
  for (const id of op.evidence) await form.getByRole("checkbox", { name: new RegExp(id) }).check();
  await expect(form.getByRole("region", { name: "Preview" })).toContainText(amend.file);
  const save = form.getByRole("button", { name: "Queue amendment for download" });
  await expect(save).toBeEnabled();
  await save.click();
  const queued = page.getByRole("status").filter({ hasText: "Amendment queued for download" });
  await expect(queued).toBeVisible();
  // The advice names the header's real control.
  await expect(queued).toContainText("download it from Not saved to disk in the toolbar");
  await expect(page.getByRole("banner").getByRole("button", { name: /^Not saved to disk \(\d+\)$/ })).toBeVisible();
}

/** fileDefect files the defect-new golden's defect through the New defect dialog. */
async function fileDefect(page: Page): Promise<void> {
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
  await page.getByRole("button", { name: "New defect" }).click();
  const dialog = page.getByRole("dialog", { name: "New defect" });
  const { op } = defect;
  await dialog.getByLabel("Title", { exact: true }).fill(op.title);
  await dialog.getByLabel("Class", { exact: true }).selectOption(op.class);
  await dialog.getByLabel("Severity", { exact: true }).selectOption(op.severity);
  for (const [group, values] of [
    ["Rulings", op.rulings],
    ["Platforms", op.platforms],
    ["Apps", op.apps],
    ["Frames", op.frames],
  ] as const) {
    for (const v of values) await dialog.getByRole("group", { name: group }).getByRole("checkbox", { name: new RegExp(`\\b${v}\\b`) }).check();
  }
  const save = dialog.getByRole("button", { name: "Queue defect for download" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(dialog).toBeHidden();
}

const panel = (page: Page) => page.getByRole("region", { name: /^Changes (not saved to disk|downloaded)$/ });

/** download opens the header's panel and downloads what it lists: the edited files and the generated pages they change. */
async function download(page: Page): Promise<Download> {
  const toggle = page.getByRole("banner").getByRole("button", { name: /^Not saved to disk \(\d+\)$/ });
  await toggle.click();
  await expect(panel(page)).toBeFocused();
  await expectNoAxeViolations(page);
  const started = page.waitForEvent("download");
  await panel(page).getByRole("button", { name: /^Download \d+ changed files$/ }).click();
  return started;
}

/** unzipped is the download's files by their project paths. */
async function unzipped(d: Download): Promise<Record<string, string>> {
  const zip = unzipSync(new Uint8Array(await bytesOf(d)));
  return Object.fromEntries(Object.entries(zip).map(([p, b]) => [p, strFromU8(b)]));
}

/** isGenerated reports whether path is a page `gantry generate` writes, not a record. */
const isGenerated = (path: string): boolean => /\.html$/.test(path) || !/\/(rulings|defects|passes)\//.test(path);

const bytesOf = async (d: Download): Promise<Buffer> => readFileSync(await d.path());

test("an amendment downloads with the pages it changes, equal to Chromium's write", async ({ page }) => {
  const csp = cspViolations(page);
  await openViewOnly(page);
  const before = onDisk(amend.file);
  await amendThroughForm(page);
  // The app shows the amendment it holds for download.
  const first = page.getByRole("list", { name: "Amendments, newest first" }).getByRole("listitem").first();
  await expect(first).toContainText(amend.op.summary);

  const d = await download(page);
  expect(d.suggestedFilename()).toBe("reference-slice-changes.zip");
  const entries = await unzipped(d);
  expect(Object.keys(entries).filter((path) => !isGenerated(path))).toEqual([amend.file]);
  expect(entries[amend.file]).toBe(amend.want);
  // The folder itself is untouched: the browser cannot write it.
  expect(onDisk(amend.file)).toBe(before);
  await expect(page.getByRole("status").filter({ hasText: "Unzip reference-slice-changes.zip into reference-slice." })).toBeVisible();
  await expect(page.getByRole("button", { name: "Downloaded — download again" })).toBeVisible();
  expect(csp).toEqual([]);
});

test("an amendment and a new defect download as one zip of project paths, each equal to Chromium's write", async ({ page }) => {
  await openViewOnly(page);
  await amendThroughForm(page);
  await fileDefect(page);

  const d = await download(page);
  expect(d.suggestedFilename()).toBe("reference-slice-changes.zip");
  const entries = await unzipped(d);
  expect(Object.keys(entries).filter((path) => !isGenerated(path)).sort()).toEqual([defect.file, amend.file].sort());
  expect(entries[amend.file]).toBe(amend.want);
  expect(entries[defect.file]).toBe(defect.want);
  await expect(page.getByRole("status").filter({ hasText: "Unzip reference-slice-changes.zip into reference-slice." })).toBeVisible();
});
