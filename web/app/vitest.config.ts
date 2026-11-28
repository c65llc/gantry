// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    // test/budget.test.ts measures dist/ (it skips without a build).
    include: ["test/unit/**/*.test.{ts,tsx}", "test/budget.test.ts"],
    // The tests that drive the real gantry.wasm instantiate a 9 MB module.
    testTimeout: 30_000,
  },
});
