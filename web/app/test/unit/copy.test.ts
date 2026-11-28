// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

import { DOWNLOAD_HINT, PENDING_LABEL } from "../../src/copy.ts";

const read = (f: string) => readFileSync(new URL(`../../src/components/${f}`, import.meta.url), "utf8");

describe("the advice to download queued changes", () => {
  it("names the header's button, from the one constant the button's label is built from", () => {
    expect(DOWNLOAD_HINT).toContain(PENDING_LABEL);
    expect(read("AppHeader.tsx")).toContain("${PENDING_LABEL} (${count})");
  });

  it("is used by every form that queues, and none names another control", () => {
    for (const f of ["AmendForm.tsx", "NewDefect.tsx", "CloseDefect.tsx", "NewPass.tsx"]) {
      const src = read(f);
      expect(src, f).toContain("${DOWNLOAD_HINT}");
      expect(src, f).not.toContain("Pending changes");
    }
  });
});
