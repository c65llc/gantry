// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe.

import { h, render } from "preact";
import { afterEach, describe, expect, it } from "vitest";

import { StudioTitlebar } from "../../src/components/StudioChrome.tsx";

const noop = () => {};

afterEach(() => render(null, document.body));

describe("the Mac titlebar", () => {
  it("shows the open project path beside the native window controls", () => {
    const path = "/private/tmp/ui-jig/greenhouse";
    render(h(StudioTitlebar, { projectPath: path, sidebar: true, presenting: false, toggleSidebar: noop,
      togglePresentation: noop, openSearch: noop }), document.body);
    const title = document.body.querySelector(".studio-project-path");
    expect(title?.textContent).toBe(path);
    expect(title?.getAttribute("title")).toBe(path);
    expect(document.body.querySelector('[aria-label="UIJIG apps"]')).toBeNull();
    expect(document.body.textContent).toContain("Search or jump");
  });
});
