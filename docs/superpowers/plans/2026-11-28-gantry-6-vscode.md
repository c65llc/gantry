# Gantry Step 6: The VS Code Extension Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `web/vscode`, a VS Code extension. It brings the ledger into the editor:
- lint diagnostics as you type;
- `@ruling:` and defect-ID hovers, go-to-definition and completion in any file;
- CodeLens over the tests that rulings and defects name;
- commands to file, amend, close and add evidence;
- a webview that reuses the PWA's Ruling and Pass views.

**Architecture:**
- The extension host runs `@c65llc/gantry-core` (wasm) in a Node `worker_threads` transport, the same one `web/core`'s tests use.
- A `WorkspaceHost` reads the project through `vscode.workspace.fs` and overlays unsaved editor buffers. It follows the two-step scope in `docs/reference/core.md` exactly.
- Two new pure core functions keep every grammar in Go, so the extension never re-implements one: `refs` (references in any text) and `symbols` (a test file's declarations, with lines).
- Writes go through `core.edit`, then a `vscode.WorkspaceEdit`, so they are undoable and respect dirty buffers.
- Adding evidence needs hashing, LFS and a commit stamp. It runs the `gantry` CLI.
- The webview bundles `web/app`'s Ruling and Pass views against a `vscode` host that talks to the extension over `postMessage`.

**Tech Stack:** TypeScript, the VS Code extension API (`engines.vscode` `^1.105.0`), esbuild, `@vscode/test-electron` with Mocha for integration tests, Vitest for unit tests, `@vscode/vsce` for packaging. All sit in the existing `web/` pnpm workspace.

**Spec:** `docs/specs/2026-11-27-gantry-design.md` §6.8 (*VS Code extension*, and "the VS Code extension and the Tauri desktop app join the `web/` pnpm workspace and reuse `web/core` and `web/app`"), §7 step 6.

**Prior art:** Starboard has no extension, so this one sets the family's pattern. Keep the shape (host, core client, views) parallel to `web/app`, so the desktop app (step 7) can follow it.

## Global Constraints

- **Headers:** every new `.ts`, `.tsx`, `.css` and `.go` file starts with the AGPL SPDX header and `Copyright 2026 C65 LLC`.
- **Public repo:** nothing committed (code, fixtures, tests, docs, commit messages) may contain names from private projects, local filesystem paths or usernames.
- **Toolchain:** `web/` stays on Node 24 and the workspace pnpm, with `minimumReleaseAge: 4320`.
  - Every new dependency gets an exact pinned version that was published at least 3 days ago.
  - New dependencies are limited to `@types/vscode`, `@vscode/test-electron`, `@vscode/vsce`, `esbuild`, `mocha` and `@types/mocha`.
- **Package:** `gantry-vscode`, `"publisher": "c65llc"`, display name `Gantry`, `"license": "AGPL-3.0-only"`, `"private": true` in the workspace sense.
  - Packaged as `gantry-vscode-<version>.vsix`.
  - It activates on `workspaceContains:**/gantry.yaml`.
  - Publishing to the Marketplace is not part of this plan.
- **Core:** the extension never parses a record, ref or test file itself. Every answer comes from `core` (`scope`, `lint`, `model`, `edit`, `refs`, `symbols`, `rules`).
- **Writes:** every write is a `vscode.WorkspaceEdit` built from `core.edit`'s files, applied with `workspace.applyEdit`, then saved. Nothing writes to disk behind an open dirty buffer.
- **Lint:** a debounce of 300 ms after the last keystroke, and one core call per project at a time. History rules are reported as skipped (no git in the core), as the PWA does.
- **Diagnostics:** each diagnostic's `code` is `{value: rule, target: docs URL}`, where the URL is the finding's `docs`. Severity maps error to Error, warning to Warning and info to Information.
- **Gate for every task:** `make ci examples-check web-test`. From Task 1 on, `web-test` also runs the extension's Vitest. `make vscode-test` runs the integration tests under `@vscode/test-electron`, through `xvfb-run` on Linux CI. Set `export PATH=/opt/homebrew/opt/node@24/bin:/opt/homebrew/bin:$PATH` first.
- **Commits:** the global noreply author, ending with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **An unsaved buffer.** Diagnostics follow the editor's text, not the file on disk. Closing the buffer without saving returns them to the disk state. Owner: Task 1, `diagnostics.test.ts` (integration).
2. **A workspace with two Gantry projects, or a project in a subfolder.** Each `gantry.yaml` gets its own core session. A file belongs to the nearest project above it, and a file outside every project gets nothing. Owner: Task 1, `multiroot.test.ts`.
3. **A reference in a language VS Code knows nothing about** (`.swift` or `.kt` without extensions installed). Hover and go-to-definition still work in a comment, because the provider is registered for `{scheme: "file"}` with no language filter. Owner: Task 2, `refs-anylang.test.ts`.
4. **A write while the target record is open and dirty.** "Close defect" on a defect file with unsaved edits applies the change to the buffer, never to the disk underneath it. Owner: Task 4, `commands.test.ts`.
5. **No `gantry` binary on PATH.** "Add evidence" explains that it needs the CLI and links the install docs. It never spawns a shell command built from user input; it runs `execFile` with an argument array. Owner: Task 4, `evidence.test.ts`.

---

### Task 1: Core `refs` and `symbols`, the extension scaffold and live diagnostics

**Files:**
- Create:
  - `core/refs.go` and `core/symbols.go`, with tests;
  - a `wasmbridge` entry for each, and the TS `GantryCore.refs`/`symbols` methods, types and keys;
  - `web/vscode/` containing `package.json`, `tsconfig.json`, `esbuild.mjs`, `src/extension.ts`, `src/host.ts`, `src/projects.ts`, `src/diagnostics.ts` and `src/core.ts`, plus `test/unit/*.test.ts`, `test/integration/{runTest.ts,suite/*.test.ts}` and `test/fixtures/` (built from `examples/`);
  - `.vscodeignore` and `README.md`.
- Modify:
  - `web/pnpm-workspace.yaml`;
  - the root `Makefile`, with `vscode-test` added and `web-test` including the unit tests;
  - `.github/workflows/ci.yml`, with a `vscode` job: Linux, `xvfb-run`, `make vscode-test`, and the job added to the CI Gate's `needs`;
  - `docs/reference/core.md`, for the two new functions.

**Interfaces:**
- `core.Refs(text string, defectPrefix string) []core.Ref`, with `Ref{Kind, ID, Fragment string; Offset, Length int}`.
  - Offsets are UTF-16 code units, so the editor can use them directly. Convert from `internal/refs`' byte offsets.
  - JSON shape: `{kind, id, fragment, offset, length}`.
- `core.Symbols(path string, text string, platform string) []core.Symbol`, with `Symbol{Name string; Line int}`.
  - `Line` is 0-based, and the name is the fully scoped symbol as an assertion names it.
  - It uses the `internal/symbols` matcher for the platform's language. Add a `Declarations(path, text)` function that returns positions; keep `Build` unchanged.
  - An unknown platform returns `[]`.
- `WorkspaceHost(root: vscode.Uri)`:
  - `readAll()` follows the two-step scope, and skips `.git` and `node_modules`, as the PWA does.
  - `overlay(path, text | null)` sets or clears an unsaved buffer.
- `Projects` finds each `gantry.yaml` (through `workspace.findFiles`, excluding `**/node_modules/**`) and owns one core client per project. `projectFor(uri)` returns the nearest one above the file.
- `Diagnostics` re-lints a project on open, change (debounced), save, close and file create/delete. It publishes one `DiagnosticCollection` named `gantry`, and each finding carries `code.target` pointing at its rule page.

- [ ] **Step 1: Write the tests.**
  - Go:
    - `TestRefsUTF16Offsets`: a ref after an emoji gets a UTF-16 offset, not a byte offset.
    - `TestSymbolsLines`: Swift, Kotlin, TS and C# fixtures give the names and lines that `symbols.Build` indexes for the same files.
  - TS: core tests for `refs` and `symbols` through wasm, plus key-drift tests.
  - Unit: `projects.test.ts` (nearest-project lookup) and `host.test.ts` (overlay, two-step scope, skips).
  - Integration:
    - `diagnostics.test.ts` (Review Focus 1): open a ruling and blank its cell in the buffer; a `ruling-cell-empty`-class finding appears within 2 s. Revert and it clears.
    - `multiroot.test.ts` (Review Focus 2).
- [ ] **Step 2:** Run `go test ./core/...`, `pnpm -C web -F gantry-vscode test` and `make vscode-test`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the gate and `make vscode-test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(vscode): the extension, core refs/symbols, and lint as you type`.

### Task 2: Refs everywhere: hover, go-to-definition and completion

**Files:**
- Create `web/vscode/src/refs.ts`, `test/unit/refs.test.ts` and `test/integration/suite/{refs,refs-anylang}.test.ts`.

**Interfaces:**
- **Registration:** the providers register for `{scheme: "file"}` and `{scheme: "untitled"}` with no language filter (Review Focus 3). Each call runs `core.refs(document.getText(), project.defectPrefix)` and caches the result per document version.
- **Hover** shows a Markdown card for the record:
  - a ruling: noun, status, its cell for the file's platform if one can be inferred from the project's platform globs, else every cell, plus its open defects;
  - a defect: title, status, severity, class and rulings;
  - a pass: title and date;
  - a frame: platform/appearance and state.

  The card ends with "Open in Gantry", which opens the webview (Task 5), and "Open file". The card's Markdown is built from model fields, with `isTrusted` false and `supportHtml` false.
- **Go-to-definition** goes to the record file, at its front matter's first line. For a fragment, it goes to that heading if it is found.
- **Completion:**
  - after `@ruling:`, `@defect:`, `@pass:` or `@evidence:`, the IDs of that kind, with the noun or title as the detail;
  - after the defect prefix (for example `D-`), the defect IDs;
  - nothing anywhere else.
- **Dangling refs** carry no editor diagnostics in non-record files. Lint owns records, and code files are not linted.

- [ ] **Step 1: Write the tests.**
  - Unit: completion-context detection (the trigger text before the cursor) and hover Markdown escaping, where a hostile noun with `[x](command:...)` renders as text.
  - Integration:
    - `refs.test.ts` covers hover, definition and completion in a `.ts` test file and in a Markdown record.
    - `refs-anylang.test.ts` (Review Focus 3) checks hover in a `.swift` file's comment with no Swift extension installed.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the gate and `make vscode-test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(vscode): hover, go-to-definition and completion for refs in any file`.

### Task 3: CodeLens over named tests

**Files:**
- Create `web/vscode/src/lens.ts` and `test/integration/suite/lens.test.ts`.

**Interfaces:**
- **Which files get lenses.** A file gets them only if it matches a platform's test globs (`ModelConfig` must expose each platform's test globs). If it does not, add `testGlobs: {platform: string[]}` to `core.ModelConfig`, its TS types and keys, with Go and TS tests.
- **Where each lens goes.** `core.symbols(path, text, platform)` gives the declarations. A lens goes over each declaration that a ruling assertion names (`assertion.kind`, platform and `ref` equal to the symbol), or that a defect owe names (`assertion:<kind>:<platform>:<symbol>`).
- **What a lens says.** The text is "guards @ruling:<id>" and/or "closes <D-id>", joined with " · ". Clicking a part opens that record.
- **When lenses refresh.** They refresh on model change and on document change, debounced.

- [ ] **Step 1: Write the test.** `lens.test.ts` uses a fixture whose ruling asserts `ui-test:web:<Suite>.<test>` and whose defect owes another. It checks:
  - both lenses appear, with exact titles, on the right lines;
  - renaming the test in the buffer removes the lens.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the gate and `make vscode-test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(vscode): CodeLens over the tests rulings and defects name`.

### Task 4: Commands for new defect, amend, close and add evidence

**Files:**
- Create `web/vscode/src/commands.ts`, `src/evidence.ts` and `test/integration/suite/{commands,evidence}.test.ts`.

**Interfaces:**
- **Command IDs and titles.** `gantry.newDefect`, `gantry.amendRuling`, `gantry.closeDefect` and `gantry.addEvidence`, all in the "Gantry" category.
  - Close and amend are also offered as context-menu items on a record file, and as CodeLens/hover actions where they apply.
- **The flows.**
  - Each command runs a sequence of `showQuickPick`/`showInputBox` steps that collects exactly the fields of its `core.EditOp`: new-defect, amend (including `evidence`) or close.
  - Before applying, it shows the preview diff (`vscode.diff` of a virtual document against the current file) together with core's diagnostics for the changed files. Close refuses while `defect-closed-owing` or `owes-unresolved` remains, as the PWA does.
  - Applying uses a `WorkspaceEdit`, then `save()` (Review Focus 4).
- **`gantry.addEvidence`.**
  - It takes the image from the explorer context menu or a file picker, then asks for platform, appearance and optional pass from the model's config.
  - It runs `execFile(gantryPath, ["evidence", "add", file, "--platform", p, "--appearance", a, ...])`, with `cwd` set to the project root. `gantryPath` comes from the setting `gantry.cliPath`, default `gantry`.
  - If it is missing it shows the install message (Review Focus 5). Any other failure shows stderr, then re-lints.
- **Settings:** `gantry.cliPath` (string) and `gantry.lint.debounceMs` (number, default 300).

- [ ] **Step 1: Write the tests.**
  - `commands.test.ts` (Review Focus 4):
    - New defect produces a file byte-identical to the Go golden from step 5 (`web/app/test/fixtures/defect-new-golden.json`).
    - Close on a dirty defect buffer changes the buffer, while the disk stays unchanged until the save.
    - An owing close is refused.
  - `evidence.test.ts` (Review Focus 5):
    - With a fake `cliPath` pointing at a stub script, it checks the exact argv.
    - With a missing path, it checks the message.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the gate and `make vscode-test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(vscode): file, amend, close and add evidence from the editor`.

### Task 5: The webview, with the PWA's Ruling and Pass views

**Files:**
- Create:
  - `web/vscode/src/panel.ts`;
  - `web/app/src/host/vscode.ts`, a `Host` over `postMessage`;
  - `web/app/src/embed.tsx`, an entry point that mounts the Ruling or Pass view for one record without the shell's Open screen;
  - a `vite.config.embed.ts` build target emitting `dist-embed/`, copied into the extension at package time;
  - `test/integration/suite/panel.test.ts`.

**Interfaces:**
- **The command.** `gantry.open` (`Gantry: Open Record`) opens a `WebviewPanel` titled with the record ID. Its HTML loads the embed bundle with a strict CSP:
  - `default-src 'none'`;
  - `script-src`, `style-src`, `img-src` and `font-src` limited to `${webview.cspSource}`, plus `blob:` for images;
  - `wasm-unsafe-eval` for core.
  - The bundle is given `localResourceRoots` limited to the extension's `dist-embed/` and the project root.
- **The `vscode` host.** It forwards `readAll`, `readBlob`, `stat` and `write` to the extension:
  - Reads come from the `WorkspaceHost` overlay.
  - Writes go through the same `WorkspaceEdit` path as Task 4.
  - Blobs travel as `Uint8Array`.
  - Messages are typed and validated on both sides: an unknown `type` or a path that is not project-relative is rejected.
- **Changes.** When the extension's model changes, it posts `reload`, and the view re-reads (the PWA's external-change path).

- [ ] **Step 1: Write the tests.**
  - `panel.test.ts`:
    - Open a ruling; the webview reports, through a test-only message, that the view rendered the ruling's noun.
    - An amend from the webview lands in the workspace buffer.
  - A unit test of the message validation in both directions.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the gate and `make vscode-test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(vscode): the ruling and pass views in a webview`.

### Task 6: Packaging, release and docs

**Files:**
- Create `docs/guides/vscode.md`.
- Modify:
  - `web/vscode/README.md` (the Marketplace-style readme);
  - `.github/workflows/release.yml`: build `gantry-vscode-<version>.vsix` with `vsce package --no-dependencies` and attach it to the release, alongside the GoReleaser assets, with its SHA-256 in a separate `gantry-vscode.sha256`;
  - `README.md` (an "Editor" section);
  - the spec: §6.8 VS Code list marked built, line 6, §7 step 6 marked built.

**Interfaces:**
- `make vscode-package` produces `web/vscode/gantry-vscode-<version>.vsix`, where `<version>` comes from the git tag (or `0.0.0-dev`).
- The release job runs it after GoReleaser and uploads with `gh release upload`. The release is immutable once published, so the upload must happen before GoReleaser publishes the draft. Check `release.yml`'s order and make the vsix part of the same draft.

- [ ] **Step 1: Write the test.** A CI-only check, `scripts/check-vsix.sh`, unzips the vsix and asserts three things:
  - `extension/dist/extension.js` exists;
  - `dist-embed/` is present;
  - no `node_modules` or source maps are inside.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. Write the guide: install from the vsix, the features, the settings, and that adding evidence needs the CLI.
- [ ] **Step 4:** Run the gate, `make vscode-test` and `make vscode-package`, then the check. Expected: PASS.
- [ ] **Step 5:** Commit `feat(vscode): package the extension with each release; the editor guide`.

---

## Done means

- Every Review Focus test exists and passes.
- In the Extension Development Host, opening `examples/reference-slice` shows:
  - diagnostics as you type;
  - hovers on `@ruling:` refs in a `.ts` file;
  - CodeLens over a named test;
  - New defect writing the same bytes as the CLI;
  - the Ruling webview rendering.
- `make ci examples-check web-test vscode-test` passes, and CI is green on the PR, including the `vscode` job.
- After merge, the release is `v0.6.0`, with `gantry-vscode-0.6.0.vsix` attached.
- Marketplace publishing is the user's step (a publisher account and a token), and is not part of this plan.
