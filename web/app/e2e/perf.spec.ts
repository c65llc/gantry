// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The ledger of a 300-ruling project renders in under 2 s, at the CI
// runner's speed (e2e/cpu.ts), on Starboard's model (its perf.spec.ts): the
// clock runs from opening the project to every ruling's row in the table.
// The project is generated here: examples/reference-slice with 300 copies
// of its naming-labels ruling, each under its own ID. CPU throttling is a
// Chromium (CDP) feature, so the spec runs there, in its own project
// (playwright.config.ts), after the others and alone.
//
// Core runs in a worker that CDP cannot throttle, so the spec records when
// the worker was busy, from each call posted to its reply, and scales that
// by the worker's rate (e2e/cpu.ts): the budget is of the time at the
// runner's speed. On the runner itself the rate is 1 and the two are one.
// Lint is not in it: the ledger shows once the project is modelled, and
// lint, which takes core several times as long, follows; core's worker
// answers in order, and the model is asked for first.

import { expect, test } from "./test.ts";
import { atRunnerSpeed, note, runAtRunnerSpeed } from "./cpu.ts";
import type { Page } from "@playwright/test";
import { appModel } from "./helpers.ts";
import type { Files } from "./helpers.ts";
import { referenceSlice, RULING } from "./fixtures/reference-slice.ts";

const RULINGS = 300;
const BUDGET_MS = 2_000;

/** largeLedger is reference-slice with RULINGS more rulings, made from naming-labels. */
function largeLedger(): Files {
  const files = referenceSlice();
  const template = files[RULING];
  if (template === undefined) throw new Error(`${RULING} is missing from examples/reference-slice`);
  for (let i = 1; i <= RULINGS; i++) {
    const id = `generated-${String(i).padStart(3, "0")}`;
    files[`docs/design/rulings/${id}.md`] = template
      .replace(/^id: naming-labels$/m, `id: ${id}`)
      .replace(/^noun: Naming labels$/m, `noun: Generated ruling ${i}`);
  }
  return files;
}

test.skip(({ browserName }) => browserName !== "chromium", "CPU throttling to the runner's speed is Chromium's (CDP)");

test(`the ledger of a ${RULINGS}-ruling project renders in under 2 s`, async ({ page }) => {
  await watchWorkers(page);
  await page.goto("./");
  await page.waitForFunction(() => "__gantryE2E" in globalThis);
  const rates = await runAtRunnerSpeed(page, test.info());
  const files = largeLedger();
  const total = RULINGS + 3; // and reference-slice's own three

  // The clock starts as a user would open a project: with the app loaded
  // and core started (state.warm, which the app runs as it starts), and
  // with the project's files already in the page, as a folder's are on
  // disk. Handing 300 files from Playwright to the page is the harness's
  // work, and so is gantry.wasm starting in a page that has only just
  // loaded.
  await page.evaluate(() => (globalThis as unknown as PerfWindow).__gantryE2E.ready());
  await page.evaluate((f) => {
    (globalThis as unknown as PerfWindow).__perfFiles = f;
  }, files);

  const started = await now(page);
  await page.evaluate(() => {
    const w = globalThis as unknown as PerfWindow;
    return w.__gantryE2E.open(w.__perfFiles, "large");
  });
  // Found by CSS selector while the clock runs: resolving role locators on a
  // page of some thousands of cells is Playwright's work, not the app's.
  await expect(page.locator("table.ledger__table tbody tr")).toHaveCount(total, { timeout: 30_000 });
  const finished = await now(page);
  const ms = finished - started;
  const workerMs = await workerBusy(page, started, finished);
  const runnerMs = atRunnerSpeed(ms, workerMs, rates);
  note(
    test.info(),
    "perf",
    `ledger of ${total} rulings in ${ms.toFixed(0)} ms, the worker busy ${workerMs.toFixed(0)} ms of it; ` +
      `${runnerMs.toFixed(0)} ms at the runner's speed`,
  );
  expect(runnerMs, `ledger of ${total} rulings rendered in ${runnerMs.toFixed(0)} ms at the runner's speed`).toBeLessThan(BUDGET_MS);

  // What was measured is the ledger, with every ruling the model holds.
  expect((await appModel(page))?.rulings).toHaveLength(total);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ledger");
  await expect(page.getByRole("link", { name: "generated-300", exact: true })).toBeVisible();
});

interface PerfWindow {
  __gantryE2E: { ready(): Promise<void>; open(files: Files, name: string): Promise<void> };
  __perfFiles: Files;
}

/** now is the page's clock (performance.now), in ms. */
function now(page: Page): Promise<number> {
  return page.evaluate(() => performance.now());
}

interface WorkerLog {
  /** Each call's [posted, replied] on the page's clock; replied is null until it is. */
  calls: Map<unknown, [number, number | null]>;
}

/**
 * watchWorkers records, on the page's clock, when each message to a
 * dedicated worker that carries an id (a core call) is posted and when the
 * reply with that id comes. Core's worker answers one call at a time, so a
 * call is busy from the later of its posting and the previous reply.
 */
async function watchWorkers(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const log: WorkerLog = { calls: new Map() };
    (globalThis as unknown as { __gantryWorkers: WorkerLog }).__gantryWorkers = log;
    const Base = globalThis.Worker;
    globalThis.Worker = class extends Base {
      constructor(url: string | URL, options?: WorkerOptions) {
        super(url, options);
        this.addEventListener("message", (e: MessageEvent<{ id?: unknown }>) => {
          const call = e.data?.id === undefined ? undefined : log.calls.get(e.data.id);
          if (call && call[1] === null) call[1] = performance.now();
        });
      }
      override postMessage(message: unknown, options?: StructuredSerializeOptions | Transferable[]): void {
        const id = (message as { id?: unknown } | null)?.id;
        if (id !== undefined) log.calls.set(id, [performance.now(), null]);
        super.postMessage(message, options as StructuredSerializeOptions);
      }
    };
  });
}

/**
 * workerBusy is how long the worker was busy, between from and to, with
 * calls it had answered by to: those the ledger waited on. A call still
 * running at to (lint) is not one.
 */
async function workerBusy(page: Page, from: number, to: number): Promise<number> {
  const calls = await page.evaluate(() =>
    [...(globalThis as unknown as { __gantryWorkers: WorkerLog }).__gantryWorkers.calls.values()],
  );
  let busy = 0;
  let free = from;
  for (const [posted, replied] of calls.sort((a, b) => a[0] - b[0])) {
    if (replied === null || replied > to) continue;
    const start = Math.max(posted, free);
    if (replied > start) busy += replied - start;
    free = Math.max(free, replied);
  }
  return busy;
}
