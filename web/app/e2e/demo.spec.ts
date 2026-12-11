// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// /app/?demo=<name>: the walkthroughs on uijig.com embed the app opened on
// one of their examples, which it reads from uijig.com/demos/<name>.json,
// evidence frames included as base64 blobs. The tests answer that address
// themselves, so nothing leaves the machine.

import { kbProject } from "./fixtures/kb-project.ts";
import { expect, test } from "./test.ts";

test.describe("Live demos", () => {
  test("?demo= opens the example from uijig.com, on the route in the address", async ({ page }) => {
    const { files, blobs } = kbProject();
    const b64 = Object.fromEntries(Object.entries(blobs).map(([p, b]) => [p, Buffer.from(b).toString("base64")]));
    let asked = "";
    await page.route("https://uijig.com/demos/**", (route) => {
      asked = route.request().url();
      return route.fulfill({ contentType: "application/json", headers: { "access-control-allow-origin": "*" }, body: JSON.stringify({ name: "calendar", files, blobs: b64 }) });
    });
    await page.goto("./?demo=calendar#/defects");
    await expect(page).toHaveURL(/#\/defects$/, { timeout: 30_000 });
    await expect(page.getByText("calendar").first()).toBeVisible();
    expect(asked).toBe("https://uijig.com/demos/calendar.json");
  });

  test("an unknown demo leaves the Open screen with the reason", async ({ page }) => {
    await page.route("https://uijig.com/demos/**", (route) => route.fulfill({ status: 404, headers: { "access-control-allow-origin": "*" }, body: "" }));
    await page.goto("./?demo=nope");
    await expect(page.getByText(/There is no nope demo/)).toBeVisible({ timeout: 30_000 });
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Gantry");
  });
});
