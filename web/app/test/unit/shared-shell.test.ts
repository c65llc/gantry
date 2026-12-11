// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by this test.
//
// The window's shell (AppShell, the start screen, the chrome state) is the
// same file in each of the three apps; what differs between them is in
// src/shell-adapter.ts, each app's ShellHost (src/shell-host.ts). This test
// fails when a shared file no longer has the hash the manifest lists, so a
// change to one is made on purpose: change it in all three apps with the
// same diff (git apply), then update the manifest, the same in all three,
// from web/app:
//
//   sha256sum $(cut -c67- shared-shell.sha256) > shared-shell.sha256
//
// With SHELL_SIBLINGS set to the other apps' web/app folders (colon
// separated), it also checks that their manifests are this one.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const root = fileURLToPath(new URL("../../", import.meta.url));
const manifestText = readFileSync(join(root, "shared-shell.sha256"), "utf8");

/** The manifest's lines, as sha256sum writes them: the hash, two spaces, the path from web/app. */
const manifest = manifestText
  .split("\n")
  .filter((line) => line.trim() !== "")
  .map((line) => {
    const m = /^([0-9a-f]{64}) {2}(\S+)$/.exec(line);
    if (!m) throw new Error(`shared-shell.sha256: not a sha256sum line: ${line}`);
    return { hash: m[1] as string, path: m[2] as string };
  });

const sha256 = (path: string) => createHash("sha256").update(readFileSync(join(root, path))).digest("hex");

describe("the shared shell", () => {
  it("lists the shell, its host interface and this test", () => {
    expect(manifest.map((e) => e.path)).toEqual(
      expect.arrayContaining(["src/shell-host.ts", "src/components/AppShell.tsx", "src/views/Open.tsx", "src/shell.ts", "test/unit/shared-shell.test.ts"]),
    );
  });

  it.each(manifest)("$path is the file the manifest lists", ({ hash, path }) => {
    expect(sha256(path), `${path} differs from the shared copy: change it in Starboard, Gantry and Airframe alike, then update shared-shell.sha256`).toBe(hash);
  });

  it.each(manifest)("$path says it is shared", ({ path }) => {
    expect(readFileSync(join(root, path), "utf8")).toContain("Shared shell: byte-identical in Starboard, Gantry and Airframe");
  });

  const siblings = (process.env["SHELL_SIBLINGS"] ?? "").split(":").filter(Boolean);
  if (siblings.length > 0) {
    it.each(siblings)("is the same in %s", (dir) => {
      expect(readFileSync(join(dir, "shared-shell.sha256"), "utf8")).toBe(manifestText);
    });
  }
});
