// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// examples/reference-slice, bundled at build time for "Try the example".
// Loaded with a dynamic import, so it is its own chunk: the shell does not
// carry it, and the service worker precaches it for offline use. Its
// evidence folder holds no blobs, so the example has no frames to show.

import type { Files } from "@c65llc/gantry-core";

const PREFIX = "../../../examples/reference-slice/";

// Dotfiles (.gitattributes, the evidence folder's .gitkeep) are part of the
// project: core reads .gitattributes to check the evidence store.
const raw = import.meta.glob<string>(["../../../examples/reference-slice/**/*", "../../../examples/reference-slice/**/.*"], {
  query: "?raw",
  import: "default",
  eager: true,
});

export const EXAMPLE_NAME = "reference-slice";

export const exampleFiles: Files = Object.fromEntries(
  Object.entries(raw).map(([path, text]) => [path.slice(PREFIX.length), text]),
);
