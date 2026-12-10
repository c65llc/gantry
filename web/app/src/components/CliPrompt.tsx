// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The desktop start screen's offer of the command line tool: until the
// `gantry` command is installed, a card with Install Command Line
// Tools… (the same as the menu's) and Not now, which hides it until the
// app next opens. It asks Rust again once the CLI is installed and when the
// window comes back to the front, so a CLI installed from the menu or a
// terminal hides it too. Plain styling: it sits inside whatever the start
// screen looks like.

import { useEffect, useState } from "preact/hooks";

/** CliSetup is the desktop app's offer to put its command line tool on PATH (src-tauri/src/cli.rs). */
export interface CliSetup {
  /** offered is whether the CLI is still to be installed. */
  offered(): Promise<boolean>;
  /** install is Install Command Line Tools…: the app's own dialogs ask first and say how it went. */
  install(): Promise<void>;
  /** onInstalled runs handler each time the CLI is installed; it resolves to the stop. */
  onInstalled(handler: () => void): Promise<() => void>;
}

// Not now lasts until the app next opens.
let notNow = false;

/** resetCliPrompt forgets Not now (tests). */
export function resetCliPrompt(): void {
  notNow = false;
}

export function CliPrompt({ setup }: { setup: CliSetup }) {
  const [offered, setOffered] = useState(false);
  const [hidden, setHidden] = useState(notNow);

  useEffect(() => {
    let live = true;
    let stop: (() => void) | null = null;
    const check = () => {
      setup
        .offered()
        .then((yes) => {
          if (live) setOffered(yes);
        })
        .catch(() => undefined); // no answer: nothing to offer
    };
    check();
    setup
      .onInstalled(check)
      .then((s) => {
        if (live) stop = s;
        else s();
      })
      .catch(() => undefined);
    addEventListener("focus", check);
    return () => {
      live = false;
      stop?.();
      removeEventListener("focus", check);
    };
  }, [setup]);

  if (!offered || hidden) return null;
  return (
    <section class="cli-prompt" aria-labelledby="cli-prompt-title">
      <div class="cli-prompt__text">
        <h2 id="cli-prompt-title">Set up the command line tools</h2>
        <p>
          Install the <code>gantry</code> command to run <code>gantry lint</code> and the other commands from any
          terminal, in scripts and in CI.
        </p>
      </div>
      <div class="cli-prompt__actions">
        <button type="button" class="button button--primary" onClick={() => void setup.install().catch(() => undefined)}>
          Install Command Line Tools…
        </button>
        <button
          type="button"
          class="button"
          onClick={() => {
            notNow = true;
            setHidden(true);
          }}
        >
          Not now
        </button>
      </div>
    </section>
  );
}
