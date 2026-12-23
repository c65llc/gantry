// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Where opening a project lands. A link followed here with no project open,
// such as the ones in Starboard's and Airframe's panes, names what it wants
// to show; the project that is opened next shows it.

import type { Model } from "@c65llc/gantry-core";

import type { Route } from "./router.ts";

/** recordOf is what route names, in words, or null when it names nothing in particular. */
export function recordOf(route: Route): string | null {
  if (route.name === "ruling" || route.name === "pass") return `the ${route.name} ${route.id}`;
  const defect = route.name === "defects" ? route.query?.["focus"] : undefined;
  return defect === undefined ? null : `the defect ${defect}`;
}

/** has reports whether model holds what route names. */
function has(route: Route, model: Model): boolean {
  if (route.name === "ruling") return model.rulings.some((r) => r.id === route.id);
  if (route.name === "pass") return model.passes.some((p) => p.id === route.id);
  const defect = route.name === "defects" ? route.query?.["focus"] : undefined;
  return defect === undefined || model.defects.some((d) => d.id === defect);
}

/**
 * arrivalFor is where a project with model opens for a link to wanted, and
 * what to say when it has no such record: the ledger, then. A project that
 * cannot be read keeps the link, whose view says what is wrong.
 */
export function arrivalFor(wanted: Route, model: Model | null): { to: Route; notice?: string } {
  if (wanted.name === "open" || wanted.name === "notFound") return { to: { name: "ledger" } };
  if (model && !has(wanted, model)) return { to: { name: "ledger" }, notice: `This project does not have ${recordOf(wanted)}, so this is its ledger.` };
  return { to: wanted };
}
