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
  byteSize,
  captureInputs,
  captureOptions,
  defaultForm,
  formatSize,
  ingestChoices,
  problem,
  recordedText,
  refusalText,
} from "../../src/model/ingest.ts";
import type { Intake } from "../../src/model/ingest.ts";
import { examples, png, readTree, realCore, scopedByHand } from "./real-core.ts";

const b64 = (bytes: Uint8Array | string) => Buffer.from(bytes).toString("base64");
const HEAD = { commit: "0123456789abcdef0123456789abcdef01234567", dirty: false };
const FOLDER = { name: "shots", reason: "is a folder; Gantry records files, so drop the files in it instead" };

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

  it("offers gantry.yaml's platforms and appearances, and the passes, starting on the first", () => {
    const choices = ingestChoices(model);
    expect(choices).toEqual({ platforms: ["web", "ios"], appearances: ["light", "dark"], passes: [{ id: "037", title: "Editor on iPhone" }] });
    expect(defaultForm(choices)).toEqual({ platform: "web", appearance: "light", pass: "", device: "", app: "", note: "" });
    expect(defaultForm(ingestChoices(null)).platform).toBe("");
  });

  it("builds core.capture's inputs and options from the files and the form", () => {
    const files = [{ name: "Tab Bar.png", base64: b64("x") }];
    expect(captureInputs(files)).toEqual([{ name: "Tab Bar.png", data: b64("x") }]);
    const form = { platform: "ios", appearance: " dark ", pass: "037", device: " iPhone SE ", app: "edit", note: " Clears it. " };
    expect(captureOptions(form)).toEqual({ platform: "ios", appearance: "dark", pass: "037", device: "iPhone SE", app: "edit", label: "", note: "Clears it." });
  });

  it("will not save without a file, a platform or an appearance", () => {
    const form = defaultForm(ingestChoices(model));
    const one: Intake = { files: [{ name: "a.png", base64: b64("A") }], refused: [] };
    expect(problem(one, form)).toBeNull();
    expect(problem({ files: [], refused: [FOLDER] }, form)).toMatch(/^Nothing to record/);
    expect(problem(one, { ...form, platform: "" })).toMatch(/platform/);
    expect(problem(one, { ...form, appearance: " " })).toMatch(/appearance/);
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
    const form = { ...defaultForm(ingestChoices(await core.model(files))), platform: "ios", appearance: "dark" };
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
    expect(problem({ files: [], refused: [FOLDER] }, defaultForm({ platforms: ["ios"], appearances: ["dark"], passes: [] }))).toBe(
      "Nothing to record: no file was taken.",
    );
  });
});
