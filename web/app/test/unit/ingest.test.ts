// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The Ingest prompt's model: what it holds of the files the desktop app
// brought in, the core.capture call it builds, and, through the real core,
// the cases Review Focus 3 names: a dropped file that is not an image is
// recorded as a .bin blob, as `gantry evidence add` records it, and a
// dropped folder is refused, with Rust's reason, and never sent to core.

import { join } from "node:path";

import type { GantryCore, Model } from "@c65llc/gantry-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

import {
  addIntake,
  batches,
  dropWithoutProject,
  FOLDER_REASON,
  TOO_MUCH_WAITING,
  byteSize,
  captureInputs,
  captureOptions,
  defaultForm,
  describe as describeFiles,
  fileKey,
  formatSize,
  ingestChoices,
  problem,
  recordBatches,
  recordedText,
  refusalText,
} from "../../src/model/ingest.ts";
import type { FileDetails, Intake } from "../../src/model/ingest.ts";
import { examples, png, readTree, realCore, scopedByHand } from "./real-core.ts";

const b64 = (bytes: Uint8Array | string) => Buffer.from(bytes).toString("base64");
const HEAD = { commit: "0123456789abcdef0123456789abcdef01234567", dirty: false };
const FOLDER = { name: "shots", reason: FOLDER_REASON };

describe("recording files in batches", () => {
  const described = ["light", "dark", "dark"].map((appearance, i) => ({ file: { name: `${i}.png`, base64: b64(String(i)) }, platform: "ios", appearance }));
  /** record runs the batches, calling onRecorded after each, and gives how it ended and the names it recorded. */
  const run = async (state: { project: string; held: boolean }, onRecorded: () => void) => {
    const names: string[][] = [];
    const project = state.project;
    const end = await recordBatches(described, {
      isSameProject: () => state.project === project,
      isHeld: () => state.held,
      record: (batch) => {
        names.push(batch.map((f) => f.file.name));
        onRecorded();
        return Promise.resolve("saved");
      },
    });
    return { end, names };
  };

  it("records every batch while the project and the prompt stay open", async () => {
    expect(await run({ project: "a", held: true }, () => {})).toEqual({ end: "saved", names: [["0.png"], ["1.png", "2.png"]] });
  });

  it("records nothing more once another project is open", async () => {
    const state = { project: "a", held: true };
    expect(await run(state, () => { state.project = "b"; })).toEqual({ end: "discarded", names: [["0.png"]] });
  });

  it("records nothing more once the files are cancelled", async () => {
    const state = { project: "a", held: true };
    expect(await run(state, () => { state.held = false; })).toEqual({ end: "cancelled", names: [["0.png"]] });
  });

  it("stops at a batch that was not saved", async () => {
    let calls = 0;
    const end = await recordBatches(described, { isSameProject: () => true, isHeld: () => true, record: () => { calls++; return Promise.resolve("reloaded"); } });
    expect([end, calls]).toEqual(["reloaded", 1]);
  });
});

describe("the intake", () => {
  it("adds what comes in after what it holds, each file once", () => {
    const a = { name: "a.png", base64: b64("A") };
    const b = { name: "b.png", base64: b64("B") };
    let held = addIntake(null, { files: [a], refused: [] });
    held = addIntake(held, { files: [a, b], refused: [FOLDER] });
    expect(held).toEqual({ files: [a, b], refused: [FOLDER] });
    // The same name with other bytes is another capture.
    const a2 = { name: "a.png", base64: b64("A2") };
    expect(addIntake(held, { files: [a2], refused: [] })?.files).toEqual([a, b, a2]);
    expect(addIntake(null, { files: [], refused: [] })).toBeNull();
  });

  it("holds at most so many bytes, and says why a file past them is not taken", () => {
    const four = { name: "a.png", base64: b64("AAAA") };
    const three = { name: "b.png", base64: b64("BBB") };
    const two = { name: "c.png", base64: b64("CC") };
    const held = addIntake(addIntake(null, { files: [four], refused: [] }, 9), { files: [three, two], refused: [] }, 9);
    expect(held?.files).toEqual([four, three, two]);
    const over = addIntake(held, { files: [{ name: "d.png", base64: b64("D") }], refused: [] }, 9);
    expect(over?.files).toHaveLength(3);
    expect(over?.refused).toEqual([{ name: "d.png", reason: TOO_MUCH_WAITING }]);
    expect(refusalText({ name: "d.png", reason: TOO_MUCH_WAITING })).toMatch(/^d\.png was not taken: too much is waiting/);
  });

  it("tells a drop with no project open to open one, and a dropped folder how to open it", () => {
    expect(dropWithoutProject({ files: [{ name: "a.png", base64: b64("A") }], refused: [] })).toBe("Open a project, then drop captures.");
    expect(dropWithoutProject({ files: [], refused: [FOLDER] })).toBe(
      "shots is a folder: to open one as a project, choose Open Folder… and pick it. To record captures, open a project, then drop them.",
    );
    expect(dropWithoutProject({ files: [], refused: [FOLDER, { ...FOLDER, name: "app" }] })).toMatch(/^shots, app are folders/);
    expect(dropWithoutProject({ files: [], refused: [{ name: "x", reason: "is over 64 MiB" }] })).toBe("Open a project, then drop captures.");
  });

  it("sizes base64 by the bytes it holds", () => {
    for (const raw of ["", "f", "fo", "foo", "foob"]) expect(byteSize(b64(raw))).toBe(raw.length);
    expect(formatSize(1)).toBe("1 byte");
    expect(formatSize(512)).toBe("512 bytes");
    expect(formatSize(1536)).toBe("1.5 KB");
    expect(formatSize(5 * 1024 * 1024)).toBe("5.0 MB");
  });

  it("says why a refused file was not taken", () => {
    expect(refusalText(FOLDER)).toBe("shots is a folder; Gantry records files, so drop the files in it instead.");
  });
});

describe("the capture call", () => {
  const model = {
    config: { platforms: ["web", "ios"], appearances: ["light", "dark"] },
    passes: [{ id: "037", title: "Editor on iPhone" }],
  } as unknown as Model;

  it("offers gantry.yaml's platforms and appearances, and the passes, requiring explicit capture metadata", () => {
    const choices = ingestChoices(model);
    expect(choices).toEqual({ platforms: ["web", "ios"], appearances: ["light", "dark"], passes: [{ id: "037", title: "Editor on iPhone" }], openPass: expect.any(String) });
    expect(defaultForm("")).toEqual({ platform: "", appearance: "", pass: "", device: "", app: "", note: "" });
    expect(defaultForm("037").pass).toBe("037");
  });

  it("builds core.capture's inputs and options from the files and the form", () => {
    const files = [{ name: "Tab Bar.png", base64: b64("x") }];
    expect(captureInputs(files)).toEqual([{ name: "Tab Bar.png", data: b64("x") }]);
    const form = { platform: "ios", appearance: " dark ", pass: "037", device: " iPhone SE ", app: "edit", note: " Clears it. " };
    expect(captureOptions(form)).toEqual({ platform: "ios", appearance: "dark", pass: "037", device: "iPhone SE", app: "edit", label: "", note: "Clears it." });
  });

  it("will not save without a file, a platform or an appearance", () => {
    const form = { ...defaultForm(""), platform: "ios", appearance: "light" };
    const one: Intake = { files: [{ name: "a.png", base64: b64("A") }], refused: [] };
    const none = { platforms: [], appearances: [] };
    const said = (f: typeof form) => problem(describeFiles(one.files, f, new Map(), none));
    expect(said(form)).toBeNull();
    expect(problem([])).toMatch(/^Nothing to record/);
    expect(said({ ...form, platform: "" })).toMatch(/platform/);
    expect(said({ ...form, appearance: " " })).toMatch(/appearance/);
  });

  it("takes what a file is of from what was picked for it, then its name, then the form, and records one batch of each", () => {
    const choices = { platforms: ["web", "ios"], appearances: ["light", "dark"] };
    const files = ["Board light.png", "Board dark.png", "iOS-home.png", "light-to-dark.png"].map((name) => ({ name, base64: b64(name) }));
    const [first] = files;
    if (!first) throw new Error("no file");
    const form = { ...defaultForm(""), platform: "web", appearance: "dark" };
    const of = (picked: ReadonlyMap<string, FileDetails>) => describeFiles(files, form, picked, choices, { ios: "iOS" }).map((f) => `${f.platform} ${f.appearance}`);
    expect(of(new Map())).toEqual(["web light", "web dark", "ios dark", "web dark"]);
    expect(of(new Map([[fileKey(first), { appearance: "dark" }]]))[0]).toBe("web dark");
    // Two files of one name may be as long as each other: what is picked for one is not of the other.
    const twins = ["AAAA", "BBBB"].map((base64) => ({ name: "home.png", base64 }));
    const picked = new Map([["AAAA", "light"], ["BBBB", "dark"]].map(([base64, appearance]) => [fileKey({ name: "home.png", base64: base64 ?? "" }), { appearance: appearance ?? "" }]));
    expect(describeFiles(twins, form, picked, choices).map((f) => f.appearance)).toEqual(["light", "dark"]);
    const groups = batches(describeFiles(files, form, new Map(), choices));
    expect(groups.map((g) => g.map((f) => f.file.name))).toEqual([["Board light.png"], ["Board dark.png", "light-to-dark.png"], ["iOS-home.png"]]);
  });
});

describe("through the real core (Review Focus 3)", () => {
  let core: GantryCore;
  beforeAll(() => {
    core = realCore();
  });
  afterAll(() => {
    core.close();
  });

  it("records a dropped file that is not an image as a .bin blob, and never sends a refused folder", async () => {
    const files = await scopedByHand(core, readTree(join(examples, "reference-slice")));
    const dropped = { files: [{ name: "shot.png", base64: b64(png(64)) }, { name: "notes.txt", base64: b64("plain words\n") }], refused: [FOLDER] };
    const intake = addIntake(null, dropped) as Intake;
    const form = { ...defaultForm(""), platform: "ios", appearance: "dark" };
    const inputs = captureInputs(intake.files);
    // The folder is listed as refused, and is not among what core is sent.
    expect(inputs.map((i) => i.name)).toEqual(["shot.png", "notes.txt"]);
    const res = await core.capture(files, inputs, captureOptions(form), HEAD);
    const blobs = Object.keys(res.blobs).sort();
    expect(blobs).toHaveLength(2);
    expect(blobs.filter((p) => p.endsWith(".png"))).toHaveLength(1);
    const bin = blobs.find((p) => p.endsWith(".bin"));
    expect(bin, blobs.join(", ")).toBeDefined();
    expect(res.blobs[bin as string]).toBe(b64("plain words\n"));
    expect(res.frames.map((f) => f.id)).toEqual(["ios-dark-shot", "ios-dark-notes"]);
    const notes = res.frames[1];
    expect(notes?.mime).not.toMatch(/^image\//);
    expect([notes?.width, notes?.height]).toEqual([0, 0]);
    expect(recordedText(res)).toBe("Recorded 2 frames: ios-dark-shot, ios-dark-notes.");
  });

  it("refuses a capture with only a refused folder before core is asked", () => {
    expect(problem([])).toBe("Nothing to record: no file was taken.");
  });
});
