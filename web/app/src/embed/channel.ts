// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The webview's one Channel to the extension, over VS Code's webview API,
// which a page may acquire only once. embed.tsx and the embed build's
// core.ts (embed/core.ts) share it.

import { Channel } from "../host/vscode.ts";
import type { ToExtension } from "../host/vscode-messages.ts";

interface VsCodeApi {
  postMessage(msg: unknown): void;
}

declare function acquireVsCodeApi(): VsCodeApi;

let channel: Channel | undefined;

export function getChannel(): Channel {
  if (!channel) {
    const api = acquireVsCodeApi();
    channel = new Channel({
      post: (msg: ToExtension) => api.postMessage(msg),
      listen: (handle) => addEventListener("message", (e: MessageEvent) => handle(e.data)),
      warn: (message) => console.warn(message),
    });
  }
  return channel;
}
