# App New Project verification

Part of #128 (File → New Project…, `gantry init`). Stack: core `init` (PR 1 of 2),
then the dialog, the browser and desktop writers and the Rust command (PR 2 of 2).

## Verified

- `core.Init` equals `gantry init --profile` byte for byte for both profiles, through
  the real wasm worker (`web/core/test/core.test.ts`).
- Browser (Chromium e2e, `web/app/e2e/new-project.spec.ts`): the start screen's
  New Project… opens the dialog (axe clean), the reference profile is written into an
  empty folder handle of the origin-private file system and equals `bin/gantry init`
  output, the project opens on the Ledger with 0 errors and 0 warnings; a folder that
  holds a hidden file is refused and left as it was; Cancel writes nothing; with no
  `showDirectoryPicker` the action is not offered.
- Desktop path over the e2e stand-in for Rust: the minimal profile is sent to
  `initialize_project`, written and opened.
- Rust (`cargo test`, 162 passed, incl. 9 in `new_project.rs`): exact bytes into an
  empty folder, cancel writes nothing, refusal of hidden files, `.git`, empty
  subfolders, paths outside a new project's layout, oversized plans and a `.git`
  destination; create-new never replaces a file; a part-way failure names the file,
  says to delete what was written, and never writes `gantry.yaml`; the compiled ACL
  allows `initialize_project` only from the local main window. `cargo clippy
  --all-targets -D warnings` and `cargo fmt --check` clean.
- Unit: `createProjectFolder` (picker before plan, refusal before and after the plan,
  AbortError passed through, gantry.yaml last, failure message), `checkNewProject`,
  `checkArgs`/`checkResult` for the new command, `createProject` in the tauri host,
  the File menu command and the blocker message. All 632 app unit tests pass.
- Full Chromium e2e lane: 133 passed, 3 existing skips.

## Not verified

- The packaged desktop app's native folder dialog on macOS, Windows or Linux (run
  locally: the Rust command is unit-tested, the page over a stand-in).
- The WebKit and Firefox e2e projects locally (CI runs them; New Project is not
  offered there, which the view-only test covers).
- A real Chromium `showDirectoryPicker` on disk (the e2e uses an origin-private
  folder handle, which implements the same interface).
