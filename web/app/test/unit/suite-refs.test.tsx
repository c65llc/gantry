// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import { signal } from "@preact/signals";
import { h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { Markdown } from "../../src/components/Markdown.tsx";
import { RefChip } from "../../src/components/RefChip.tsx";
import { RefText } from "../../src/components/RefText.tsx";

const shell = vi.hoisted(() => ({ hasSuiteRecord: vi.fn(), jumpToSuiteRecord: vi.fn() }));
vi.mock("../../src/shell-adapter.ts", () => shell);

afterEach(() => {
  render(null, document.body);
  vi.resetAllMocks();
});

describe("Suite references", () => {
  it("opens a Starboard region from note text while leaving unmatched IDs inert", () => {
    shell.hasSuiteRecord.mockImplementation((app, kind, id) =>
      app === "starboard" && kind === "region" && id === "trip.timeline#add-activity",
    );
    render(h(RefText, {
      text: "See @screen:trip.timeline#add-activity and @screen:missing.",
      model: null,
    }), document.body);
    const [action] = document.querySelectorAll("button");
    expect(action?.textContent).toBe("@screen:trip.timeline#add-activity");
    action?.click();
    expect(shell.jumpToSuiteRecord).toHaveBeenCalledWith("starboard", "region", "trip.timeline#add-activity");
    expect(document.querySelector("code")?.textContent).toBe("@screen:missing");
  });

  it("opens a known Airframe token from a reference chip", () => {
    shell.hasSuiteRecord.mockReturnValue(true);
    render(h("ul", null, h(RefChip, { target: "token:ink-faint", model: null })), document.body);
    const action = document.querySelector("button");
    expect(action?.textContent).toBe("token ink-faint");
    action?.click();
    expect(shell.jumpToSuiteRecord).toHaveBeenCalledWith("airframe", "token", "ink-faint");
  });

  it("updates Markdown when the catalog loads without linking code spans", () => {
    const loaded = signal(false);
    shell.hasSuiteRecord.mockImplementation(() => loaded.value);
    render(h(Markdown, { text: "Open @screen:trip.timeline. Example: `@screen:trip.timeline`.", model: null }), document.body);
    expect(document.querySelectorAll("button")).toHaveLength(0);
    act(() => { loaded.value = true; });
    const actions = document.querySelectorAll("button");
    expect(actions).toHaveLength(1);
    actions[0]?.click();
    expect(shell.jumpToSuiteRecord).toHaveBeenCalledWith("starboard", "screen", "trip.timeline");
    expect(document.querySelector("code")?.textContent).toBe("@screen:trip.timeline");
  });
});
