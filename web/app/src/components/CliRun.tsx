// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The output of a CLI run in the desktop app (Project → Run Sweep…, Run
// Doctor…, Pull Evidence…, Verify Evidence…), in a modal dialog: while Rust
// asks and the command runs, it says so; then it shows how the run ended
// and what it printed. It closes when the project changes.

import { useEffect, useId, useRef } from "preact/hooks";

import type { CliRan } from "../host/tauri-messages.ts";
import { app, closeCliRun, cliRun } from "../store.ts";

/** outcome says in words how a run ended, and what to do next when it did not pass. */
export function outcome(ran: CliRan): string {
  if (ran.timedOut) return `${ran.command} took too long and was stopped. Run it in a terminal to see it finish.`;
  if (ran.code === 0) return `${ran.command} finished.`;
  if (ran.code === null) return `${ran.command} was stopped before it finished. Run it again, or in a terminal.`;
  return `${ran.command} ended with exit code ${ran.code}. Read its output below, fix what it names, then run it again.`;
}

/** CliRun is the dialog; it shows while cliRun is set. */
export function CliRun() {
  const ids = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const shown = cliRun.value;
  const openHost = app.host.value;

  useEffect(() => {
    const d = dialog.current;
    if (shown && d && !d.open) d.showModal();
    if (!shown && d?.open) d.close();
  }, [shown]);

  // A run belongs to the project it ran in: another project closes it.
  useEffect(() => closeCliRun, [openHost]);

  const ran = shown?.ran ?? null;
  const output = ran ? [ran.stdout, ran.stderr].filter((t) => t !== "").join("\n") : "";
  return (
    <dialog ref={dialog} class="defect-dialog cli-run" aria-labelledby={`${ids}-h`} onClose={closeCliRun}>
      <div class="defect-form">
        <div class="defect-dialog__head">
          <h2 id={`${ids}-h`}>{shown?.label ?? "Run"}</h2>
        </div>
        {ran === null ? (
          <p class="defect-form__lead" role="status">
            Confirm in Gantry's dialog; the command runs in the open project and its output shows here.
          </p>
        ) : (
          <>
            <p class="defect-form__lead" role="status">
              {outcome(ran)}
            </p>
            {output === "" ? <p class="cli-run__empty">It printed nothing.</p> : <pre class="cli-run__output" tabIndex={0} aria-label="Output">{output}</pre>}
            {ran.truncated ? <p class="cli-run__note">The output was cut at 1 MB; run the command in a terminal for all of it.</p> : null}
          </>
        )}
        <div class="defect-form__actions">
          <button type="button" class="button" onClick={closeCliRun}>
            Close
          </button>
        </div>
      </div>
    </dialog>
  );
}
