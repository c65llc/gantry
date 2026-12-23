// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The pass view's model: the frame grouping, the ruling picker's order, the
// pre-filled defect, and the new-pass op (equal to the one
// test/fixtures/pass-new-golden.json's Go test gives `gantry new pass`).

import { readFileSync } from "node:fs";

import type { Frame, Model, Pass, Ruling } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { newDefectOp } from "../../src/model/defects.ts";
import { changesPass, defectTitle, draftOfPass, editPassOp, disagreement, evidenceAddCommand, groupFrames, newPassOp, newRulingOp, rulingPicks } from "../../src/model/pass.ts";

const golden = JSON.parse(readFileSync(new URL("../fixtures/pass-new-golden.json", import.meta.url), "utf8")) as {
  date: string;
  op: { slug: string; title: string };
};

const frame = (id: string, platform: string, appearance: string, app = ""): Frame => ({ id, platform, appearance, app }) as Frame;
const ruling = (id: string, status = "ruled"): Ruling => ({ id, noun: `${id} noun`, status }) as Ruling;
const config = { platforms: ["web", "macos", "ios"], appearances: ["light", "dark"] };

describe("groupFrames", () => {
  it("groups by platform, appearance, then app, in the project's order, none-last", () => {
    const groups = groupFrames(
      [
        frame("a", "ios", "dark", "tasks"),
        frame("b", "ios", "light", "edit"),
        frame("c", "web", "light"),
        frame("d", "ios", "light", "edit"),
        frame("e", "ios", "light"),
        frame("f", "tvos", "light", "edit"),
        frame("g", "ios", "sepia", "edit"),
      ],
      config,
    );
    expect(groups.map((g) => g.platform)).toEqual(["web", "ios", "tvos"]);
    const ios = groups[1];
    expect(ios?.appearances.map((a) => a.appearance)).toEqual(["light", "dark", "sepia"]);
    expect(ios?.appearances[0]?.apps.map((g) => [g.app, g.frames.map((f) => f.id)])).toEqual([
      ["edit", ["b", "d"]],
      ["", ["e"]],
    ]);
  });

  it("keeps Figma design frames in their own explicit group beside captures", () => {
    const design = { ...frame("design", "", "dark"), source: "figma" as const };
    const groups = groupFrames([frame("capture", "ios", "dark"), design], config);
    expect(groups.map((g) => [g.platform, g.source])).toEqual([["ios", undefined], ["", "figma"]]);
    expect(groups[1]?.appearances[0]?.apps[0]?.frames).toEqual([design]);
  });

  it("is empty for no frames", () => {
    expect(groupFrames([], config)).toEqual([]);
  });
});

describe("rulingPicks", () => {
  const model = {
    rulings: [ruling("zeta"), ruling("beta"), ruling("old", "superseded"), ruling("alpha"), ruling("gone", "retired")],
  } as Model;
  it("lists the pass's rulings first, then the other active ones, each alphabetical", () => {
    const pass = { rulings: ["zeta", "old", "missing"] } as Pass;
    expect(rulingPicks(model, pass).map((p) => [p.ruling.id, p.ofPass])).toEqual([
      ["old", true],
      ["zeta", true],
      ["alpha", false],
      ["beta", false],
    ]);
  });
});

describe("disagreement", () => {
  it("pre-fills the frame, its platform and app, the ruling and the title stub", () => {
    const f = frame("f-1", "ios", "dark", "edit");
    const r = ruling("mobile-tab-bar");
    expect(disagreement(f, r)).toEqual({
      title: "mobile-tab-bar noun on ios (dark)",
      body: "",
      class: "",
      severity: "",
      rulings: ["mobile-tab-bar"],
      platforms: ["ios"],
      apps: ["edit"],
      frames: ["f-1"],
    });
    expect(newDefectOp(disagreement(f, r)).apps).toEqual(["edit"]);
  });

  it("prefills a Figma frame without inventing a platform", () => {
    const design = { ...frame("design", "", "dark"), source: "figma" as const };
    const draft = disagreement(design, ruling("x"));
    expect(draft.platforms).toEqual([]);
    expect(draft.frames).toEqual(["design"]);
    expect(draft.title).toBe("x noun in Figma design (dark)");
  });

  it("names no app when the frame has none, and no appearance in the title", () => {
    const d = disagreement(frame("f-2", "web", ""), ruling("x"));
    expect(d.apps).toEqual([]);
    expect(d.title).toBe("x noun on web");
    expect(defectTitle({ noun: "", id: "x" }, { platform: "web", appearance: "light" })).toBe("x on web (light)");
  });
});

describe("new pass", () => {
  it("builds the op the CLI's golden holds, dated", () => {
    expect(newPassOp(` ${golden.op.slug} `, ` ${golden.op.title} `, golden.date)).toEqual({ ...golden.op, op: "new-pass", date: golden.date });
  });
  it("names the command that adds evidence", () => {
    const config = { platforms: ["ios", "web"], appearances: ["light"] };
    expect(evidenceAddCommand({ id: "037", platforms: [], appearances: [] }, config)).toBe(
      "gantry evidence add --pass 037 --platform ios --appearance light screenshot.png",
    );
    expect(evidenceAddCommand({ id: "037", platforms: ["web"], appearances: ["dark"] }, config)).toBe(
      "gantry evidence add --pass 037 --platform web --appearance dark screenshot.png",
    );
  });
});

describe("newRulingOp", () => {
  it("is gantry new ruling's op: the ID trimmed, and a noun only when one is given", () => {
    expect(newRulingOp(" primary-button ", " Primary button ")).toEqual({ op: "new-ruling", id: "primary-button", noun: "Primary button" });
    expect(newRulingOp("tabs", "  ")).toEqual({ op: "new-ruling", id: "tabs" });
  });
});

describe("editPassOp", () => {
  const pass = {
    id: "001", title: "First", date: "2026-10-01", status: "open", body: "\nSeen.\n", apps: [], platforms: ["ios", "web"], appearances: [], rulings: [], defects: [],
  } as unknown as Pass;

  it("sends the whole pass, and its account only when that changed", () => {
    const draft = { ...draftOfPass(pass), status: "landed" };
    expect(editPassOp(pass, draft)).toEqual({
      op: "edit-pass", pass: "001", title: "First", date: "2026-10-01", status: "landed", apps: [], platforms: ["ios", "web"], appearances: [], rulings: [], defects: [],
    });
    expect(editPassOp(pass, { ...draft, status: "open", body: " New. " })).toMatchObject({ status: "open", body: "New." });
  });

  it("sees no change in the order of a list or space around the text", () => {
    const same = draftOfPass(pass);
    expect(changesPass(pass, { ...same, platforms: ["web", "ios"], title: "First " })).toBe(false);
    expect(changesPass(pass, { ...same, platforms: ["web"] })).toBe(true);
  });
});
