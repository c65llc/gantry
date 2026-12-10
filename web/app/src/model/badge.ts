// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The desktop app's badge: how many defects of the most severe level are
// open, which Rust shows on the dock or taskbar icon and, on Windows and
// Linux, in the window title (web/desktop/src-tauri/src/badge.rs).

import type { Model } from "@c65llc/gantry-core";

import { DONE } from "./defects.ts";

/** The longest tooltip Rust takes, in characters: badge.rs's TOOLTIP_MAX. */
export const TOOLTIP_MAX = 200;

/** What the page sends set_badge: a count (0 clears the badge) and plain text for the tooltip. */
export interface Badge {
  count: number;
  tooltip: string;
}

/**
 * blockingCount is the open defects (status not closed or wontfix) whose
 * severity is the first one gantry.yaml lists: the first is the most
 * severe, `blocking` in both profiles.
 */
export function blockingCount(m: Model): number {
  const top = m.config.severities[0];
  if (top === undefined) return 0;
  return m.defects.filter((d) => d.severity === top && !DONE.has(d.status)).length;
}

/** oneLine is text on one line, no longer than TOOLTIP_MAX characters. */
function oneLine(text: string): string {
  // eslint-disable-next-line no-control-regex
  const flat = text.replace(/[\u0000-\u001f\u007f-\u009f]+/g, " ").replace(/\s+/g, " ").trim();
  return [...flat].slice(0, TOOLTIP_MAX).join("");
}

/** badgeFor is the badge for an open project's model. */
export function badgeFor(m: Model): Badge {
  const count = blockingCount(m);
  const top = m.config.severities[0] ?? "blocking";
  const tooltip = count === 0 ? `Gantry: no open ${top} defects` : `Gantry: ${count} open ${top} ${count === 1 ? "defect" : "defects"}`;
  return { count, tooltip: oneLine(tooltip) };
}

/** noBadge is the cleared badge, with why in the tooltip: no project is open, or it did not load. */
export function noBadge(reason: string): Badge {
  return { count: 0, tooltip: oneLine(`Gantry: ${reason}`) };
}
