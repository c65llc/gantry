// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Turning what people call a thing into the ID that names its file.

/** slugFromNoun turns a noun people say ("Primary button") into a ruling ID ("primary-button"). */
export function slugFromNoun(noun: string): string {
  return noun
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}
