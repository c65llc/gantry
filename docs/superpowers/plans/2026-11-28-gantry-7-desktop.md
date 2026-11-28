# Gantry Step 7: The Desktop App Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `web/desktop`, a Tauri v2 app for macOS, Windows and Linux. It wraps the PWA bundle with native filesystem access, so Safari and Firefox users can edit too. It ingests captures by drag-and-drop or from a watch folder, opens a checkout by path and remembers recent ones, and shows a tray badge for blocking defects.

**Architecture:**
- The window runs `web/app`'s bundle, with a fourth Host, `tauri`, that calls Rust commands.
- Rust does file I/O confined to the opened root, folder watching, the tray and windowing, and one fixed-argv `git` call for the commit stamp. Nothing else.
- All ledger logic stays in the wasm core. A new pure core function, `capture` (the Go code behind `gantry evidence add`, extracted to `internal/capture` in step 4), turns dropped files into blob and manifest writes, so the app writes the same bytes as the CLI.

**Tech Stack:** Tauri 2 (Rust 1.99, `tauri`, `tauri-build`, `notify`, `serde`, `serde_json`, `sha2`), `@tauri-apps/cli` and `@tauri-apps/api`, plus the existing `web/` pnpm workspace, Vite, Vitest and Playwright. Rust tests use `cargo test`.

**Spec:** `docs/specs/2026-11-27-gantry-design.md` §6.8 (*Tauri desktop app*), §7 step 7.

**Prior art:** Starboard has no desktop app, so this app sets the family's pattern. Mirror `web/vscode`'s shape: a host over a message boundary, core never re-implemented, and writes only from core's results.

## Global Constraints

- Every new `.ts`, `.tsx`, `.css`, `.go` and `.rs` file starts with the AGPL SPDX header and `Copyright 2026 C65 LLC`.
- The repo is public. Nothing committed may carry names from private projects, local paths or usernames.
- Dependencies:
  - npm: pinned to exact versions at least 3 days old (`minimumReleaseAge: 4320`).
  - Rust: pinned to exact versions (`=x.y.z`) with `Cargo.lock` committed, each version published at least 3 days ago. Check this with `cargo info` or crates.io before adding a crate.
  - Allowed Rust crates: `tauri`, `tauri-build`, `notify`, `serde`, `serde_json`, `sha2`, `dirs`, and what those pull in. No Tauri plugins beyond `tauri-plugin-dialog`.
- **Package:** `@c65llc/gantry-desktop`, private, `"license": "AGPL-3.0-only"`. Bundle identifier `com.c65llc.gantry`, product name `Gantry`.
- **Rust boundary:**
  - Every command takes a project-relative slash path under a root that the user opened through the native dialog or a recent entry. It rejects anything that escapes the canonicalized root, whether by `..`, an absolute path, a symlink or a Windows prefix.
  - Writes are atomic: write to a temp file, then rename.
  - There is no generic shell, no `fs` plugin scope and no `shell` plugin. The only process the app spawns is `git` with a fixed argv.
- **Writes:** the page writes only what core returned for it, from the Rust side's own read, the same rule as the VS Code panel. Deletions outside `<content>/generated/` and writes to a partially read head are refused in Rust.
- **CSP:** `default-src 'self'`; `script-src 'self'`; `img-src 'self' blob:`; `style-src 'self'`. `wasm-unsafe-eval` is allowed only if core runs in the webview. Ruling: it does, because a Tauri webview runs the PWA's Worker directly.
- **Gate for every task:** `make ci examples-check web-test`, and from Task 2 on `make desktop-test` (`cargo test` in `web/desktop/src-tauri` plus the desktop host's Vitest). Run `export PATH=/opt/homebrew/opt/node@24/bin:/opt/homebrew/bin:$HOME/.cargo/bin:$PATH` first.
- **Commits:** the global noreply author, ending with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Stage files by name, and never force-push.

## Review Focus

1. **A path that escapes the root.** `../x`, `/etc/hosts`, `C:\x`, `\\?\…` and a symlink inside the root that points out are each refused by every Rust command. No file outside the root is read or written. Owner: Task 2, `confine.rs` tests.
2. **A capture still being written into the watch folder.** A screenshot tool writes in chunks. The app waits until the file's size and mtime are stable for 500 ms before it prompts, and it prompts once per file. Owner: Task 3, `watch.rs` tests.
3. **A dropped file that is not an image, or a dropped folder.** A non-image is recorded as a `.bin` blob, as the CLI does. A folder is refused with a message. Owner: Task 3, `ingest.test.ts`.
4. **The project changes on disk while the app is open.** The stamp check and the "Reloaded" notice work as they do in the PWA, driven by the watcher rather than by focus. Owner: Task 2, `host-tauri.test.ts`.
5. **The tray badge with no project open, or a project that fails to load.** The badge clears and the tray tooltip says why. It never shows a stale count. Owner: Task 4.

---

### Task 1: core `capture`

**Files:**
- Create `core/capture.go` and its test, with the `wasmbridge` entry and the TS `GantryCore.capture` method, types and keys.
- Modify `docs/reference/core.md`.

**Interfaces:**
- `core.Capture(f Files, inputs []CaptureInput, opts CaptureOptions, head Head) (CaptureResult, error)`:
  - `CaptureInput{Name string; Data string}`, where `Data` is base64;
  - `CaptureOptions{Platform, Appearance, Pass, Device, App, Label, Note string}`;
  - `Head{Commit string; Dirty bool}`;
  - `CaptureResult{Files map[string]string; Blobs map[string]string; Frames []Frame; Warnings []string}`. `Files` holds the text writes (the manifest). `Blobs` holds base64 binary writes keyed by blob path.
- It runs `internal/capture.Add` against an in-memory FS with the same validation and messages. An invalid option is an error that names the problem, with the same text as the CLI's finding.
- Byte parity: for the same inputs and head, the manifest text and blob bytes equal what `gantry evidence add` writes. A Go test runs both and compares them.

- [ ] Step 1: Write the tests:
  - `TestCaptureMatchesCLI` (PNG and PDF inputs);
  - `TestCaptureValidation`;
  - `TestCaptureDedupes`;
  - the wasm round-trip in `web/core`, plus a key-drift test.
- [ ] Step 2: Run the tests. Expected: FAIL.
- [ ] Step 3: Implement.
- [ ] Step 4: Run the gate. Expected: PASS.
- [ ] Step 5: Commit `feat(core): capture, the evidence-add core for hosts`.

### Task 2: The Tauri shell, the `tauri` host, open by path and recents

**Files:**
- Create `web/desktop/`:
  - `package.json`;
  - `src-tauri/`: `Cargo.toml`, `Cargo.lock`, `build.rs`, `tauri.conf.json` and `capabilities/default.json`;
  - `src-tauri/src/`: `main.rs`, `confine.rs`, `fsops.rs`, `git.rs`, `recents.rs`, each with tests;
  - `README.md`.
- Create `web/app/src/host/tauri.ts` and `web/app/src/host/tauri-messages.ts`, with tests.
- Modify:
  - `web/pnpm-workspace.yaml`;
  - the root `Makefile` (`desktop-test`, `desktop-build`);
  - `.github/workflows/ci.yml`: a `desktop` job on ubuntu, macOS and Windows that runs `make desktop-test` and `cargo build`, plus the Linux webkit2gtk packages. Add it to the CI Gate.

**Interfaces:**
- Rust commands. Each takes `root_id: u32`, which indexes a root the user opened; the page never sends an absolute path.
  - `open_dialog() -> Option<{root_id, name}>`
  - `open_recent(path) -> {root_id, name}`, which requires the path to be in the recents list
  - `recents() -> [{path, name, opened_at}]`
  - `list(root_id) -> [path]`, which skips `.git`, `node_modules` and the build directories
  - `read_text(root_id, path)`
  - `read_head(root_id, path, n)`
  - `read_blob(root_id, path) -> bytes`
  - `stat(root_id, path) -> {mtime, size} | null`
  - `write(root_id, changes: {path: text|null}, blobs: {path: base64})`
  - `git_head(root_id) -> {commit, dirty} | null`, which runs `git rev-parse HEAD` and `git status --porcelain --untracked-files=no`, with the cwd set to the root.
- `confine(root, rel) -> Result<PathBuf>` is the single guard every command goes through. It rejects non-relative and backslash paths, then canonicalizes the parent and checks the result's prefix against the canonical root.
- `tauri` host: implements `Host`, with `kind: "tauri"` and `canWrite: true`.
  - The two-step scope goes through web/core's `selectFiles`.
  - Writes go through `checkChanges`, then `write`.
  - The page-to-core write rule applies: writes are accepted only when they equal a `core.edit` or `core.capture` result computed from the host's last `readAll`. Rust re-checks deletion and the partial-head rule.
  - The external-change path is driven by a `files-changed` event from the watcher (Task 3 adds the watcher; this task emits it on `write` completion and on an explicit refresh).
- The PWA's Open screen detects Tauri (`window.__TAURI_INTERNALS__`) and shows "Open folder…" and the recents list, both through the Rust commands.

- [ ] Step 1: Write the tests:
  - `confine.rs` (Review Focus 1, every case);
  - `fsops.rs` (atomic write; deletion refused outside `generated/`);
  - `recents.rs` (the 10 most recent, de-duplicated);
  - `host-tauri.test.ts`, with a mocked `invoke` (Review Focus 4);
  - message guard tests in both directions.
- [ ] Step 2: Run the tests. Expected: FAIL.
- [ ] Step 3: Implement.
- [ ] Step 4: Run the gate and `make desktop-test`. Expected: PASS. `cargo build` must succeed on the macOS dev machine.
- [ ] Step 5: Commit `feat(desktop): the Tauri shell, a native host, and recent checkouts`.

### Task 3: Ingesting captures by drag-and-drop or from a watch folder

**Files:**
- Create:
  - `web/desktop/src-tauri/src/watch.rs` with tests;
  - `web/app/src/components/Ingest.tsx`, the metadata prompt;
  - `web/app/src/model/ingest.ts` with tests;
  - `e2e/desktop-ingest.spec.ts`, which runs against the PWA with a stub tauri host.

**Interfaces:**
- **Drag-and-drop.** Tauri's `DragDropEvent` gives OS paths. Rust copies each dropped file's bytes in, where the user's drop is the authorization, and returns `{name, base64}` to the page. Dropped folders are refused.
- **Watch folder.**
  - Configured per project in the app's settings (stored with the recents, never in `gantry.yaml`). It is any folder the user picks through the dialog.
  - `notify` watches it. A file is ready once its size and mtime have been unchanged for 500 ms (Review Focus 2).
  - It emits `capture-ready {name, base64}` once per file path and modification.
- **The Ingest prompt** lists the files and asks for platform, appearance and optional pass from `ModelConfig`, as `select`s. On Save it calls `core.capture` with `git_head`, then the host's `write`.
  - It shows the new frame IDs and the warnings (not LFS-tracked, no git).
  - Cancel discards the files.
- **The project watcher.** `notify` on the open root emits `files-changed`, debounced at 300 ms, which drives the PWA's external-change path.

- [ ] Step 1: Write the tests:
  - `watch.rs`, covering the stability window and the once-per-file rule;
  - `ingest.test.ts`, covering op building and the non-image and folder cases (Review Focus 3);
  - the e2e test: drop two PNGs, set the metadata, save; the manifest and blobs equal the CLI's output for the same inputs, via a Go golden from Task 1.
- [ ] Step 2: Run the tests. Expected: FAIL.
- [ ] Step 3: Implement.
- [ ] Step 4: Run the gate and `make desktop-test`. Expected: PASS.
- [ ] Step 5: Commit `feat(desktop): drop or watch captures into evidence`.

### Task 4: The tray badge for blocking defects

**Files:**
- Create `web/desktop/src-tauri/src/tray.rs`, `web/app/src/model/badge.ts` and its test.

**Interfaces:**
- `blockingCount(m: ModelResult): number` counts the open defects (status not `closed` or `wontfix`) whose `severity` equals `m.config.severities[0]`. Ruling: the first severity listed is the most severe. That holds in both profiles, where it is `blocking`.
- The page calls `set_badge({count, tooltip})` after each model.
  - On macOS it sets the dock badge.
  - On Windows it sets the taskbar overlay and the tray tooltip.
  - On Linux it sets the tray icon tooltip and title.
  - A count of 0 clears it.
- With no project open, or a project that failed to load, the page calls `set_badge({count: 0, tooltip: "<reason>"})` (Review Focus 5).
- The tray menu has three items: Open Gantry, Recent (a submenu) and Quit.

- [ ] Step 1: Write the tests: `badge.test.ts` (counts, the severity ordering, wontfix and closed excluded) and `tray.rs` (formatting the tooltip text).
- [ ] Step 2: Run the tests. Expected: FAIL.
- [ ] Step 3: Implement.
- [ ] Step 4: Run the gate and `make desktop-test`. Expected: PASS.
- [ ] Step 5: Commit `feat(desktop): a tray badge for open blocking defects`.

### Task 5: Bundles with every release, and docs

**Files:**
- Create `docs/guides/desktop.md`.
- Modify:
  - `.github/workflows/release.yml`: add `desktop-bundle` jobs (`contents: read`, a matrix of macOS, Windows and Linux) that run `pnpm tauri build`, then upload the bundles as artifacts. `release` downloads them and attaches them through `.goreleaser.yaml` `extra_files`, with a checksums file. As for the vsix, check each artifact's expected name.
  - `README.md` ("Desktop" section), `docs/releasing.md`.
  - The spec: §6.8 Tauri list marked built, line 6 and §1, §7 step 7 built.

**Interfaces:**
- Bundle names: `Gantry_<version>_aarch64.dmg` and `Gantry_<version>_x64.dmg` (if both runners are available; otherwise aarch64 only), `Gantry_<version>_x64-setup.exe` (NSIS) and `Gantry_<version>_amd64.AppImage`.
- The bundles are unsigned. Code signing needs certificates the user holds, and is out of scope. The guide says how to open an unsigned build on each OS.

- [ ] Step 1: Write the test: `scripts/check-desktop-bundles.sh` asserts the expected names exist and are non-empty.
- [ ] Step 2: Run it. Expected: FAIL.
- [ ] Step 3: Implement, then write the guide.
- [ ] Step 4: Run the gate, `make desktop-build` locally (macOS) and the check. Expected: PASS. Then run actionlint.
- [ ] Step 5: Commit `feat(desktop): bundles with each release; the desktop guide`.

---

## Done means

- Every Review Focus test exists and passes.
- `make desktop-build` produces a macOS `.app` that opens `examples/reference-slice` by path, edits a defect, ingests a dropped PNG as the CLI would, and shows the blocking-defect badge.
- CI's `desktop` job is green on all three OSes.
- After merge, the release is `v0.7.0`, with the bundles attached.
- Code signing and notarization are the user's steps: certificates are needed, so they are not part of this plan.
