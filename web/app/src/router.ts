// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Hash routes, so the app works from any static host and offline:
//   #/ and #/open      Open a project
//   #/ledger           The rulings and the ruling × platform matrix
//   #/ruling/<id>      One ruling
//   #/defects          The defects board
//   #/pass/<id>        One design pass
//   #/compare          Two frames side by side
//   #/lint             The lint panel

import { signal } from "@preact/signals";

export type Route =
  | { name: "open" }
  | { name: "ledger" }
  | { name: "ruling"; id: string }
  | { name: "defects" }
  | { name: "pass"; id: string }
  | { name: "compare" }
  | { name: "lint" }
  | { name: "notFound" };

export type RouteName = Route["name"];

/** The routes that take no ID. */
const PLAIN = new Set<RouteName>(["open", "ledger", "defects", "compare", "lint"]);

/** parseRoute reads a location hash such as "#/ruling/mobile-tab-bar". */
export function parseRoute(hash: string): Route {
  const path = hash.replace(/^#/, "").replace(/^\/+|\/+$/g, "");
  if (path.includes("?")) return { name: "notFound" };
  let parts: string[];
  try {
    parts = path === "" ? [] : path.split("/").map(decodeURIComponent);
  } catch {
    return { name: "notFound" };
  }
  const [head, id, ...rest] = parts;
  if (head === undefined) return { name: "open" };
  if (rest.length > 0) return { name: "notFound" };
  if ((head === "ruling" || head === "pass") && id !== undefined && id !== "") return { name: head, id };
  if (id === undefined && PLAIN.has(head as RouteName)) return { name: head as Exclude<RouteName, "ruling" | "pass"> } as Route;
  return { name: "notFound" };
}

/** hrefFor is the hash of route. */
export function hrefFor(route: Route): string {
  switch (route.name) {
    case "open":
    case "notFound":
      return "#/";
    case "ruling":
    case "pass":
      return `#/${route.name}/${encodeURIComponent(route.id)}`;
    default:
      return `#/${route.name}`;
  }
}

/** The current route, kept in step with location.hash by startRouter. */
export const route = signal<Route>({ name: "open" });

/** navigate goes to r, adding a history entry. */
export function navigate(r: Route): void {
  location.hash = hrefFor(r);
}

/**
 * replaceRoute goes to r in place of the current history entry:
 * replaceState fires no hashchange, so the route is set here.
 */
export function replaceRoute(r: Route): void {
  history.replaceState(history.state, "", hrefFor(r));
  route.value = parseRoute(location.hash);
}

/** startRouter follows hashchange; it returns a function that stops it. */
export function startRouter(): () => void {
  const sync = () => {
    route.value = parseRoute(location.hash);
  };
  sync();
  addEventListener("hashchange", sync);
  return () => removeEventListener("hashchange", sync);
}
