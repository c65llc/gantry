// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// From a question to a ruling: propose one, write its answer, leave and come
// back with the draft intact, mark it as ruled, and end with no findings, as
// the generated pages are written with it.

import { expectNoAxeViolations, hostFiles, lintPill, openExample, openFiles } from "./helpers.ts";
import { expect, test } from "./test.ts";

test("a proposed ruling is answered and marked as ruled in the app", async ({ page }) => {
  await openExample(page);
  await page.getByRole("banner").getByRole("button", { name: /^reference-slice/ }).click();
  await page.getByRole("menuitem", { name: "New Ruling…" }).click();
  const dialog = page.getByRole("dialog", { name: "New ruling" });
  await dialog.getByLabel("Noun", { exact: true }).fill("Empty state");
  await dialog.getByRole("button", { name: "Propose ruling" }).click();

  const form = page.getByRole("form", { name: "Answer empty-state" });
  const settle = form.getByRole("button", { name: "Mark as ruled" });
  await expect(settle).toBeDisabled();
  await expect(form.getByText("an answer", { exact: true })).toBeVisible();
  await form.getByLabel("Current answer (Markdown)").fill("Say what goes here and offer the first step.");

  // Looking at the evidence and coming back loses nothing.
  const subtitle = page.getByText(/Unsaved changes/).first();
  await expect(subtitle).toBeVisible();
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Compare" }).click();
  await page.goBack();
  await expect(form.getByLabel("Current answer (Markdown)")).toHaveValue("Say what goes here and offer the first step.");

  await form.getByRole("button", { name: "Save draft" }).click();
  await expect(form.getByRole("status").filter({ hasText: "still proposed" })).toBeVisible();
  await expect(page.getByText(/Unsaved changes/)).toHaveCount(0);

  for (const rule of await form.getByRole("textbox", { name: / default$/ }).all()) await rule.fill("The shared component.");
  for (const [field, value] of [["box", "{compact: 200}"], ["states", "[rest]"], ["touch", "44"], ["dark-edge", "None: it has no edge."], ["tokens", "[--space-4]"]] as const) {
    await form.getByLabel(new RegExp(`^${field}`)).fill(value);
  }
  await form.getByLabel("Assertion platform").selectOption("ios");
  await form.getByLabel("Test symbol").fill("TabBarIOSTests.testFiveDestinationsInOrder");
  await form.getByRole("button", { name: "Add assertion" }).click();
  await form.getByLabel("Who decides if the answer changes?").selectOption({ index: 1 });
  await expectNoAxeViolations(page);
  await settle.click();

  await expect(page.getByRole("button", { name: "Amend this ruling" })).toBeVisible();
  const files = await hostFiles(page);
  const file = Object.entries(files).find(([path]) => path.endsWith("rulings/empty-state.md"))?.[1] ?? "";
  expect(file).toContain("status: ruled");
  // Marked as ruled, it leaves nothing for Problems to report as an error.
  await expect(lintPill(page, /0 errors/)).toBeVisible();
});

test("an assertion naming no test is called out in the form", async ({ page }) => {
  await openExample(page);
  await page.getByRole("link", { name: "editability" }).first().click();
  await page.getByRole("button", { name: "Amend this ruling" }).click();
  const picker = page.getByRole("group", { name: "Add an assertion" });
  await picker.getByLabel("Assertion platform").selectOption("ios");
  await picker.getByLabel("Test symbol").fill("TabBarIOSTests.testFive");
  await expect(picker.locator("datalist option").first()).toHaveAttribute("value", /TabBarIOSTests\.testFive/);
  await expect(picker.getByRole("status")).toContainText("No test in ios's test files is called TabBarIOSTests.testFive.");
  await picker.getByLabel("Test symbol").fill("TabBarIOSTests.testFiveDestinationsInOrder");
  await expect(picker.getByRole("status")).toBeEmpty();
  await picker.getByLabel("Assertion kind").selectOption("gate-check");
  await expect(picker.getByLabel("Gate check")).toBeVisible();
});

test("a base project, which declares no gates, takes a gate check typed in", async ({ page }) => {
  await openExample(page);
  const files = await hostFiles(page);
  const config = "gantry.yaml";
  // A base has no tests, gates or defects of its own: only its platforms and rulings.
  await openFiles(page, {
    ...Object.fromEntries(Object.entries(files).filter(([path]) => path.includes("/rulings/"))),
    [config]: `version: 1\nbase: true\n${/^content:.*$/m.exec(files[config] ?? "")?.[0] ?? ""}\nplatforms:\n  web: {label: Web}\n  macos: {label: macOS}\n  ios: {label: iOS}\n  android: {label: Android}\nrulings: {required: [box, states, touch, dark-edge, tokens]}\n`,
  });
  await page.getByRole("link", { name: "editability" }).first().click();
  await page.getByRole("button", { name: "Amend this ruling" }).click();
  const picker = page.getByRole("group", { name: "Add an assertion" });
  await picker.getByLabel("Assertion kind").selectOption("gate-check");
  await picker.getByLabel("Gate check").fill("chrome#grey");
  await expect(picker.getByRole("status")).toBeEmpty();
  await picker.getByLabel("Assertion platform").selectOption("web");
  await picker.getByRole("button", { name: "Add assertion" }).click();
  await expect(page.getByRole("textbox", { name: "Assertions" })).toHaveValue("gate-check:web:chrome#grey");
});
