// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The guards on the calls between the page and the desktop app's Rust
// side, in both directions: the arguments the page sends, each command's
// answer, a refusal, and the events: files-changed, capture-dropped and
// capture-ready. The command list is held to build.rs and the capability.

import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

import {
  checkArgs,
  checkCaptureDropped,
  checkCaptureReady,
  checkFilesChanged,
  checkRefusal,
  checkResult,
  AGENT_COMMANDS,
  CLI_COMMANDS,
  GIT_ACCESS_COMMANDS,
  HISTORY_COMMANDS,
  MENU_COMMANDS,
  STUDIO_COMMANDS,
  COMMANDS,
  inTauri,
  isBaseName,
  MAX_HEAD_BYTES,
} from "../../src/host/tauri-messages.ts";
import { FOLDER_REASON } from "../../src/model/ingest.ts";
import type { Command } from "../../src/host/tauri-messages.ts";

const BAD_PATHS = ["", "/etc/hosts", "../outside", "a/../../b", "a//b", "./a", "a\\b", "C:\\x", "\\\\?\\C:\\x"];

const ABOUT = { label: "Edit", kept: [] };

describe("inTauri", () => {
  it("is the desktop window's own global, never the user agent", () => {
    expect(inTauri({ __TAURI_INTERNALS__: {} })).toBe(true);
    expect(inTauri({})).toBe(false);
    expect(inTauri()).toBe(false);
  });
});

describe("checkArgs (page → Rust)", () => {
  it("passes each command's arguments", () => {
    const good: [Command, unknown][] = [
      ["open_dialog", {}],
      ["recents", {}],
      ["open_recent", { path: "/home/someone/project" }],
      ["initialize_project", { files: { "gantry.yaml": "version: 1\n", "docs/design/rulings/.gitkeep": "" } }],
      ["cli_run", { rootId: 0, action: "sweep" }],
      ["cli_run", { rootId: 2, action: "evidence-pull" }],
      ["list", { rootId: 0 }],
      ["read_text", { rootId: 1, path: "gantry.yaml" }],
      ["read_head", { rootId: 1, path: "docs/design/evidence/blobs/x.png", n: 1024 }],
      ["read_blob", { rootId: 1, path: "docs/design/evidence/blobs/x.png" }],
      ["stat", { rootId: 2, path: "docs/design/rulings/a.md" }],
      ["write", { rootId: 0, changes: { "docs/design/a.md": "x", "docs/design/generated/i.md": null }, blobs: {}, about: { label: "Edit", kept: ["docs/design/a.md"] } }],
      ["write", { rootId: 0, changes: {}, blobs: { "evidence/blobs/x.png": "iVBORw0KGgo=" }, about: { label: "Record Capture", kept: [] } }],
      ["git_head", { rootId: 0 }],
      ["refresh", { rootId: 0 }],
    ];
    for (const [cmd, args] of good) expect(checkArgs(cmd, args), `${cmd} ${JSON.stringify(args)}`).toEqual({ ok: true, value: args });
  });

  it("refuses an unknown command, missing or extra arguments, and a bad root id", () => {
    expect(checkArgs("shell" as Command, {}).ok).toBe(false);
    expect(checkArgs("list", null).ok).toBe(false);
    expect(checkArgs("list", {}).ok).toBe(false);
    expect(checkArgs("open_dialog", { path: "/x" }).ok).toBe(false);
    expect(checkArgs("read_text", { rootId: 0, path: "a.md", extra: 1 }).ok).toBe(false);
    // The page names no content directory: Rust reads it from gantry.yaml.
    expect(checkArgs("write", { rootId: 0, content: ".", changes: { "a.md": "x" }, blobs: {}, about: ABOUT }).ok).toBe(false);
    for (const rootId of [-1, 1.5, "0", null, 2 ** 32, Number.NaN]) {
      expect(checkArgs("list", { rootId }).ok, String(rootId)).toBe(false);
    }
  });

  it("refuses every path that is not project-relative, wherever it rides", () => {
    for (const path of [...BAD_PATHS, 7, null]) {
      for (const [cmd, args] of [
        ["read_text", { rootId: 0, path }],
        ["read_blob", { rootId: 0, path }],
        ["stat", { rootId: 0, path }],
        ["read_head", { rootId: 0, path, n: 8 }],
        ...(typeof path === "string"
          ? [
              ["write", { rootId: 0, changes: { [path]: "x" }, blobs: {}, about: ABOUT }],
              ["write", { rootId: 0, changes: {}, blobs: { [path]: "eA==" }, about: ABOUT }],
            ]
          : []),
      ] as [Command, unknown][]) {
        expect(checkArgs(cmd, args).ok, `${cmd} ${JSON.stringify(args)}`).toBe(false);
      }
    }
  });

  it("refuses a head past the cap, an empty write, a blob that is not base64, and a path in both maps", () => {
    expect(checkArgs("read_head", { rootId: 0, path: "a", n: MAX_HEAD_BYTES + 1 }).ok).toBe(false);
    expect(checkArgs("read_head", { rootId: 0, path: "a", n: -1 }).ok).toBe(false);
    expect(checkArgs("write", { rootId: 0, changes: {}, blobs: {}, about: ABOUT }).ok).toBe(false);
    expect(checkArgs("write", { rootId: 0, changes: { "a.md": 3 }, blobs: {}, about: ABOUT }).ok).toBe(false);
    expect(checkArgs("write", { rootId: 0, changes: {}, blobs: { "a.png": "not base64!" }, about: ABOUT }).ok).toBe(false);
    expect(checkArgs("write", { rootId: 0, changes: { "a.png": "x" }, blobs: { "a.png": "eA==" }, about: ABOUT }).ok).toBe(false);
    for (const about of [undefined, "Edit", { label: "Edit" }, { label: 1, kept: [] }, { label: "Edit", kept: ["../x"] }, { label: "Edit", kept: [], more: 1 }]) {
      expect(checkArgs("write", { rootId: 0, changes: { "a.md": "x" }, blobs: {}, about }).ok, JSON.stringify(about)).toBe(false);
    }
    expect(checkArgs("open_recent", { path: "" }).ok).toBe(false);
    expect(checkArgs("initialize_project", { files: { "../x": "" } }).ok).toBe(false);
    expect(checkArgs("initialize_project", { files: { "gantry.yaml": 1 } }).ok).toBe(false);
    expect(checkArgs("initialize_project", { files: [] }).ok).toBe(false);
    for (const action of ["rm", "sweep --gate x", "Sweep", "", 1]) expect(checkArgs("cli_run", { rootId: 0, action }).ok, String(action)).toBe(false);
    expect(checkArgs("cli_run", { rootId: 0, action: "doctor", args: ["--dir", "/"] }).ok).toBe(false);
  });
});

describe("checkResult (Rust → page)", () => {
  it("passes each command's answer", () => {
    const good: [Command, unknown][] = [
      ["open_dialog", null],
      ["open_dialog", { rootId: 0, name: "reference-slice" }],
      ["open_recent", { rootId: 3, name: "x" }],
      ["initialize_project", null],
      ["initialize_project", { rootId: 4, name: "fresh" }],
      ["cli_run", null],
      ["cli_run", { command: "gantry doctor", code: 0, stdout: "ok\n", stderr: "", truncated: false, timedOut: false }],
      ["cli_run", { command: "gantry sweep", code: null, stdout: "", stderr: "", truncated: true, timedOut: true }],
      ["recents", [{ path: "/p/x", name: "x", openedAt: 1 }]],
      ["list", ["gantry.yaml", "docs/a.md"]],
      ["write", ["docs/a.md"]],
      ["read_text", "text"],
      ["read_text", null],
      ["read_head", "PNG"],
      ["stat", { mtime: 1.5, size: 3 }],
      ["stat", null],
      ["git_head", { commit: "0123456789abcdef0123456789abcdef01234567", dirty: false, dirtyChecked: false }],
      ["git_head", null],
    ];
    for (const [cmd, value] of good) expect(checkResult(cmd, value), `${cmd} ${JSON.stringify(value)}`).toEqual({ ok: true, value });
    const bytes = new Uint8Array([1, 2, 3]);
    expect(checkResult("read_blob", bytes)).toEqual({ ok: true, value: bytes });
    const fromBuffer = checkResult("read_blob", bytes.buffer);
    expect(fromBuffer.ok && [...fromBuffer.value]).toEqual([1, 2, 3]);
    expect(checkResult("refresh", null)).toEqual({ ok: true, value: null });
  });

  it("refuses an answer that is not what was asked for", () => {
    const bad: [Command, unknown][] = [
      ["open_dialog", { rootId: -1, name: "x" }],
      ["open_recent", null],
      ["initialize_project", { name: "fresh" }],
      ["cli_run", { command: "gantry doctor", code: 1.5, stdout: "", stderr: "", truncated: false, timedOut: false }],
      ["cli_run", { command: "gantry doctor", code: 0, stdout: "", stderr: "", truncated: false }],
      ["recents", [{ path: "", name: "x", openedAt: 1 }]],
      ["recents", {}],
      ["list", ["../escape"]],
      ["list", ["/abs"]],
      ["write", "done"],
      ["read_text", 4],
      ["read_blob", [1, 2, 3]],
      ["read_blob", null],
      ["stat", { mtime: "now", size: 1 }],
      ["stat", { mtime: 1, size: -1 }],
      ["git_head", { commit: "--exec=rm", dirty: false, dirtyChecked: false }],
      ["git_head", { commit: "abcd", dirty: false, dirtyChecked: false }],
      ["git_head", { commit: "0123456789abcdef0123456789abcdef01234567", dirty: false }],
      ["refresh", 1],
    ];
    for (const [cmd, value] of bad) expect(checkResult(cmd, value).ok, `${cmd} ${JSON.stringify(value)}`).toBe(false);
  });

  it("knows every command Rust registers", () => {
    expect([...COMMANDS].sort()).toEqual(
      ["clear_watch_folder", "cli_run", "get_watch_folder", "git_head", "initialize_project", "list", "open_dialog", "open_figma_node", "open_recent", "read_blob", "read_head", "read_text", "recents", "refresh", "set_badge", "set_watch_folder", "stat", "write"],
    );
    const all = [...COMMANDS, ...AGENT_COMMANDS, ...CLI_COMMANDS, ...MENU_COMMANDS, ...STUDIO_COMMANDS, ...GIT_ACCESS_COMMANDS, ...HISTORY_COMMANDS].sort();
    // build.rs lists the commands each needing a permission; capabilities/default.json grants them.
    const crate = new URL("../../../desktop/src-tauri/", import.meta.url);
    const build = readFileSync(new URL("build.rs", crate), "utf8");
    const listed = [...(build.match(/commands\(&\[([^\]]*)\]/)?.[1] ?? "").matchAll(/"(\w+)"/g)].map((m) => m[1]);
    expect(listed.sort()).toEqual(all);
    const caps = JSON.parse(readFileSync(new URL("capabilities/default.json", crate), "utf8")) as { permissions: string[] };
    const allowed = caps.permissions.filter((p) => p.startsWith("allow-")).map((p) => p.slice(6).replaceAll("-", "_"));
    expect(allowed.sort()).toEqual(all);
  });

  it("clears a capture watcher by root with no path or result", () => {
    expect(checkArgs("clear_watch_folder", { rootId: 0 }).ok).toBe(true);
    expect(checkArgs("clear_watch_folder", { rootId: 0, path: "/other" }).ok).toBe(false);
    expect(checkResult("clear_watch_folder", null).ok).toBe(true);
  });

  it("accepts only a root and validates the active watch folder's base name", () => {
    expect(checkArgs("get_watch_folder", { rootId: 0 }).ok).toBe(true);
    expect(checkArgs("get_watch_folder", { rootId: 0, path: "/home/x" }).ok).toBe(false);
    expect(checkResult("get_watch_folder", { name: "captures" }).ok).toBe(true);
    expect(checkResult("get_watch_folder", { name: "/home/x" }).ok).toBe(false);
  });

  it("takes set_watch_folder with a root alone, and its answer as a name or nothing", () => {
    expect(checkArgs("set_watch_folder", { rootId: 0 }).ok).toBe(true);
    expect(checkArgs("set_watch_folder", { rootId: 0, path: "/home/x" }).ok).toBe(false);
    expect(checkResult("set_watch_folder", null)).toEqual({ ok: true, value: null });
    expect(checkResult("set_watch_folder", { name: "captures" })).toEqual({ ok: true, value: { name: "captures" } });
    for (const bad of [{ name: "/Users/x/captures" }, { name: "" }, { name: "a", path: "/a" }, "captures"]) {
      expect(checkResult("set_watch_folder", bad).ok, JSON.stringify(bad)).toBe(false);
    }
  });
});

describe("checkRefusal and checkFilesChanged", () => {
  it("keeps a refusal's name and sentence, and describes anything else", () => {
    expect(checkRefusal({ name: "DeletionRefusedError", message: "m" })).toEqual({ name: "DeletionRefusedError", message: "m" });
    expect(checkRefusal("plain text")).toEqual({ name: "TauriError", message: "plain text" });
    expect(checkRefusal({ name: "not a name!", message: "m" }).name).toBe("TauriError");
    expect(checkRefusal(undefined).name).toBe("TauriError");
  });

  it("reads files-changed's root, and nothing else", () => {
    expect(checkFilesChanged({ rootId: 2 })).toEqual({ ok: true, value: { rootId: 2 } });
    for (const bad of [null, {}, { rootId: "2" }, { rootId: 1, path: "/x" }, [2]]) {
      expect(checkFilesChanged(bad).ok, JSON.stringify(bad)).toBe(false);
    }
  });
});

describe("the capture events", () => {
  const file = { name: "Tab Bar.png", base64: "iVBORw0K" };
  const folder = { name: "shots", reason: "is a folder" };

  it("takes base names alone", () => {
    for (const good of ["a.png", "Tab Bar.png", ".hidden", "(unnamed)"]) expect(isBaseName(good), good).toBe(true);
    for (const bad of ["", ".", "..", "a/b.png", "/etc/hosts", "C:\\x.png", "a\0b", "x".repeat(256), 3]) {
      expect(isBaseName(bad), JSON.stringify(bad)).toBe(false);
    }
  });

  it("reads capture-dropped's files and refusals, and refuses a path or bad bytes", () => {
    expect(checkCaptureDropped({ files: [file], refused: [folder] })).toEqual({ ok: true, value: { files: [file], refused: [folder] } });
    expect(checkCaptureDropped({ files: [], refused: [] }).ok).toBe(true);
    for (const bad of [
      null,
      { files: [file] },
      { files: [{ ...file, name: "/Users/x/a.png" }], refused: [] },
      { files: [{ ...file, base64: "not base64!" }], refused: [] },
      { files: [{ ...file, path: "/a" }], refused: [] },
      { files: [], refused: [{ name: "a/b", reason: "x" }] },
      { files: [], refused: [], extra: 1 },
    ]) {
      expect(checkCaptureDropped(bad).ok, JSON.stringify(bad)).toBe(false);
    }
  });

  it("reads capture-ready's root and its file, read or refused", () => {
    expect(checkCaptureReady({ rootId: 1, files: [file], refused: [] })).toEqual({ ok: true, value: { rootId: 1, files: [file], refused: [] } });
    expect(checkCaptureReady({ rootId: 1, files: [], refused: [folder] })).toEqual({ ok: true, value: { rootId: 1, files: [], refused: [folder] } });
    for (const bad of [
      { rootId: 1, ...file },
      { files: [file], refused: [] },
      { rootId: -1, files: [file], refused: [] },
      { rootId: 1, files: [{ ...file, name: "../x.png" }], refused: [] },
      { rootId: 1, files: [file], refused: [], path: "/x" },
    ]) {
      expect(checkCaptureReady(bad).ok, JSON.stringify(bad)).toBe(false);
    }
  });

  it("knows a dropped folder by the very reason Rust gives it", () => {
    const intake = readFileSync(new URL("../../../desktop/src-tauri/src/intake.rs", import.meta.url), "utf8");
    const rust = /pub const FOLDER_REASON: &str =\s*"([^"]+)";/.exec(intake)?.[1];
    expect(rust).toBe(FOLDER_REASON);
  });
});

it("accepts only a complete Figma node identity at the desktop boundary", () => {
  const command = "open_figma_node";
  expect(checkArgs(command, { id: "Key/01:002" }).ok).toBe(true);
  for (const id of ["https://figma.com/design/Key?node-id=1-2", "Key/1:2\n", "bad-key/1:2", "Key/1:2/3", "Key/1:2?x=3", "Key/", "Key/-1:2"]) {
    expect(checkArgs(command, { id }).ok).toBe(false);
  }
  expect(checkArgs(command, { id: "Key/1:2", url: "https://example.com" }).ok).toBe(false);
  expect(checkResult(command, null).ok).toBe(true);
  expect(checkResult(command, "arbitrary output").ok).toBe(false);
});
