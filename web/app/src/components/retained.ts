// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// What a form that creates or amends a record holds once its save failed.
// By then the op is applied: the change is in app.files, and the state
// keeps the write for retrySave. Saving the form again would run the op a
// second time on files that already hold it: a second defect under the
// next ID, a second pass, a second amendment. So the form holds the change
// instead: its fields are disabled, its preview (which would now preview
// the op on top of itself) is hidden, and its one action is Retry save,
// which retries the kept write and applies nothing. The toast's Save again
// does the same, but a modal dialog makes it unreachable, so the form
// carries its own. A fresh read of the project (a reload) drops the kept
// write, and with it what the form holds.

import { useEffect, useState } from "preact/hooks";

import { app } from "../store.ts";

/** A change applied whose write failed: the record it made (its ID, if it made one), as of one read. */
export interface Retained {
  id: string | null;
  reads: number;
}

/**
 * useRetained is what the form holds, and hold and release to change it.
 * dropped is called when a fresh read drops what it held. held is a change
 * kept elsewhere for this form: one it came back to, or one whose save
 * failed after the form that started it was gone.
 */
export function useRetained(dropped: () => void, held: Retained | null = null): {
  retained: Retained | null;
  hold: (id: string | null) => void;
  release: () => void;
} {
  const [own, setOwn] = useState<Retained | null>(null);
  const retained = own ?? held;
  const reads = app.reads.value;
  useEffect(() => {
    if (retained !== null && retained.reads !== reads) {
      setOwn(null);
      dropped();
    }
  }, [reads]);
  return {
    retained: retained !== null && retained.reads === reads ? retained : null,
    hold: (id) => setOwn({ id, reads: app.reads.value }),
    release: () => setOwn(null),
  };
}

/** retainedStatus is what the form says while it holds a change: the notice's reason, then again, what Retry save does. */
export function retainedStatus(again: string): string {
  const notice = app.notices.value;
  const why = notice?.startsWith("Not saved:") || notice?.startsWith("Saved, not confirmed:") ? `${notice} ` : "Not saved. ";
  return why + again;
}
