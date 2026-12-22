// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// A record body as Markdown: no raw HTML ever, no script, no handler, no
// javascript: link, and references to records linked as in one-line text.

import type { Model } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterEach, describe, expect, it } from "vitest";

import { Markdown } from "../../src/components/Markdown.tsx";

afterEach(() => render(null, document.body));

const model = {
  config: { defectPrefix: "D-" },
  references: {},
  rulings: [{ id: "tabs", noun: "Tab bar" }],
  defects: [{ id: "D-042" }],
  passes: [],
  primers: [],
  frames: [],
} as unknown as Model;

function show(text: string): HTMLElement {
  render(h(Markdown, { text, model }), document.body);
  return document.body;
}

describe("Markdown", () => {
  it("renders emphasis, lists, code and links", () => {
    const body = show("Some **bold** and `code`.\n\n- one\n- two\n\n[docs](https://gantry.uijig.com)\n");
    expect(body.querySelector("strong")?.textContent).toBe("bold");
    expect(body.querySelector("code")?.textContent).toBe("code");
    expect(body.querySelectorAll("li")).toHaveLength(2);
    const a = body.querySelector("a");
    expect(a?.getAttribute("href")).toBe("https://gantry.uijig.com");
    expect(a?.getAttribute("rel")).toBe("noopener noreferrer");
  });

  it("shows raw HTML as text, blocks and inline alike", () => {
    const body = show('<script>alert(1)</script>\n\nHi <img src=x onerror="alert(2)"> there <b onclick="x()">b</b>\n');
    expect(body.querySelector("script")).toBeNull();
    expect(body.querySelector("img")).toBeNull();
    expect(body.querySelector("b")).toBeNull();
    expect(body.querySelector("[onerror], [onclick]")).toBeNull();
    expect(body.textContent).toContain("<script>alert(1)</script>");
    expect(body.textContent).toContain('<img src=x onerror="alert(2)">');
  });

  it("drops javascript: and data: links, keeping their text", () => {
    const body = show("[click](javascript:alert(1)) and [d](data:text/html,x) and <javascript:alert(3)>\n");
    for (const a of body.querySelectorAll("a")) {
      expect(a.getAttribute("href") ?? "").not.toMatch(/^(javascript|data):/i);
    }
    expect(body.textContent).toContain("click");
  });

  it("shows Markdown images as their alt text, never fetching them", () => {
    const body = show("![a cat](https://example.com/cat.png)\n");
    expect(body.querySelector("img")).toBeNull();
    expect(body.textContent).toContain("a cat");
  });

  it("links references to records, but not inside code", () => {
    const body = show("See @ruling:tabs and D-042, not `@ruling:tabs`.\n");
    expect([...body.querySelectorAll("a")].map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["@ruling:tabs", "#/ruling/tabs"],
      ["D-042", "#/defects?focus=D-042"],
    ]);
    expect(body.querySelector("code")?.textContent).toBe("@ruling:tabs");
  });

  it("keeps the ~ of screen state references instead of striking text through", () => {
    const body = show("@screen:cart.main~empty swells, @screen:cart.main~filled holds.\n");
    expect(body.querySelector("del")).toBeNull();
    expect(body.textContent?.trim()).toBe("@screen:cart.main~empty swells, @screen:cart.main~filled holds.");
    expect([...body.querySelectorAll(".ref-link, .ref-unknown")].map((el) => el.textContent)).toEqual([
      "@screen:cart.main~empty",
      "@screen:cart.main~filled",
    ]);
  });

  it("still strikes through text between double tildes", () => {
    const body = show("This is ~~gone~~.\n");
    expect(body.querySelector("del")?.textContent).toBe("gone");
  });
});

it("opens only valid Figma references as safe external links", () => {
  const body = show("See @figma:DesignKey/01:002 and @figma:bad/invalid#part. Example `@figma:CodeKey/1:2`. [Existing](https://example.com)");
  const links = [...body.querySelectorAll("a")];
  const figma = links.find((link) => link.textContent === "@figma:DesignKey/01:002");
  expect(figma?.getAttribute("href")).toBe("https://www.figma.com/design/DesignKey?node-id=01-002");
  expect(figma?.target).toBe("_blank");
  expect(figma?.rel).toBe("noopener noreferrer");
  expect(body.querySelector("code.ref-unknown")?.textContent).toBe("@figma:bad/invalid#part");
  expect(links).toHaveLength(2);
});
