// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The perf spec's budget (the ledger of a 300-ruling project renders in
// under 2 s) is about the CI runner, a GitHub ubuntu VM some three to four
// times slower than a recent laptop. A budget met only on the faster
// machine passes locally and fails in CI. So the spec first slows the page
// to the runner's speed: a fixed benchmark is timed in the page, and
// Chromium's CPU throttling makes up the difference. On the runner, or
// anything slower, it is not throttled at all, so the budget is never
// eased; the rate and the benchmark go into the test's annotations.
// GANTRY_CPU_RATE=<n> sets the rate instead, to profile at a fixed
// slowdown. The helper is Starboard's (its e2e/cpu.ts).
//
// Unlike Starboard's, Gantry's page waits on a worker: core (Go compiled
// to WebAssembly) runs in one, and CDP throttles only a page's main thread
// ("Operation is only supported for pages, not workers"). Throttling the
// page alone let a local run time core at the laptop's speed: 1.3 s here
// was 2.9 s on the runner, nearly all of it core. So the benchmark is also
// timed in a worker (workerRate), and the spec scales the time the worker
// was busy by it (atRunnerSpeed).

import type { Page, TestInfo } from "@playwright/test";

/** The benchmark's median on the CI runner, in ms (about 3.5 times a 2025 laptop's 25 ms). */
export const RUNNER_BENCH_MS = 90;
const MAX_RATE = 8;

/**
 * benchmark is a fixed JavaScript workload's median time over five runs.
 * The page runs it, and a worker runs its source; it is self-contained so
 * that both can.
 */
function benchmark(): number {
  const runs: number[] = [];
  for (let r = 0; r < 5; r++) {
    const t0 = performance.now();
    const a: number[] = [];
    for (let i = 0; i < 200_000; i++) a.push((i * 7919) % 10007);
    a.sort((p, q) => p - q);
    let x = 0;
    for (const v of a) x = (x + v) | 0;
    runs.push(performance.now() - t0 + (x & 0));
  }
  return runs.sort((p, q) => p - q)[2] ?? 0;
}

// Where the worker's copy is served (by the test, not the app), on the
// app's origin, as its CSP's worker-src is 'self'.
const BENCH_WORKER = "__gantry-cpu-bench.js";

/** bench is the benchmark's time in the page's main thread. */
function bench(page: Page): Promise<number> {
  return page.evaluate(benchmark);
}

/** benchWorker is the benchmark's time in a dedicated worker of the page. */
async function benchWorker(page: Page): Promise<number> {
  await page.route(`**/${BENCH_WORKER}`, (route) =>
    route.fulfill({ contentType: "text/javascript", body: `onmessage = () => postMessage((${benchmark.toString()})());` }),
  );
  return page.evaluate(
    (url) =>
      new Promise<number>((resolve, reject) => {
        const w = new Worker(new URL(url, location.href));
        w.onmessage = (e: MessageEvent<number>) => {
          w.terminate();
          resolve(e.data);
        };
        w.onerror = (e) => reject(new Error(`the benchmark worker failed: ${e.message}`));
        w.postMessage(null);
      }),
    BENCH_WORKER,
  );
}

function rateFor(measured: number, fixed: number): number {
  return fixed >= 1 ? fixed : Math.min(MAX_RATE, Math.max(1, RUNNER_BENCH_MS / Math.max(measured, 1)));
}

/** The page's rate (its main thread is throttled by it) and its workers' (which no throttle reaches). */
export interface Rates {
  rate: number;
  workerRate: number;
}

/**
 * runAtRunnerSpeed throttles page's CPU (Chromium) so it runs no faster
 * than the CI runner, and returns the rate, with the rate its workers
 * would need, for atRunnerSpeed.
 */
export async function runAtRunnerSpeed(page: Page, info: TestInfo): Promise<Rates> {
  const measured = await bench(page);
  const inWorker = await benchWorker(page);
  const fixed = Number(process.env["GANTRY_CPU_RATE"] ?? "");
  const rate = rateFor(measured, fixed);
  const workerRate = rateFor(inWorker, fixed);
  if (rate > 1) {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Emulation.setCPUThrottlingRate", { rate });
  }
  const why = fixed >= 1 ? "as GANTRY_CPU_RATE says" : `to the runner's ${RUNNER_BENCH_MS} ms`;
  note(info, "cpu", `benchmark ${measured.toFixed(1)} ms, in a worker ${inWorker.toFixed(1)} ms; throttled ×${rate.toFixed(2)}, workers scaled ×${workerRate.toFixed(2)}, ${why}`);
  return { rate, workerRate };
}

/**
 * atRunnerSpeed is how long ms of wall clock, in which a worker was busy
 * for workerMs, would take on the runner: the main thread already runs at
 * its speed, and the worker's time is scaled by workerRate.
 */
export function atRunnerSpeed(ms: number, workerMs: number, rates: Rates): number {
  return ms + workerMs * (rates.workerRate - 1);
}

/** note adds an annotation and prints it, so CI's log carries it as well as the report. */
export function note(info: TestInfo, type: string, description: string): void {
  info.annotations.push({ type, description });
  console.log(`${type}: ${description}`);
}
