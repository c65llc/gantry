// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Which of the open project's files the desktop app's History keeps: the
// ones people and agents write, gantry.yaml and what is under the content
// directory, not the pages Gantry makes from them, nor captured images; and
// which file the record showing is in.

import { computed } from "@preact/signals";
import type { Files, Model } from "@c65llc/gantry-core";

import { CONFIG_FILE, DEFAULT_CONTENT } from "./host/host.ts";
import { route } from "./router.ts";
import type { Route } from "./router.ts";
import { app } from "./store.ts";

/** authoredIn is files' own of content, but the generated pages and the files read only in part (evidence blobs). Starboard's and Airframe's files, which Gantry reads too, are theirs to keep. */
export function authoredIn(files: Files, content: string, isGenerated: (path: string) => boolean, partial: ReadonlySet<string>): Files {
  const isAuthored = (path: string) =>
    path === CONFIG_FILE || ((content === "." || path.startsWith(`${content}/`)) && !path.startsWith(".gantry/") && !isGenerated(path) && !partial.has(path));
  return Object.fromEntries(Object.entries(files).filter(([path]) => isAuthored(path)));
}

/** historyFiles is the open project's files History keeps, as soon as they are read: by the host's content directory, since the model comes later. */
export function historyFiles(): Files {
  return authoredIn(app.files.value, app.host.value?.content ?? DEFAULT_CONTENT, app.isGenerated, app.host.value?.partial?.() ?? new Set());
}

/** recordAt is the record r shows and its file, or null when it shows none that model has. */
function recordAt(r: Route, model: Model): { name: string; file: string } | null {
  const focus = r.name === "defects" ? r.query?.["focus"] : undefined;
  const record =
    r.name === "ruling" ? model.rulings.find((x) => x.id === r.id)
    : r.name === "pass" ? model.passes.find((x) => x.id === r.id)
    : focus === undefined ? undefined
    : model.defects.find((x) => x.id === focus);
  return record ? { name: record.id, file: record.file } : null;
}

/** The record showing and the files it is in, or null when none is. */
export const recordShowing = computed<{ name: string; files: string[] } | null>(() => {
  const model = app.model.value;
  const at = app.host.value && model ? recordAt(route.value, model) : null;
  return at && Object.hasOwn(app.files.value, at.file) ? { name: at.name, files: [at.file] } : null;
});

/** routeTo is where the record in the file at path is shown, or null when it holds none. */
export function routeTo(path: string): { kind: "ruling" | "defect" | "pass"; id: string; to: Route } | null {
  const model = app.model.value;
  const ruling = model?.rulings.find((x) => x.file === path);
  if (ruling) return { kind: "ruling", id: ruling.id, to: { name: "ruling", id: ruling.id } };
  const defect = model?.defects.find((x) => x.file === path);
  if (defect) return { kind: "defect", id: defect.id, to: { name: "defects", query: { focus: defect.id } } };
  const pass = model?.passes.find((x) => x.file === path);
  return pass ? { kind: "pass", id: pass.id, to: { name: "pass", id: pass.id } } : null;
}
