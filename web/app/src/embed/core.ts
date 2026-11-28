// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// src/core.ts as the embed build has it (vite.config.embed.ts swaps it
// in): the app's one GantryCore is the extension's, over the Channel, so
// the webview starts no worker and compiles no WebAssembly.

import type { GantryCore } from "@c65llc/gantry-core";

import { vscodeCore } from "../host/vscode.ts";
import { getChannel } from "./channel.ts";

let core: GantryCore | undefined;

export function getCore(): GantryCore {
  core ??= vscodeCore(getChannel());
  return core;
}
