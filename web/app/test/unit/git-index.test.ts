// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// git-index.ts against indexes git itself writes, in each format version.

import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { savedInIndex } from "../../src/git-index.ts";

const RULING = "docs/design/rulings/tab-bar.md";
const TEXT = "---\nid: tab-bar\n---\n\nA naïve rule.\n";
let dir: string;

const git = (...args: string[]) =>
  execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.fsmonitor=false", ...args], { cwd: dir, stdio: "pipe", env: { ...process.env, GIT_CONFIG_GLOBAL: "/dev/null", GIT_CONFIG_NOSYSTEM: "1" } });
const put = (path: string, text: string) => {
  mkdirSync(join(dir, path, ".."), { recursive: true });
  writeFileSync(join(dir, path), text);
};
const index = () => new Uint8Array(readFileSync(join(dir, ".git/index")));

beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "gantry-git-"));
  git("init", "-q");
  // Neighbours whose names share a start and vary in length, so every padding and prefix case comes up.
  for (let i = 0; i < 12; i++) put(`docs/design/rulings/tab-${"x".repeat(i)}.md`, `${i}\n`);
  put("gantry.yaml", "version: 1\n");
  put("zz/last.txt", "z\n");
  put(RULING, TEXT);
});
afterEach(() => rmSync(dir, { recursive: true, force: true }));

describe.each([2, 4])("git's index, version %i", (version) => {
  beforeEach(() => {
    git("add", "-A");
    git("update-index", "--index-version", String(version));
    expect(index()[7]).toBe(version);
  });

  it("knows a file git has as it is now, one changed since, and one it has never had", async () => {
    expect(await savedInIndex(index(), RULING, TEXT)).toBe("saved");
    expect(await savedInIndex(index(), "zz/last.txt", "z\n")).toBe("saved");
    expect(await savedInIndex(index(), RULING, `${TEXT}More\n`)).toBe("changed");
    expect(await savedInIndex(index(), "docs/design/rulings/new.md", TEXT)).toBe("untracked");
    // A committed file is in the index as an added one is.
    git("commit", "-qm", "x");
    expect(await savedInIndex(index(), RULING, TEXT)).toBe("saved");
  });

  it("takes a file checked out with CRLF as the LF text git holds", async () => {
    expect(await savedInIndex(index(), RULING, TEXT.replaceAll("\n", "\r\n"))).toBe("saved");
  });
});

it("reads version 3, and does not take a file only marked to be added as saved", async () => {
  git("add", "gantry.yaml");
  git("add", "-N", RULING);
  expect(index()[7]).toBe(3);
  expect(await savedInIndex(index(), RULING, TEXT)).toBe("changed");
  expect(await savedInIndex(index(), "gantry.yaml", "version: 1\n")).toBe("saved");
});

it("says a file in an unresolved merge is changed", async () => {
  git("add", "-A");
  git("commit", "-qm", "base");
  git("checkout", "-qb", "other");
  put(RULING, "theirs\n");
  git("commit", "-qam", "theirs");
  git("checkout", "-q", "-");
  put(RULING, "ours\n");
  git("commit", "-qam", "ours");
  expect(() => git("merge", "-q", "other")).toThrow();
  expect(await savedInIndex(index(), RULING, "theirs\n")).toBe("changed");
});

it("cannot tell from an index it does not know, a split one, or one of SHA-256 objects", async () => {
  vi.spyOn(console, "warn").mockImplementation(() => undefined);
  expect(await savedInIndex(new Uint8Array([1, 2, 3]), RULING, TEXT)).toBe("unknown");
  git("add", "-A");
  git("update-index", "--split-index");
  expect(await savedInIndex(index(), RULING, TEXT)).toBe("unknown");
  rmSync(join(dir, ".git"), { recursive: true });
  git("init", "-q", "--object-format=sha256");
  git("add", "-A");
  expect(await savedInIndex(index(), RULING, TEXT)).toBe("unknown");
});
