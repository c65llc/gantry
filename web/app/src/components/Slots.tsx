// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// InSidebar and InInspector put a view's navigator and its inspector into
// the window's sidebar and right pane (AppShell). Without a shell (the VS
// Code panel, unit tests) they draw their children where they stand, as
// the views always have; inside one, they wait for the shell to draw its
// slot rather than flash the part in place first.
//
// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.

import { signal } from "@preact/signals";
import type { ComponentChildren } from "preact";
import { createPortal } from "preact/compat";

import { inspectorSlot, sidebarSlot } from "../shell.ts";

/** A shell is drawn around the views (set by AppShell as it renders). */
export const inShell = signal(false);

function Slot({ target, children }: { target: HTMLElement | null; children: ComponentChildren }) {
  if (!inShell.value) return <>{children}</>;
  if (!target) return null;
  return createPortal(<>{children}</>, target);
}

/** InSidebar shows children in the window's sidebar. */
export function InSidebar({ children }: { children: ComponentChildren }) {
  return <Slot target={sidebarSlot.value}>{children}</Slot>;
}

/** InInspector shows children on the right pane's Inspector tab. */
export function InInspector({ children }: { children: ComponentChildren }) {
  return <Slot target={inspectorSlot.value}>{children}</Slot>;
}
