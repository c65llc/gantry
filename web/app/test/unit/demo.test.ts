// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it, vi } from "vitest";

import { DEMO_ORIGIN, demoName, fetchDemo } from "../../src/demo.ts";

const ok = (body: unknown) => vi.fn(() => Promise.resolve(new Response(JSON.stringify(body), { status: 200 })));

describe("demoName", () => {
  it.each([
    ["?demo=calendar", "calendar"],
    ["?demo=model-shop&x=1", "model-shop"],
    ["", null],
    ["?demo=", null],
    ["?demo=../secrets", null],
    ["?demo=https://evil.example/x", null],
    ["?demo=Calendar", null],
  ])("%s → %s", (search, want) => {
    expect(demoName(search)).toBe(want);
  });
});

describe("fetchDemo", () => {
  it("reads uijig.com/demos/<name>.json and decodes its blobs", async () => {
    const get = ok({ name: "calendar", files: { "starboard.yaml": "version: 1\n" }, blobs: { "a.png": btoa("\x89PNG") } });
    const demo = await fetchDemo("calendar", get);
    expect(get).toHaveBeenCalledWith(`${DEMO_ORIGIN}/demos/calendar.json`, { credentials: "omit" });
    expect(demo.name).toBe("calendar");
    expect(demo.files).toEqual({ "starboard.yaml": "version: 1\n" });
    expect([...(demo.blobs["a.png"] ?? [])]).toEqual([0x89, 0x50, 0x4e, 0x47]);
  });

  it("refuses a name that is not plain, without fetching", async () => {
    const get = ok({});
    await expect(fetchDemo("../x", get)).rejects.toThrow(/not a demo name/);
    expect(get).not.toHaveBeenCalled();
  });

  it("says when there is no such demo", async () => {
    const get = vi.fn(() => Promise.resolve(new Response("", { status: 404 })));
    await expect(fetchDemo("nope", get)).rejects.toThrow(/no nope demo .*HTTP 404/);
  });

  it("says when the download fails", async () => {
    const get = vi.fn(() => Promise.reject(new TypeError("Failed to fetch")));
    await expect(fetchDemo("calendar", get)).rejects.toThrow(/could not be downloaded.*Check your connection/);
  });

  it.each([
    ["not an object", "[]"],
    ["files not strings", { name: "calendar", files: { a: 1 } }],
    ["a bad name", { name: "../x", files: {} }],
    ["blobs not strings", { name: "calendar", files: {}, blobs: { a: [1] } }],
  ])("refuses a document with %s", async (_, body) => {
    await expect(fetchDemo("calendar", ok(body))).rejects.toThrow(/not a project the app can open/);
  });
});
