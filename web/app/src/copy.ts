// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Words that name a control the user must find: held once, so a form's
// advice cannot drift from the header's label.

/** listed joins words as "a", "a and b" or "a, b and c". */
export function listed(words: readonly string[]): string {
  return words.length < 2 ? words.join("") : `${words.slice(0, -1).join(", ")} and ${words[words.length - 1]}`;
}

/** The toolbar's pending-changes button, without its count: "Not saved to disk (3)". */
export const PENDING_LABEL = "Not saved to disk";

/** Where to get what was queued, for the end of a "queued for download" notice. */
export const DOWNLOAD_HINT = `download it from ${PENDING_LABEL} in the toolbar.`;
