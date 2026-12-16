# Desktop CLI runs verification

Part of #128 (`sweep`, `doctor`, `evidence pull`, `evidence verify`, desktop only).
Don chose (2026-12-16) that the desktop app runs the CLI it carries for these, asking
each time. Project → Run Sweep…, Run Doctor…, Pull Evidence… and Verify Evidence….

## Verified

- Rust (`src/cli_run.rs`, 8 tests): the page names only an action, and each maps to
  one fixed command (anything else fails to parse); the process is the bundled CLI
  with `--dir <root>`, the project as its folder, no shell and no input; the
  confirmation names the command and the folder; output is given back with the exit
  code, cut at 1 MB; a run that outlives its limit is told to stop (SIGTERM to its
  process group), killed after the grace period, and its output stops being read after
  a short drain, so a child holding the pipe (even one in its own process group, as a
  gate is) cannot hold the run open; when the CLI exits on SIGTERM but a child it
  started ignores it, the group is still killed once the grace runs out
  (`should_kill_what_a_run_started_when_only_the_run_obeys_being_told_to_stop`, which
  failed before the fix); the login shell's PATH is passed when known; a CLI that is missing or
  cannot start says what to do; `cli_run` is allowed only from the main window and
  the app's own origin. All 173 desktop tests pass; `cargo clippy -D warnings` and
  `cargo fmt --check` clean.
- Go (`internal/hostexec`): when gantry gets SIGTERM or Ctrl-C while a gate runs, it
  kills the gate's own process group, then ends with that signal
  (`gate_signal_unix_test.go`; package coverage 95.7%).
- Page: `cli_run` arguments and answers are checked (`tauri-messages.test.ts`), the
  host sends root and action alone (`host-tauri.test.ts`); the menu offers the four
  runs in the desktop app only, the dialog's wording says how a run ended, a declined
  run shows nothing, a refusal becomes a notice, and a run that ends after the project
  changed is dropped (`cli-run.test.ts`). All 648 app unit tests pass; `pnpm lint`
  clean.
- e2e (`e2e/desktop-cli-run.spec.ts`, Chromium, over the Rust stand-in): the four
  items are in the Project menu; Run Doctor shows its output and passes axe; a failed
  sweep shows its exit code and both streams; a declined run shows nothing; the dialog
  closes when another project opens; the browser app offers none.

## Not verified

- The desktop app was not run by hand: the native confirmation dialog and a real
  `gantry sweep`, `doctor` or `evidence pull` from the app were not exercised. The
  run itself was tested with a stand-in script for the CLI.
- No cancel button for a long run: closing the dialog hides it, but the process runs
  on until it ends or reaches the 15-minute limit.
- The global "Deny Git access" setting (another change) is not wired yet; every run's
  process is built in `cli_command`, where it will apply.
- Firefox and WebKit e2e lanes were not run locally.
