// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The one GantryCore the app uses. Its worker starts on the first call;
// gantry.wasm and wasm_exec.js are served from <base>core/ (vite.config.ts
// copies them there and the service worker precaches them).

import { createCore } from "@c65llc/gantry-core";
import type { GantryCore } from "@c65llc/gantry-core";

let core: GantryCore | undefined;

export function getCore(): GantryCore {
  core ??= createCore({ wasmUrl: new URL(`${import.meta.env.BASE_URL}core/gantry.wasm`, location.href) });
  return core;
}
