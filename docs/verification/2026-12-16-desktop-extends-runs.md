# Desktop extends runs verification

Part of #128 (`extends *`, desktop only). Don chose (2026-12-16) that the desktop
apps run the CLI they carry for extends too, asking each time, as Airframe's
c65llc/airframe#335 does. Project → Base Status…, Check Base for Updates…, Vendor
Base… and Update Base…, enabled when `gantry.yaml` has an extends block.

## Verified

- Rust (`src/cli_run.rs`): the four new actions parse from `extends-status`,
  `extends-check`, `extends-vendor` and `extends-update` and map to `gantry extends
  status`, `extends update --dry-run`, `extends vendor` and `extends update`; nothing
  else parses (`extends-fetch`, a flag); each confirmation says it runs git, Check
  says it writes nothing, Update names `gantry.yaml`. All 174 desktop tests pass; `cargo clippy -D warnings`
  and `cargo fmt --check` clean.
- Page (`cli-run.test.ts`): the base runs are in the desktop Project menu after the
  other runs, behind a separator, disabled until `gantry.yaml` extends a base; after
  Vendor or Update the app reads the project again and says so, Check does not;
  Vendor and Update refuse to start over unsaved edits; edits made while a writing
  run went are kept (nothing is read over them, and a notice says to save and reopen);
  the menu reads whether the project extends a base from the loaded model, so a quoted
  key or a flow mapping counts as the loader reads it.
- e2e (`e2e/desktop-cli-run.spec.ts`, Chromium, over the Rust stand-in): no base runs
  in the toolbar menu without an extends block; with one, Base Status… runs and
  shows that it finished; the browser app offers none.

## Not verified

- The desktop app was not run by hand: the native confirmation and a real `gantry
  extends` run against a base repository were not exercised.
- The global "Allow Git access" setting (gantry#172, still open) is not wired for
  these runs here: its `needs_git` must include the four extends actions when it
  lands. Its `apply` on every run's command already covers them: with git denied,
  the CLI itself refuses.
- Firefox and WebKit e2e lanes were not run locally.
