// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// cellState on examples/reference-slice read by the real core, and on
// variants of it built here: one case per state and the precedence rule.

import type { Files, GantryCore, Model } from "@c65llc/gantry-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

import { exampleFiles } from "../../src/example.ts";
import { applicablePlatforms, cellState, naPlatforms, overrideCount } from "../../src/model/cells.ts";
import { realCore } from "./real-core.ts";

const RULINGS = "docs/design/rulings/";
const DEFECT = "docs/design/defects/D-042.md";

let core: GantryCore;
beforeAll(() => {
  core = realCore();
});
afterAll(() => core.close());

function edited(changes: Record<string, (text: string) => string>): Files {
  const files: Files = { ...exampleFiles };
  for (const [path, change] of Object.entries(changes)) files[path] = change(files[path] ?? "");
  return files;
}

const model = (files: Files): Promise<Model> => core.model(files);

describe("cellState", () => {
  it("is ruled for an answered, asserted cell", async () => {
    const m = await model(exampleFiles);
    expect(cellState(m, "mobile-tab-bar", "ios")).toEqual({
      kind: "ruled",
      value: "App-drawn capsule of five destinations, with the accent circle for New to its right.",
    });
  });

  it("is na for an n/a cell", async () => {
    const m = await model(exampleFiles);
    expect(cellState(m, "mobile-tab-bar", "web")).toEqual({ kind: "na" });
  });

  it("is missing-assertion for a ruled cell with no assertion on that platform", async () => {
    const m = await model(
      edited({ [`${RULINGS}editability.md`]: (t) => t.replace(/ {2}- \{kind: ui-test, ref: EditabilityMacTests.*\n/, "") }),
    );
    expect(cellState(m, "editability", "macos")).toEqual({ kind: "missing-assertion" });
    expect(cellState(m, "editability", "ios").kind).toBe("ruled");
  });

  it("is test-not-found when no assertion on that platform names a test that exists", async () => {
    const file = `${RULINGS}editability.md`;
    const m = await model({ ...exampleFiles });
    const ref = m.rulings.find((r) => r.id === "editability")?.assertions.find((a) => a.platform === "ios")?.ref ?? "";
    const files = edited({ [file]: (t) => t.replaceAll(ref, "EditTests.testThatIsNotThere") });
    const wrong = await model(files);
    const { tests } = await core.lint(files);
    expect(cellState(wrong, "editability", "ios", tests)).toEqual({ kind: "test-not-found", refs: ["EditTests.testThatIsNotThere"] });
    // Before lint has listed the tests nothing is known to be missing, and a test that exists holds its cell.
    expect(cellState(wrong, "editability", "ios").kind).toBe("ruled");
    expect(cellState(m, "editability", "ios", tests).kind).toBe("ruled");
    // An amendment's test that exists holds the cell its ruling's own no longer does.
    const amended = wrong.rulings.map((r) => (r.id === "editability" ? { ...r, amendments: [{ assertions: [{ kind: "ui-test", platform: "ios", ref }] }] } : r)) as typeof wrong.rulings;
    expect(cellState({ ...wrong, rulings: amended }, "editability", "ios", tests).kind).toBe("ruled");
  });

  it("is missing-assertion for an empty cell of an active ruling, na of a superseded one", async () => {
    const blank = (t: string) => t.replace(/ {2}macos: ".*"\n/, '  macos: ""\n');
    const active = await model(edited({ [`${RULINGS}editability.md`]: blank }));
    expect(cellState(active, "editability", "macos")).toEqual({ kind: "missing-assertion" });
    const old = await model(
      edited({
        [`${RULINGS}editability.md`]: (t) => blank(t).replace("status: ruled", "status: superseded\nsupersededBy: naming-labels"),
      }),
    );
    expect(cellState(old, "editability", "macos")).toEqual({ kind: "na" });
  });

  it("does not ask a superseded ruling for assertions", async () => {
    const m = await model(
      edited({
        [`${RULINGS}editability.md`]: (t) =>
          t.replace("status: ruled", "status: superseded\nsupersededBy: naming-labels").replace(/assertions:\n( {2}- .*\n)+/, ""),
      }),
    );
    expect(cellState(m, "editability", "ios").kind).toBe("ruled");
  });

  it("is open-defect while a defect that names the ruling and platform is open", async () => {
    const m = await model(edited({ [DEFECT]: (t) => t.replace("status: closed", "status: open") }));
    expect(cellState(m, "mobile-tab-bar", "ios")).toEqual({ kind: "open-defect", defects: ["D-042"] });
    // The defect names ios only.
    expect(cellState(m, "mobile-tab-bar", "macos")).toEqual({ kind: "na" });
  });

  it("lets an open defect win over n/a and over a missing assertion, and counts a defect with no platforms for all", async () => {
    const m = await model(
      edited({
        [DEFECT]: (t) => t.replace("status: closed", "status: open").replace("platforms: [ios]", "platforms: []"),
        [`${RULINGS}mobile-tab-bar.md`]: (t) => t.replace(/assertions:\n( {2}- .*\n)+/, ""),
      }),
    );
    expect(cellState(m, "mobile-tab-bar", "ios")).toEqual({ kind: "open-defect", defects: ["D-042"] });
    expect(cellState(m, "mobile-tab-bar", "web")).toEqual({ kind: "open-defect", defects: ["D-042"] });
  });

  it("does not count a wontfix defect as open", async () => {
    const m = await model(
      edited({ [DEFECT]: (t) => t.replace("status: closed", "status: wontfix\nwontfixReason: by design") }),
    );
    expect(cellState(m, "mobile-tab-bar", "ios").kind).toBe("ruled");
  });

  it("is na for a ruling the model does not hold", async () => {
    const m = await model(exampleFiles);
    expect(cellState(m, "no-such-ruling", "ios")).toEqual({ kind: "na" });
    expect(overrideCount(m, "no-such-ruling", "ios")).toBe(0);
  });

  it("reflects the default only: an n/a default with a ruled app override is na, and the override is counted", async () => {
    const m = await model(
      edited({
        [`${RULINGS}editability.md`]: (t) =>
          t.replace(/ {2}web: ".*"\n/, '  web: {default: "n/a: not on the web", apps: {tasks: "Tap it.", wiki: "Click it."}}\n'),
      }),
    );
    expect(cellState(m, "editability", "web")).toEqual({ kind: "na" });
    expect(overrideCount(m, "editability", "web")).toBe(2);
    expect(overrideCount(m, "editability", "ios")).toBe(0);
  });

  it("reflects the default only: an empty default with app overrides is missing-assertion on an active ruling", async () => {
    const m = await model(
      edited({
        [`${RULINGS}editability.md`]: (t) => t.replace(/ {2}web: ".*"\n/, '  web: {default: "", apps: {tasks: "Tap it."}}\n'),
      }),
    );
    expect(cellState(m, "editability", "web")).toEqual({ kind: "missing-assertion" });
    expect(overrideCount(m, "editability", "web")).toBe(1);
  });
});

describe("applicablePlatforms", () => {
  const overriddenWeb = edited({
    [`${RULINGS}editability.md`]: (t) =>
      t.replace(/ {2}web: ".*"\n/, '  web: {default: "n/a: not on the web", apps: {tasks: "Tap it."}}\n'),
  });
  const naWeb = edited({
    [`${RULINGS}editability.md`]: (t) => t.replace(/ {2}web: ".*"\n/, '  web: "n/a: not on the web"\n'),
  });

  it("keeps a platform whose only rule there is an app override on an n/a default", async () => {
    const m = await model(overriddenWeb);
    const ruling = m.rulings.find((r) => r.id === "editability");
    if (!ruling) throw new Error("example has no editability ruling");
    expect(applicablePlatforms(m, [ruling])).toContain("web");
    expect(naPlatforms(m, ruling)).not.toContain("web");
  });

  it("hides a platform every ruling leaves n/a with no override", async () => {
    const m = await model(naWeb);
    const ruling = m.rulings.find((r) => r.id === "editability");
    if (!ruling) throw new Error("example has no editability ruling");
    expect(applicablePlatforms(m, [ruling])).not.toContain("web");
    expect(naPlatforms(m, ruling)).toContain("web");
  });
});
