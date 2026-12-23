// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { app } from "./store.ts";

/** platformLabel is what the open project calls a platform (platform_labels in gantry.yaml), or its ID. */
export function platformLabel(id: string): string {
  const labels = app.model.value?.config.platformLabels;
  return labels !== undefined && Object.hasOwn(labels, id) ? (labels[id] ?? id) : id;
}
