// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Runs the integration suites in VS Code 1.105.0, the oldest version
// engines.vscode allows, downloaded by @vscode/test-electron, so a run is
// the same on every machine. Each suite opens its own workspace, built
// fresh from examples/.

import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import { runTests } from "@vscode/test-electron";

import { buildFixtures } from "../fixtures/fixtures.ts";

const VERSION = "1.105.0";

// Bundled into dist-test/, so the package is one folder up.
const extension = resolve(__dirname, "..");
const examples = resolve(extension, "../../examples");
// Each suite's VS Code profile, logs included, kept for CI to upload when a run fails.
const results = join(extension, "test-results");

async function main(): Promise<void> {
  const out = mkdtempSync(join(tmpdir(), "gantry-vscode-"));
  rmSync(results, { recursive: true, force: true });
  try {
    const fixtures = buildFixtures(examples, out);
    for (const [suite, workspace] of [
      ["diagnostics", fixtures.single],
      ["multiroot", fixtures.multiroot],
      ["refs", fixtures.refs],
      ["refs-anylang", fixtures.refs],
      ["lens", fixtures.single],
      ["commands", fixtures.edits],
      ["evidence", fixtures.evidence],
      ["panel", fixtures.panel],
    ] as const) {
      // GANTRY_SUITES=a,b runs only those suites, for a quick loop on one.
      const only = process.env["GANTRY_SUITES"]?.split(",");
      if (only && !only.includes(suite)) continue;
      console.log(`suite ${suite}: ${workspace}`);
      await runTests({
        version: VERSION,
        extensionDevelopmentPath: extension,
        extensionTestsPath: join(extension, "dist-test", "suite", "index.js"),
        // GANTRY_PANEL_TEST turns on the record panel's test-only messages
        // (panel.ts); it is set here and nowhere else.
        extensionTestsEnv: { GANTRY_SUITE: suite, GANTRY_WORKSPACE: workspace, GANTRY_PANEL_TEST: "1" },
        launchArgs: [
          workspace,
          "--disable-extensions",
          "--disable-workspace-trust",
          "--skip-welcome",
          "--skip-release-notes",
          `--user-data-dir=${join(results, suite)}`,
          // Ubuntu 24.04 restricts unprivileged user namespaces through
          // AppArmor, which kills Electron's sandbox on CI's Linux runners.
          ...(process.platform === "linux" ? ["--no-sandbox"] : []),
        ],
      });
    }
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
}

main().catch((err: unknown) => {
  console.error(err);
  process.exit(1);
});
