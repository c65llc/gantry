// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The desktop badge's model: the open defects of the most severe level (the
// first severity gantry.yaml lists, `blocking` in both profiles), and what
// the page tells the desktop app about them.

import type { Defect, Model } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { MENU_CLOSE, onMenuClose, onMenuCommand, onMenuOpen, setBadge } from "../../src/host/tauri.ts";
import type { Bridge } from "../../src/host/tauri.ts";
import { checkArgs, checkMenuCommand, checkMenuOpen, checkResult, MENU_COMMAND, MENU_OPEN } from "../../src/host/tauri-messages.ts";
import { badgeFor, blockingCount, noBadge, TOOLTIP_MAX } from "../../src/model/badge.ts";

function defect(id: string, severity: string, status: string): Defect {
  return {
    id,
    title: id,
    platforms: [],
    apps: [],
    rulings: [],
    severity,
    class: "visual",
    status,
    legacyDuplicateOf: "",
    wontfixReason: "",
    frames: [],
    issue: "",
    owes: [],
    body: "",
    file: `defects/${id}.md`,
  };
}

function model(severities: string[], defects: Defect[]): Model {
  return { config: { severities }, defects } as unknown as Model;
}

const SEVERITIES = ["blocking", "major", "minor"];

describe("blockingCount", () => {
  it("counts the defects of the first severity listed that are not closed or wontfix (fixed still counts)", () => {
    const m = model(SEVERITIES, [defect("D-1", "blocking", "open"), defect("D-2", "blocking", "fixed"), defect("D-3", "major", "open"), defect("D-4", "blocking", "open")]);
    expect(blockingCount(m)).toBe(3);
  });

  it("leaves out closed and wontfix defects", () => {
    const m = model(SEVERITIES, [defect("D-1", "blocking", "closed"), defect("D-2", "blocking", "wontfix"), defect("D-3", "blocking", "open")]);
    expect(blockingCount(m)).toBe(1);
  });

  it("takes the first severity as the most severe, whatever it is called", () => {
    const m = model(["critical", "blocking"], [defect("D-1", "blocking", "open"), defect("D-2", "critical", "open")]);
    expect(blockingCount(m)).toBe(1);
  });

  it("is 0 for a project that lists no severities, or no defects", () => {
    expect(blockingCount(model([], [defect("D-1", "blocking", "open")]))).toBe(0);
    expect(blockingCount(model(SEVERITIES, []))).toBe(0);
  });
});

describe("badgeFor", () => {
  it("says how many, in the severity's own name", () => {
    const m = model(SEVERITIES, [defect("D-1", "blocking", "open"), defect("D-2", "blocking", "open")]);
    expect(badgeFor(m)).toEqual({ count: 2, tooltip: "Gantry: 2 open blocking defects" });
    expect(badgeFor(model(SEVERITIES, [defect("D-1", "blocking", "open")]))).toEqual({ count: 1, tooltip: "Gantry: 1 open blocking defect" });
  });

  it("clears the badge at 0", () => {
    expect(badgeFor(model(SEVERITIES, []))).toEqual({ count: 0, tooltip: "Gantry: no open blocking defects" });
  });
});

describe("noBadge", () => {
  it("clears the badge and gives the reason as the tooltip", () => {
    expect(noBadge("No project is open")).toEqual({ count: 0, tooltip: "Gantry: No project is open" });
  });

  it("keeps a long reason to the tooltip's cap, on one line", () => {
    const b = noBadge(`it failed\n${"x".repeat(500)}`);
    expect(b.count).toBe(0);
    expect(b.tooltip.length).toBeLessThanOrEqual(TOOLTIP_MAX);
    expect([...b.tooltip].some((c) => c.charCodeAt(0) < 0x20 || c.charCodeAt(0) === 0x7f)).toBe(false);
  });
});

describe("set_badge", () => {
  it("takes a count and a tooltip of at most the cap, and nothing else", () => {
    expect(checkArgs("set_badge", { count: 0, tooltip: "" }).ok).toBe(true);
    expect(checkArgs("set_badge", { count: 3, tooltip: "x".repeat(TOOLTIP_MAX) }).ok).toBe(true);
    const bad: unknown[] = [
      { count: -1, tooltip: "" },
      { count: 1.5, tooltip: "" },
      { count: "3", tooltip: "" },
      { count: 2 ** 32, tooltip: "" },
      { count: 1, tooltip: "x".repeat(TOOLTIP_MAX + 1) },
      { count: 1, tooltip: 7 },
      { count: 1 },
      { count: 1, tooltip: "", rootId: 0 },
    ];
    for (const args of bad) expect(checkArgs("set_badge", args).ok, JSON.stringify(args)).toBe(false);
  });

  it("answers nothing", () => {
    expect(checkResult("set_badge", null).ok).toBe(true);
    expect(checkResult("set_badge", "done").ok).toBe(false);
  });

  it("is sent to Rust as the count and the tooltip", async () => {
    const calls: [string, Record<string, unknown> | undefined][] = [];
    const bridge: Bridge = {
      invoke: (cmd, args) => {
        calls.push([cmd, args]);
        return Promise.resolve(null);
      },
      listen: () => Promise.resolve(() => undefined),
    };
    await setBadge(bridge, 2, "Gantry: 2 open blocking defects");
    expect(calls).toEqual([["set_badge", { count: 2, tooltip: "Gantry: 2 open blocking defects" }]]);
  });
});

/** A bridge whose listen expects event and keeps the handler, to send events through. */
function listening(event: string): { bridge: Bridge; send: (payload: unknown) => void } {
  let handler: (e: { payload: unknown }) => void = () => undefined;
  return {
    bridge: {
      invoke: () => Promise.resolve(null),
      listen: (got, h) => {
        expect(got).toBe(event);
        handler = h;
        return Promise.resolve(() => undefined);
      },
    },
    send: (payload) => handler({ payload }),
  };
}

describe("menu-open", () => {
  it("is Open Folder…, or a path Rust listed, and nothing else", () => {
    expect(checkMenuOpen({ kind: "folder" })).toEqual({ ok: true, value: { kind: "folder" } });
    expect(checkMenuOpen({ kind: "recent", path: "/some/checkout" })).toEqual({ ok: true, value: { kind: "recent", path: "/some/checkout" } });
    for (const bad of [null, {}, { path: "/a" }, { kind: "recent", path: "" }, { kind: "recent", path: 3 }, { kind: "folder", path: "/a" }, { kind: "other" }, "/a"])
      expect(checkMenuOpen(bad).ok, JSON.stringify(bad)).toBe(false);
  });

  it("opens the folder dialog or the recent checkout chosen, and warns of a payload it cannot read", async () => {
    const { bridge, send } = listening(MENU_OPEN);
    const opened: string[] = [];
    const warned: string[] = [];
    await onMenuOpen(bridge, { folder: () => opened.push("folder"), recent: (p) => opened.push(p) }, (m) => warned.push(m));
    send({ kind: "recent", path: "/some/checkout" });
    send({ kind: "folder" });
    send({ path: 5 });
    expect(opened).toEqual(["/some/checkout", "folder"]);
    expect(warned).toHaveLength(1);
  });
});

describe("menu-command", () => {
  it("calls handle with each command's id, and warns of a payload it cannot read", async () => {
    expect(checkMenuCommand({ id: "format" })).toEqual({ ok: true, value: { id: "format" } });
    for (const bad of [null, {}, { id: "" }, { id: 1 }, { id: "a", more: 1 }]) expect(checkMenuCommand(bad).ok, JSON.stringify(bad)).toBe(false);
    const { bridge, send } = listening(MENU_COMMAND);
    const ran: string[] = [];
    const warned: string[] = [];
    await onMenuCommand(bridge, (id) => ran.push(id), (m) => warned.push(m));
    send({ id: "new-ruling" });
    send({ id: 3 });
    expect(ran).toEqual(["new-ruling"]);
    expect(warned).toHaveLength(1);
  });
});

describe("menu-close", () => {
  it("File → Close Project (menu-close) closes the project, as the project menu's Close Project does", async () => {
    let send: (e: { payload: unknown }) => void = () => undefined;
    const calls: string[] = [];
    const bridge: Bridge = {
      invoke: (cmd) => {
        calls.push(cmd);
        return Promise.resolve(null);
      },
      listen: (event, handler) => {
        expect(event).toBe(MENU_CLOSE);
        send = handler;
        return Promise.resolve(() => undefined);
      },
    };
    let closed = 0;
    await onMenuClose(bridge, () => (closed += 1));
    expect(MENU_CLOSE).toBe("menu-close");
    send({ payload: null });
    expect(closed).toBe(1);
    expect(calls).toEqual([]);
  });
});
