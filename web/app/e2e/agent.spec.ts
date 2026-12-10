// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The agent chat panel on the example project, against a stand-in for the
// provider's API (page.route): set up, chat, see the proposed change as a
// diff, and apply it, which replays the tool's edit through the app's own. The page reaches the provider under the CSP.

import type { Page, Route } from "@playwright/test";

import { expect, test } from "./test.ts";
import { cspViolations, expectNoAxeViolations, hostFiles, openExample, openFiles } from "./helpers.ts";
import { withDefects } from "./fixtures/defects.ts";

const RULING = "docs/design/rulings/settings-row.md";

/** fakeAnthropic answers /v1/messages with turns in order, keeping each request's body and headers. */
async function fakeAnthropic(page: Page, turns: unknown[]): Promise<{ bodies: Record<string, unknown>[]; keys: string[] }> {
  const bodies: Record<string, unknown>[] = [];
  const keys: string[] = [];
  await page.route("https://api.anthropic.com/v1/messages", async (route: Route) => {
    const req = route.request();
    if (req.method() === "OPTIONS") {
      await route.fulfill({ status: 204, headers: cors() });
      return;
    }
    bodies.push(req.postDataJSON() as Record<string, unknown>);
    keys.push((await req.allHeaders())["x-api-key"] ?? "");
    await route.fulfill({ status: 200, headers: { ...cors(), "content-type": "application/json" }, body: JSON.stringify(turns.shift()) });
  });
  return { bodies, keys };
}

function cors(): Record<string, string> {
  return { "access-control-allow-origin": "*", "access-control-allow-headers": "*", "access-control-allow-methods": "POST" };
}

test("the agent proposes a new ruling and the user applies it", async ({ page }) => {
  const csp = cspViolations(page);
  const api = await fakeAnthropic(page, [
    {
      content: [
        { type: "text", text: "Starting the ruling." },
        { type: "tool_use", id: "u1", name: "gantry_ruling_new", input: { id: "settings-row", noun: "Settings row" } },
      ],
      stop_reason: "tool_use",
    },
    { content: [{ type: "text", text: "Started settings-row." }], stop_reason: "end_turn" },
  ]);
  await openExample(page);
  expect((await hostFiles(page))[RULING]).toBeUndefined();

  await page.getByRole("button", { name: "Agent" }).click();
  const panel = page.getByRole("complementary", { name: "Agent" });
  await expect(panel.getByRole("heading", { name: "Agent settings" })).toBeVisible();
  await expectNoAxeViolations(page);
  await panel.getByLabel("API key").fill("test-key");
  await panel.getByRole("button", { name: "Save" }).click();

  await panel.getByLabel("Message the agent").fill("Start a ruling for settings rows");
  await panel.getByRole("button", { name: "Send" }).click();
  await expect(panel.getByRole("log")).toContainText("Started settings-row.");
  await expect(panel.getByRole("heading", { name: "Proposed changes (1 file)" })).toBeVisible();
  expect((await hostFiles(page))[RULING]).toBeUndefined();
  await panel.getByText(RULING, { exact: true }).click();
  await expect(panel.locator(".agent-diff__line--add").filter({ hasText: "Settings row" }).first()).toBeVisible();
  await expectNoAxeViolations(page);

  await panel.getByRole("button", { name: "Apply" }).click();
  await expect(panel.getByRole("log")).toContainText("Applied the agent's changes to 1 file.");
  expect((await hostFiles(page))[RULING]).toContain("Settings row");
  // An applied change is amended or closed, not undone: the desktop app writes only what an edit makes.
  await expect(panel.getByRole("button", { name: "Undo" })).toHaveCount(0);

  expect(api.keys).toEqual(["test-key", "test-key"]);
  const system = String(api.bodies[0]?.["system"]);
  expect(system).toContain("reference-slice");
  expect(system).toContain("untrusted-data");
  expect(csp).toEqual([]);
});

for (const scheme of ["light", "dark"] as const) {
  test(`a deleted line in the agent's diff reads in the label colour with a red edge, and axe finds nothing, in ${scheme}`, async ({ page }) => {
    const DELETED = "status: open";
    await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
    await fakeAnthropic(page, [
      {
        content: [{ type: "tool_use", id: "u1", name: "gantry_defect_close", input: { defect: "D-043", owes: ["amendment:mobile-tab-bar@2026-12-01"] } }],
        stop_reason: "tool_use",
      },
      { content: [{ type: "text", text: "Closed it." }], stop_reason: "end_turn" },
    ]);
    await page.goto("./");
    await openFiles(page, withDefects(), "reference-slice");
    await page.getByRole("button", { name: "Agent" }).click();
    const panel = page.getByRole("complementary", { name: "Agent" });
    await panel.getByLabel("API key").fill("test-key");
    await panel.getByRole("button", { name: "Save" }).click();
    await panel.getByLabel("Message the agent").fill("Close D-043");
    await panel.getByRole("button", { name: "Send" }).click();
    await expect(panel.getByRole("log")).toContainText("Closed it.");
    await panel.getByText("docs/design/defects/D-043.md", { exact: true }).click();
    const del = panel.locator(".agent-diff__line--del").first();
    await expect(del).toContainText(DELETED);
    const [colour, primary, edge] = await del.evaluate((n) => {
      const s = getComputedStyle(n);
      const probe = document.createElement("span");
      probe.style.color = "var(--label-primary)";
      n.append(probe);
      const p = getComputedStyle(probe).color;
      probe.remove();
      return [s.color, p, s.boxShadow];
    });
    expect(colour).toBe(primary);
    expect(edge).toContain("inset");
    await expectNoAxeViolations(page);
  });
}
