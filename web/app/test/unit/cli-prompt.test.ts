// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// The desktop start screen's offer of the `gantry` command (CliPrompt),
// against a fake of the app's CliSetup: shown until the CLI is installed,
// gone once Rust says it is, and Not now hides it until the app next opens.

import { h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, describe, expect, it } from "vitest";

import { CliPrompt, resetCliPrompt } from "../../src/components/CliPrompt.tsx";
import type { CliSetup } from "../../src/components/CliPrompt.tsx";


function fakeSetup(installed: boolean) {
  let done = installed;
  let installs = 0;
  const handlers: (() => void)[] = [];
  const setup: CliSetup = {
    offered: () => Promise.resolve(!done),
    install: () => {
      installs++;
      return Promise.resolve();
    },
    onInstalled: (handler) => {
      handlers.push(handler);
      return Promise.resolve(() => undefined);
    },
  };
  return {
    setup,
    get installs() {
      return installs;
    },
    /** finish is Rust installing the CLI and sending cli-changed. */
    finish() {
      done = true;
      for (const h of handlers) h();
    },
  };
}

const settle = () => act(() => new Promise((r) => setTimeout(r, 0)));
const card = () => document.querySelector(".cli-prompt");
const button = (name: string) =>
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === name) as HTMLButtonElement | undefined;

// Unmount inside act so that effects still queued for the next paint run
// (and clean up) now, not on a timer after jsdom's globals are gone.
afterEach(async () => {
  await act(() => render(null, document.body));
  resetCliPrompt();
});

describe("the start screen's offer of the command line tools", () => {
  it("shows until the CLI is installed, and Install runs the app's own install", async () => {
    const fake = fakeSetup(false);
    await act(() => render(h(CliPrompt, { setup: fake.setup }), document.body));
    await settle();
    expect(card()?.textContent).toContain("Set up the command line tools");
    await act(() => button("Install Command Line Tools…")?.click());
    expect(fake.installs).toBe(1);
    fake.finish();
    await settle();
    expect(card()).toBeNull();
  });

  it("is a group box: a titled section with its text and two small buttons, neither of them primary", async () => {
    const fake = fakeSetup(false);
    await act(() => render(h(CliPrompt, { setup: fake.setup }), document.body));
    await settle();
    const box = card();
    expect(box?.tagName).toBe("SECTION");
    expect(box?.classList.contains("group")).toBe(true);
    expect(box?.querySelector("h2")?.textContent).toBe("Set up the command line tools");
    const actions = [...(box?.querySelectorAll("button") ?? [])];
    expect(actions.map((b) => b.textContent?.trim())).toEqual(["Install Command Line Tools…", "Not now"]);
    for (const b of actions) {
      expect(b.classList.contains("button--small")).toBe(true);
      expect(b.classList.contains("button--primary")).toBe(false);
    }
  });

  it("shows nothing once the CLI is installed", async () => {
    const fake = fakeSetup(true);
    await act(() => render(h(CliPrompt, { setup: fake.setup }), document.body));
    await settle();
    expect(card()).toBeNull();
  });

  it("Not now hides it until the app next opens", async () => {
    const fake = fakeSetup(false);
    await act(() => render(h(CliPrompt, { setup: fake.setup }), document.body));
    await settle();
    await act(() => button("Not now")?.click());
    expect(card()).toBeNull();
    // Back on the start screen later, in the same run of the app.
    render(null, document.body);
    await act(() => render(h(CliPrompt, { setup: fake.setup }), document.body));
    await settle();
    expect(card()).toBeNull();
  });
});
