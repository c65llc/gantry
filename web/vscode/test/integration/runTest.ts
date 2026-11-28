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

async function main(): Promise<void> {
  const out = mkdtempSync(join(tmpdir(), "gantry-vscode-"));
  try {
    const fixtures = buildFixtures(examples, out);
    for (const [suite, workspace] of [
      ["diagnostics", fixtures.single],
      ["multiroot", fixtures.multiroot],
    ] as const) {
      console.log(`suite ${suite}: ${workspace}`);
      await runTests({
        version: VERSION,
        extensionDevelopmentPath: extension,
        extensionTestsPath: join(extension, "dist-test", "suite", "index.js"),
        extensionTestsEnv: { GANTRY_SUITE: suite, GANTRY_WORKSPACE: workspace },
        launchArgs: [
          workspace,
          "--disable-extensions",
          "--disable-workspace-trust",
          "--skip-welcome",
          "--skip-release-notes",
          `--user-data-dir=${join(out, `user-${suite}`)}`,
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
