// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Why core refused an edit, in words for the person who made it. Core's
// message starts with the call and the op ("edit: op 0 (new-ruling): …"),
// which helps a script find its op and means nothing in a form with one.

const CALL = /^(?:edit: )?op \d+ \([a-z-]+\): /;

/** refusal is err's message without the call it came from, as a sentence. */
export function refusal(err: unknown): string {
  const raw = err instanceof Error && err.message ? err.message : String(err);
  const text = raw.replace(CALL, "").trim();
  const said = text.charAt(0).toUpperCase() + text.slice(1);
  return /[.!?]$/.test(said) ? said : `${said}.`;
}
