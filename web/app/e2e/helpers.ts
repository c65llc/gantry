// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// What the e2e specs share: axe, the CSP report collector, opening the
// example, and the app's e2e hook (src/e2e-hook.ts), which exists only
// when navigator.webdriver is true, as under Playwright.

import AxeBuilder from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";

import { expect } from "./test.ts";

export type Files = Record<string, string>;

/** The parts of the core types the specs read, as the hook hands them over. */
export interface Model {
  config: { content: string };
  rulings: { id: string; file: string }[];
  frames: { id: string; state: string }[];
}

export type EditOp = Record<string, string | string[]> & { op: string };

interface Hook {
  open(files: Files, name: string, blobs?: Record<string, number[]>): Promise<void>;
  files(): Promise<Files | null>;
  put(path: string, text: string): Promise<void>;
  failWrites(reasons: string[]): Promise<void>;
  model(): Model | null;
  apply(ops: EditOp[]): Promise<string>;
}

type HookWindow = { __gantryE2E: Hook };

/** cspViolations collects the page's Content-Security-Policy reports. */
export function cspViolations(page: Page): string[] {
  const seen: string[] = [];
  page.on("console", (msg) => {
    if (/Content[- ]Security[- ]Policy|Refused to/i.test(msg.text())) seen.push(msg.text());
  });
  return seen;
}

export async function expectNoAxeViolations(page: Page): Promise<void> {
  const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(
    results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => `${n.target.join(" ")} (${n.failureSummary ?? ""})`).join(", ")}`),
  ).toEqual([]);
}

/** lintPill is the header's lint summary, by its accessible name ("Lint: 0 errors, 0 warnings"). */
export function lintPill(page: Page, name: RegExp) {
  return page.getByRole("banner").getByRole("link", { name });
}

/** openExample opens reference-slice from the Open screen and waits for its lint. */
export async function openExample(page: Page): Promise<void> {
  await page.goto("./");
  await page.getByRole("button", { name: "Open Example Project" }).click();
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
}

async function waitForHook(page: Page): Promise<void> {
  await page.waitForFunction(() => "__gantryE2E" in globalThis);
}

/** openFiles opens files, and blobs as bytes, in a memory host through the e2e hook. */
export async function openFiles(page: Page, files: Files, name = "fixture", blobs: Record<string, Uint8Array> = {}): Promise<void> {
  await waitForHook(page);
  const bytes = Object.fromEntries(Object.entries(blobs).map(([p, b]) => [p, [...b]]));
  await page.evaluate(
    ([f, n, b]) => (globalThis as unknown as HookWindow).__gantryE2E.open(f, n, b),
    [files, name, bytes] as const,
  );
}

/** hostFiles is the open memory host's files as they are now. */
export async function hostFiles(page: Page): Promise<Files> {
  await waitForHook(page);
  const files = await page.evaluate(() => (globalThis as unknown as HookWindow).__gantryE2E.files());
  if (!files) throw new Error("no memory host is open");
  return files;
}

/** putFile changes a file of the open memory host underneath the app, as an editor or an agent would. */
export async function putFile(page: Page, path: string, text: string): Promise<void> {
  await waitForHook(page);
  await page.evaluate(([p, t]) => (globalThis as unknown as HookWindow).__gantryE2E.put(p, t), [path, text] as const);
}

/** failWrites makes the open memory host's next writes throw, one per reason, as a folder refusing them would. */
export async function failWrites(page: Page, ...reasons: string[]): Promise<void> {
  await waitForHook(page);
  await page.evaluate((r) => (globalThis as unknown as HookWindow).__gantryE2E.failWrites(r), reasons);
}

/** appModel is the model the app holds now. */
export async function appModel(page: Page): Promise<Model | null> {
  await waitForHook(page);
  return page.evaluate(() => (globalThis as unknown as HookWindow).__gantryE2E.model());
}

/** applyOps runs edit ops through the app's state, as a view's Save does, and gives the outcome. */
export async function applyOps(page: Page, ops: EditOp[]): Promise<string> {
  await waitForHook(page);
  return page.evaluate((o) => (globalThis as unknown as HookWindow).__gantryE2E.apply(o), ops);
}

/** addAssertions adds each kind:platform:symbol of assertions to form through its picker. */
export async function addAssertions(form: Locator, assertions: readonly string[]): Promise<void> {
  const picker = form.getByRole("group", { name: "Add an assertion" });
  for (const assertion of assertions) {
    const [kind = "", platform = "", ...symbol] = assertion.split(":");
    await picker.getByLabel("Assertion kind").selectOption(kind);
    await picker.getByLabel("Assertion platform").selectOption(platform);
    const ref = symbol.join(":");
    if (kind === "gate-check") await picker.getByLabel("Gate check").selectOption(ref);
    else await picker.getByLabel("Test symbol").fill(ref);
    await picker.getByRole("button", { name: "Add assertion" }).click();
  }
}
