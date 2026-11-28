// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// virtual:pwa-register as the embed build has it: a webview has no
// service worker, so there is never an update to offer.

export function registerSW(): (reload?: boolean) => Promise<void> {
  return () => Promise.resolve();
}
