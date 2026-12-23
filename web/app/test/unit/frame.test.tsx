// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Frame on what core's schema already refuses, should a model ever carry
// it: a sha256 that is not a hash is a placeholder, and no file is read.
// And an image type the browser is not given here is the metadata
// placeholder, not an <img>.

import type { Frame as FrameRecord, Model } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterEach, describe, expect, it, vi } from "vitest";

import { Frame } from "../../src/components/Frame.tsx";
import { app } from "../../src/store.ts";

afterEach(() => {
  render(null, document.body);
  vi.restoreAllMocks();
});

const model = { config: { content: "docs/design", defectPrefix: "D-" }, rulings: [], defects: [], passes: [], primers: [], frames: [] } as unknown as Model;

const frame = (over: Partial<FrameRecord>): FrameRecord =>
  ({
    id: "f1", sha256: "a".repeat(64), mime: "image/png", platform: "ios", appearance: "light", device: "", app: "",
    pass: "037", note: "", bytes: 10, width: 0, height: 0, state: "pulled", ...over,
  }) as FrameRecord;

describe("Frame", () => {
  it("identifies design evidence by source and appearance instead of an empty platform", () => {
    render(h(Frame, { frame: frame({ source: "figma", platform: "", appearance: "dark", state: "missing", figma: { file: "DesignKey", node: "1:2", version: "123", scale: 2 } }), model }), document.body);
    expect(document.querySelector(".frame__where")?.textContent).toBe("Figma design / dark");
  });

  it("shows a sha256 that is not a hash as a placeholder and reads nothing", () => {
    const read = vi.spyOn(app, "blobURL");
    render(h(Frame, { frame: frame({ sha256: "../../../../gantry.yaml" }), model }), document.body);
    expect(document.body.textContent).toContain("is not a SHA-256 hash");
    expect(document.querySelector("img")).toBeNull();
    expect(read).not.toHaveBeenCalled();
  });

  it("shows an image type outside png, jpeg, gif and webp as a placeholder naming it", () => {
    const read = vi.spyOn(app, "blobURL");
    render(h(Frame, { frame: frame({ mime: "image/svg+xml" }), model }), document.body);
    expect(document.body.textContent).toContain("not an image type the browser shows here");
    expect(document.body.textContent).toContain("image/svg+xml");
    expect(document.querySelector("img")).toBeNull();
    expect(read).not.toHaveBeenCalled();
  });

  it("plays a WebM clip as a video, inert as a thumbnail and with controls full size", async () => {
    vi.spyOn(app, "blobURL").mockResolvedValue("blob:clip");
    render(h(Frame, { frame: frame({ kind: "clip", mime: "video/webm" }), model }), document.body);
    await vi.waitFor(() => expect(document.querySelector("video")?.getAttribute("src")).toBe("blob:clip"));
    const thumb = document.querySelector("video");
    expect(thumb?.getAttribute("aria-label")).toBe("Clip f1, ios / light");
    expect(thumb?.hasAttribute("controls")).toBe(false);
    expect(thumb?.hasAttribute("autoplay")).toBe(false);
    expect(document.querySelector("img")).toBeNull();
  });

  it("shows a WebM frame that is not a clip as a placeholder, as before", () => {
    const read = vi.spyOn(app, "blobURL");
    render(h(Frame, { frame: frame({ kind: "frame", mime: "video/webm" }), model }), document.body);
    expect(document.body.textContent).toContain("not an image type the browser shows here");
    expect(document.querySelector("video")).toBeNull();
    expect(read).not.toHaveBeenCalled();
  });

  it("reads a trace's timings for its card, never as an image", async () => {
    const read = vi.spyOn(app, "blobURL");
    render(h(Frame, { frame: frame({ kind: "trace", mime: "application/json" }), model }), document.body);
    // No project is open here, so there is no file behind the frame.
    await vi.waitFor(() => expect(document.body.textContent).toContain("Gantry could not read this file as a motion trace."));
    expect(read).not.toHaveBeenCalled();
  });

  it("asks for the image again when its file changes on disk (blobRevs), without a fresh read", async () => {
    const urls = ["blob:first", "blob:second"];
    const read = vi.spyOn(app, "blobURL").mockImplementation(() => Promise.resolve(urls[read.mock.calls.length - 1] ?? null));
    render(h(Frame, { frame: frame({}), model }), document.body);
    await vi.waitFor(() => expect(document.querySelector("img")?.getAttribute("src")).toBe("blob:first"));
    const path = read.mock.calls[0]?.[0] as string;
    const reads = app.reads.value;
    app.blobRevs.value = { [path]: 1 };
    await vi.waitFor(() => expect(document.querySelector("img")?.getAttribute("src")).toBe("blob:second"));
    expect(read).toHaveBeenCalledTimes(2);
    expect(app.reads.value).toBe(reads);
    app.blobRevs.value = {};
  });
});
