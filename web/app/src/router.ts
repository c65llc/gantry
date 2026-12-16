// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Hash routes, so the app works from any static host and offline:
//   #/ and #/open      Open a project
//   #/ledger           The ruling × platform matrix, with its filters and
//                      selected ruling in the query
//   #/ruling/<id>      One ruling
//   #/defects          The defects board; its filters ride in the query,
//                      as #/defects?platform=ios&class=unread
//   #/passes           Review passes
//   #/pass/<id>        One design pass
//   #/compare          Two frames, side by side or as an onion skin; they ride
//                      in the query, as #/compare?a=<frame>&b=<frame> or
//                      #/compare?label=<frame-id-stem>&passes=<p1>,<p2>
//   #/lint             The lint panel

import { signal } from "@preact/signals";

export type Route =
  | { name: "open" }
  | { name: "ledger"; query?: Query }
  | { name: "ruling"; id: string }
  | { name: "defects"; query?: Query }
  | { name: "passes" }
  | { name: "pass"; id: string }
  | { name: "compare"; query?: Query }
  | { name: "lint" }
  | { name: "notFound" };

export type RouteName = Route["name"];

/** A route's query: names to values, none empty. */
export type Query = Readonly<Record<string, string>>;

/** parseQuery reads "a=1&b=2", dropping empty values; undefined when nothing is left. */
function parseQuery(text: string): Query | undefined {
  const out: Record<string, string> = {};
  for (const [k, v] of new URLSearchParams(text)) if (k !== "" && v !== "") out[k] = v;
  return Object.keys(out).length > 0 ? out : undefined;
}

/** The routes that take no ID. */
const PLAIN = new Set<RouteName>(["open", "ledger", "defects", "passes", "compare", "lint"]);


/** parseRoute reads a location hash such as "#/ruling/mobile-tab-bar" or "#/defects?platform=ios". */
export function parseRoute(hash: string): Route {
  const raw = hash.replace(/^#/, "");
  const at = raw.indexOf("?");
  const path = (at < 0 ? raw : raw.slice(0, at)).replace(/^\/+|\/+$/g, "");
  if (at >= 0) {
    if (path !== "ledger" && path !== "defects" && path !== "compare") return { name: "notFound" };
    const query = parseQuery(raw.slice(at + 1));
    return query ? { name: path, query } : { name: path };
  }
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
    case "ledger":
    case "defects":
    case "compare": {
      const query = new URLSearchParams(Object.entries(route.query ?? {}).filter(([k, v]) => k !== "" && v !== "")).toString();
      return query === "" ? `#/${route.name}` : `#/${route.name}?${query}`;
    }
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
