// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The web trace helper that `gantry motion-helper` prints
// (internal/motion/gantry-motion.mjs): run in each engine, it traces what an
// action starts, in the version 1 trace format `gantry evidence add --kind
// trace` reads. The page is set content, not the app: the helper is for the
// projects gantry checks.

import { expect, test } from "./test.ts";
import { traceMotion } from "../../../internal/motion/gantry-motion.mjs";

const page_ = `<!doctype html>
<style>
  #sheet { transform: translateY(100%); transition: transform 220ms cubic-bezier(0.2, 0, 0, 1) 30ms; }
  #sheet.open { transform: none; }
  @keyframes pop { from { opacity: 0 } to { opacity: 1 } }
  .badge.on { animation: pop 150ms ease-in 0s; }
  .spinner { animation: pop 1s linear infinite; }
</style>
<main data-region="checkout">
  <button id="open" onclick="document.getElementById('sheet').classList.add('open'); document.querySelector('.badge').classList.add('on')">open</button>
  <div class="spinner"></div>
  <div id="sheet" data-motion-token="sheet-enter">sheet</div>
  <span class="badge count">3</span>
</main>`;

test("traces the transitions and animations an action starts", async ({ page }) => {
  await page.setContent(page_);
  const trace = await traceMotion(page, () => page.click("#open"), { screen: "cart.main", state: "filled" });
  expect(trace).toMatchObject({ version: 1, reducedMotion: false, screen: "cart.main", state: "filled" });
  // The spinner was running before the action, so it is not in the trace.
  expect(trace.animations).toHaveLength(2);
  const sheet = trace.animations.find((a) => a.target === "div#sheet");
  expect(sheet).toEqual({
    target: "div#sheet",
    region: "checkout",
    token: "sheet-enter",
    type: "transition",
    property: "transform",
    duration: 220,
    delay: 30,
    easing: "cubic-bezier(0.2, 0, 0, 1)",
  });
  const badge = trace.animations.find((a) => a.target === "span.badge.count");
  expect(badge).toEqual({
    target: "span.badge.count",
    region: "checkout",
    type: "animation",
    property: "pop",
    duration: 150,
    delay: 0,
    easing: "ease-in",
  });
});

test("marks a trace taken under reduced motion", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setContent(page_);
  const trace = await traceMotion(page, () => page.click("#open"), { settle: 0 });
  expect(trace.reducedMotion).toBe(true);
  expect(trace).not.toHaveProperty("screen");
});

test("refuses a settle that is not a time", async ({ page }) => {
  await page.setContent(page_);
  await expect(traceMotion(page, () => undefined, { settle: -1 })).rejects.toThrow(/settle is -1/);
});
