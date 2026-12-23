// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Frame, Model } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { compareWith, counterpart, formOf, groupByScreen, matchFrames, pixelDiffBlocked, resolveCompare, screenOf, stemOf } from "../../src/model/compare.ts";

const frame = (id: string, pass: string, over: Partial<Frame> = {}): Frame =>
  ({ id, pass, platform: "ios", appearance: "light", app: "edit", state: "pulled", ...over }) as Frame;

const model = {
  passes: [{ id: "001" }, { id: "002" }],
  frames: [
    frame("001-ios-light-home", "001"),
    frame("002-ios-light-home", "002"),
    frame("002-ios-light-home-2", "002", { id: "002-ios-light-home-2" }),
    frame("001-ios-dark-home", "001", { appearance: "dark" }),
    frame("001-web-light-home", "001", { platform: "web" }),
    frame("loose", ""),
  ],
} as unknown as Model;

describe("stemOf", () => {
  it("removes the pass prefix, and only that", () => {
    expect(stemOf({ id: "001-ios-light-home", pass: "001" })).toBe("ios-light-home");
    expect(stemOf({ id: "ios-light-home", pass: "001" })).toBe("ios-light-home");
    expect(stemOf({ id: "001-", pass: "001" })).toBe("001-");
    expect(stemOf({ id: "loose", pass: "" })).toBe("loose");
  });

  it("cuts the pass as Go's defaultLabel writes it: lower-cased, runs of other characters one dash", () => {
    // internal/capture TestDefaultLabel pins the same label from the Go side.
    expect(stemOf({ id: "q4-beta-ios-light-home", pass: "Q4_beta" })).toBe("ios-light-home");
    expect(stemOf({ id: "q4-beta-ios-light-home", pass: "Q4 -- beta" })).toBe("ios-light-home");
  });
});

describe("counterpart", () => {
  it("matches on platform, appearance, app and stem", () => {
    const f = model.frames[0] as Frame;
    expect(counterpart(model, f, "002")?.frame.id).toBe("002-ios-light-home");
    expect(counterpart(model, model.frames[3] as Frame, "002")).toBeNull();
    expect(counterpart(model, model.frames[4] as Frame, "002")).toBeNull();
  });
  it("matches prior Figma evidence only when its source node also agrees", () => {
    const figma = { source: "figma" as const, figma: { file: "DesignKey", node: "1:2", version: "123" }, platform: "", app: "" };
    const design = frame("001-home", "001", figma);
    const other = { ...model, frames: [design,
      frame("002-home", "002", { platform: "", app: "" }),
      frame("home", "002", { ...figma, figma: { ...figma.figma, node: "1:3" } }),
    ] } as unknown as Model;
    expect(counterpart(other, design, "002")).toBeNull();
    const same = frame("002-home-design", "002", { ...figma, figma: { ...figma.figma, version: "next" } });
    const matched = { ...other, frames: [design, { ...same, id: "002-home" }] } as unknown as Model;
    expect(counterpart(matched, design, "002")?.frame.figma?.version).toBe("next");
  });
  it("does not match another app", () => {
    const other = { ...model, frames: [frame("001-x", "001"), frame("002-x", "002", { app: "tasks" })] } as unknown as Model;
    expect(counterpart(other, other.frames[0] as Frame, "002")).toBeNull();
  });
  it("rules on two matches: the smallest ID, with the other counted", () => {
    // A frame whose ID carries no pass prefix has the same stem as the prefixed one.
    const dup = { ...model, frames: [frame("001-s", "001"), frame("s", "002"), frame("002-s", "002")] } as unknown as Model;
    const pick = counterpart(dup, dup.frames[0] as Frame, "002");
    expect([pick?.frame.id, pick?.others]).toEqual(["002-s", 1]);
    const r = resolveCompare(dup, { label: "s", passes: "001,002" });
    expect(r.b?.id).toBe("002-s");
    expect(r.notes).toEqual(["2 frames in pass 002 match; showing 002-s, the smallest ID."]);
  });
});

describe("compareWith", () => {
  it("is the earlier pass as a, this frame as b", () => {
    expect(compareWith(model, model.frames[1] as Frame, "001")).toEqual({ a: "001-ios-light-home", b: "002-ios-light-home" });
    expect(compareWith(model, model.frames[3] as Frame, "002")).toBeNull();
  });
});

describe("resolveCompare", () => {
  it("resolves a and b", () => {
    const r = resolveCompare(model, { a: "001-ios-light-home", b: "loose" });
    expect([r.a?.id, r.b?.id, r.error]).toEqual(["001-ios-light-home", "loose", null]);
  });
  it("names the parameter for an unknown frame, hostile text kept as text", () => {
    const r = resolveCompare(model, { a: "<script>alert(1)</script>" });
    expect(r.error).toContain("The a parameter names the frame");
    expect(r.error).toContain("<script>");
    expect(resolveCompare(model, { b: "nope" }).error).toContain("The b parameter");
  });
  it("resolves a label across two passes, and rules on a duplicate", () => {
    const r = resolveCompare(model, { label: "ios-light-home", passes: "001,002" });
    expect([r.a?.id, r.b?.id, r.error]).toEqual(["001-ios-light-home", "002-ios-light-home", null]);
  });
  it("names the parameter for a bad label or passes", () => {
    expect(resolveCompare(model, { label: "x" }).error).toContain("passes parameter is missing");
    expect(resolveCompare(model, { passes: "001,002" }).error).toContain("label parameter is missing");
    expect(resolveCompare(model, { label: "x", passes: "001" }).error).toContain("passes parameter");
    expect(resolveCompare(model, { label: "x", passes: "001,999" }).error).toContain('pass "999"');
    expect(resolveCompare(model, { label: "nope", passes: "001,002" }).error).toContain('label "nope"');
    expect(resolveCompare(model, { label: "ios-dark-home", passes: "001,002" }).error).toContain("has no frame matching");
  });
  it("is empty with no query", () => {
    expect(resolveCompare(model, undefined)).toEqual({ a: null, b: null, notes: [], error: null });
  });
});

describe("picking frames by what they show", () => {
  it("groups one screen's captures, the asked-for screen first", () => {
    expect(screenOf(frame("001-ios-light-home", "001"))).toBe("home");
    expect(screenOf(frame("loose", ""))).toBe("loose");
    expect(["001-ios-light-home-phone", "001-ios-light-home-web-narrow", "001-ios-light-home-light"].map((id) => screenOf(frame(id, "001")))).toEqual(["home", "home", "home"]);
    expect(["001-ios-light-home-web-narrow", "001-ios-light-home", "001-ios-light-phone"].map((id) => formOf(frame(id, "001")))).toEqual(["narrow", "", ""]);
    const groups = groupByScreen(model.frames, "loose").map((g) => [g.screen, g.frames.length]);
    expect(groups).toEqual([["loose", 1], ["home", 4], ["home-2", 1]]);
    expect(groupByScreen(model.frames)[0]?.screen).toBe("home");
  });

  it("finds frames by every word of a search", () => {
    expect(matchFrames(model.frames, "HOME dark").map((f) => f.id)).toEqual(["001-ios-dark-home"]);
    expect(matchFrames(model.frames, " ")).toHaveLength(model.frames.length);
  });

  it("says why two frames have no pixel diff", () => {
    const [light] = model.frames as [Frame];
    const none = { a: null, b: null };
    expect(pixelDiffBlocked(light, { ...light, platform: "web" }, none)).toContain("ios and web");
    expect(pixelDiffBlocked(light, { ...light, appearance: "" }, none)).toContain("light and none");
    expect(pixelDiffBlocked(light, light, { a: "1 × 1 px", b: "2 × 1 px" })).toContain("1 × 1 px and 2 × 1 px");
    expect(pixelDiffBlocked(light, light, none)).toBeNull();
  });
});
