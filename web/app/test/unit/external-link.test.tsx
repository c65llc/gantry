// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// An outside link opens in a new tab in a browser, and is text naming its
// URL in the desktop app, whose window may not leave the app.

import type { Model } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterEach, describe, expect, it } from "vitest";

import { ExternalLink } from "../../src/components/ExternalLink.tsx";
import { renderMarkdown } from "../../src/components/Markdown.tsx";

const w = globalThis as unknown as Record<string, unknown>;

afterEach(() => {
  render(null, document.body);
  delete w["__TAURI_INTERNALS__"];
});

const model = {
  config: { defectPrefix: "D-" },
  rulings: [{ id: "tabs", noun: "Tab bar" }],
  defects: [],
  passes: [],
  primers: [],
  frames: [],
} as unknown as Model;

describe("ExternalLink", () => {
  it("is a new-tab link in a browser", () => {
    render(h(ExternalLink, { href: "https://gantry.c65llc.com", class: "x", children: "Docs" }), document.body);
    const a = document.body.querySelector("a");
    expect(a?.getAttribute("href")).toBe("https://gantry.c65llc.com");
    expect(a?.getAttribute("target")).toBe("_blank");
    expect(a?.getAttribute("rel")).toBe("noopener noreferrer");
    expect(a?.className).toBe("x");
  });

  it("is text naming its URL in the desktop app", () => {
    w["__TAURI_INTERNALS__"] = {};
    render(h(ExternalLink, { href: "https://gantry.c65llc.com", class: "x", children: "Docs" }), document.body);
    expect(document.body.querySelector("a")).toBeNull();
    const span = document.body.querySelector(".external-link--text");
    expect(span?.classList.contains("x")).toBe(true);
    expect(span?.textContent).toBe("Docs (https://gantry.c65llc.com)");
  });
});

describe("Markdown in the desktop app", () => {
  it("keeps in-app references as links and turns every outside link into text", () => {
    w["__TAURI_INTERNALS__"] = {};
    const box = document.createElement("div");
    box.append(
      renderMarkdown("See @ruling:tabs, [docs](https://gantry.c65llc.com/rules/x/) and [mail](mailto:a@example.com).", model),
    );
    const links = [...box.querySelectorAll("a")].map((a) => a.getAttribute("href"));
    expect(links).toHaveLength(1);
    expect(links[0]?.startsWith("#")).toBe(true);
    expect(box.textContent).toContain("docs (https://gantry.c65llc.com/rules/x/)");
    expect(box.textContent).toContain("mail (mailto:a@example.com)");
  });

  it("leaves outside links as links in a browser", () => {
    const box = document.createElement("div");
    box.append(renderMarkdown("[docs](https://gantry.c65llc.com)", model));
    expect(box.querySelector("a")?.getAttribute("target")).toBe("_blank");
  });
});
