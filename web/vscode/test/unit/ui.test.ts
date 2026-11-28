// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Messages show text, never links: plain breaks a Markdown link the way a
// notification would read it, and windowUi shows every message through
// it, writing the whole text to the output channel.

import { beforeEach, describe, expect, it } from "vitest";

import { MAX_SHOWN, plain, SHOW_OUTPUT, windowUi } from "../../src/ui.ts";
import { answer, notifications } from "./vscode-stub.ts";

const HOSTILE = "[x](command:workbench.action.terminal.new)";

/**
 * links is the links VS Code would render in a notification's text: the
 * pattern of its linkedText parser, [label](target) with the target a
 * command:, file: or web URI.
 */
function links(text: string): string[] {
  return [...text.matchAll(/\[([^\]]+)\]\(((?:https?:\/\/|command:|file:)[^)\s]+)(?: (["'])(.+?)(\3))?\)/gi)].map((m) => m[2] ?? "");
}

describe("plain", () => {
  it("leaves a hostile link inert, its words kept", () => {
    expect(links(HOSTILE)).toEqual(["command:workbench.action.terminal.new"]);
    expect(links(plain(HOSTILE))).toEqual([]);
    expect(plain(HOSTILE)).toBe("[x] (command:workbench.action.terminal.new)");
    expect(links(plain(`a ${HOSTILE}${HOSTILE} [y]]((command:z)`))).toEqual([]);
  });

  it("leaves text without links alone", () => {
    expect(plain("D-043 cannot close yet (it owes an assertion).")).toBe("D-043 cannot close yet (it owes an assertion).");
  });

  it("cuts a long message to max characters with an ellipsis", () => {
    const long = "x".repeat(MAX_SHOWN + 10);
    expect(plain(long)).toHaveLength(MAX_SHOWN);
    expect(plain(long).endsWith("…")).toBe(true);
    expect(plain("abcdef", 4)).toBe("abc…");
    expect(plain("abcd", 4)).toBe("abcd");
  });
});

describe("windowUi", () => {
  const lines: string[] = [];
  let showed = 0;
  const ui = windowUi({ appendLine: (l) => void lines.push(l), show: () => void showed++ });

  beforeEach(() => {
    notifications.length = 0;
    lines.length = 0;
    showed = 0;
    answer.item = undefined;
  });

  it("shows an error's hostile text inert, writes it whole to the output, and offers to show it", async () => {
    await ui.error(`gantry evidence add failed: ${HOSTILE}`, "Retry");
    const [n] = notifications;
    expect(n?.kind).toBe("error");
    expect(links(n?.message ?? "")).toEqual([]);
    expect(n?.items).toEqual(["Retry", SHOW_OUTPUT]);
    expect(lines).toEqual([`gantry evidence add failed: ${HOSTILE}`]);
  });

  it("an info's hostile text is inert too; it offers the output only when cut short", async () => {
    ui.info(HOSTILE);
    ui.info("y".repeat(MAX_SHOWN * 2));
    await new Promise((r) => setTimeout(r, 0));
    expect(notifications.map((n) => links(n.message))).toEqual([[], []]);
    expect(notifications.map((n) => n.items)).toEqual([[], [SHOW_OUTPUT]]);
    expect(lines[1]).toHaveLength(MAX_SHOWN * 2);
  });

  it("clicking Show output shows the channel, and the caller sees no button clicked", async () => {
    answer.item = SHOW_OUTPUT;
    expect(await ui.error("boom")).toBeUndefined();
    expect(showed).toBe(1);
    answer.item = "Install";
    expect(await ui.error("boom", "Install")).toBe("Install");
  });
});
