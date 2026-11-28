# Gantry Public Core and WebAssembly — Implementation Plan (step 2 of §7)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A public, pure Go API (`core/`) over a project given as a map of files, compiled to WebAssembly and wrapped as the TypeScript package `@c65llc/gantry-core`, with tests proving it gives the same answers as the `gantry` CLI.

**Architecture:** Starboard's architecture, piece for piece (`github.com/c65llc/starboard`: `core/`, `internal/wasmbridge`, `cmd/starboard-wasm`, `web/core`). `core` loads a `Files` map into the existing `project.MemFS` and calls the same internal packages the CLI does. The lint-option assembly (generated pages, baseline, test-symbol index) moves into one shared package, so the CLI and `core` cannot drift. A JSON bridge exposes each core function to JavaScript, and `web/core` runs the wasm in a module Worker behind a typed, promise-based client.

**Tech Stack:**
- Go 1.27 (`GOOS=js GOARCH=wasm` for the bundle);
- TypeScript 6, Vite 8, Vitest 5 in a pnpm workspace under `web/`;
- Node 24 (`engines: ">=24 <25"`), with pnpm pinned through `packageManager` and run by corepack.

**Spec:** `docs/specs/2026-11-27-gantry-design.md`: §6.8 (Architecture of the later surfaces) and §7 step 2. Read both before starting.

**Reference implementation:** Starboard. Clone it read-only (`git clone --depth 1 https://github.com/c65llc/starboard /tmp/starboard-ref`) and read:
- `core/core.go`, `core/scope.go`, `core/edit.go`, `core/cli_test.go`;
- `internal/wasmbridge/`, `cmd/starboard-wasm/main.go`;
- `web/core/`, `web/package.json`, `web/pnpm-workspace.yaml`, `web/tsconfig.base.json`, `web/eslint.config.js`;
- the `wasm`, `wasm-vet`, `web-install` and `web-test` Makefile targets, and the `web` job of `.github/workflows/ci.yml`.

Copy patterns from it, renaming `starboard` to `gantry` and `Starboard` to `Gantry`.

## Global Constraints

- **Purity:** `core/` never touches the OS. Extend `internal/archtest` so `core/` and `cmd/gantry-wasm/` may not import `os` or `os/exec` (Starboard's `TestNoOSImports`, plus its existence guard). The allowlist stays `internal/osfs` and `internal/hostexec`.
- **JSON contract:**
  - every core result marshals to lowerCamelCase field names;
  - lists and maps are never `null` (empty is `[]`/`{}`);
  - field names are API: the wasm bundle and `web/core/src/types.ts` depend on them.
- **Files:** `core.Files` is `map[string]string`, keyed by project-relative slash path. A key that is absolute, contains `..`, a backslash, a colon or a NUL gives `ErrInvalidPath`. No `gantry.yaml` gives `ErrNoProject`.
- **Parity:** for the same files, `core.Lint`, `core.Format` and `core.Generate` give the same findings, tally and outputs as `gantry lint --json`, `gantry fmt` and `gantry generate`. History rules need git: `core.Lint` runs them only when the caller passes base files, exactly as the CLI does with `--base`.
- **Bridge:** `globalThis.__gantry` holds one function per name in `wasmbridge.Names`. Each takes one JSON string and returns one JSON envelope: `{"ok":true,"value":…}` or `{"ok":false,"error":"<fn>: <message>"}`. A panic becomes `"<fn>: internal error: …"`, never a crash.
- **Size budget:** `gantry.wasm` is at most 10 MB raw and 2 MB with brotli (Starboard's brotli gate; the raw limit is raised from Starboard's 8 MB because Gantry's bundle is 9.07 MB raw, 1.72 MB brotli).
- **Web workspace:**
  - `web/package.json` copies Starboard's `packageManager` (`pnpm@12.23.0+sha512…`, exact string) and `engines`;
  - `web/pnpm-workspace.yaml` has `minimumReleaseAge: 4320`;
  - every dependency is pinned to an exact version, as in Starboard;
  - `@c65llc/gantry-core` is `"private": true` and not published to npm.
- **Licensing:** every new Go, TS, YAML and Make file carries the two-line SPDX header (`AGPL-3.0-only`, `Copyright 2026 C65 LLC`). `make spdx` must cover `.ts` under `web/`.
- **Gates:** `make ci` stays green, with each Go package at 95% coverage or more. The new `make web-test` runs lint, build and tests for `web/`, and CI gets a `web` job running it. CI's `ci-gate` job must include `web`.
- **Local toolchain:** Node 26 is installed, so install Node 24 for this repo: `brew install node@24`, then `export PATH=/opt/homebrew/opt/node@24/bin:/opt/homebrew/bin:$PATH`. Run `corepack enable` once.

## Review Focus

1. **A project whose `gantry.yaml` does not parse.** `core.Lint` returns the same findings (`yaml-syntax` or `config-invalid`) as the CLI, with a nil error. `Format` and `Generate` return empty results, not errors. → Task 3, `TestLintUnreadableConfig`.
2. **A `Files` key a host could plausibly send:** a leading `./`, a trailing slash, backslashes on Windows, a `..` segment. Each invalid one is `ErrInvalidPath` naming the key, and nothing panics. → Task 2, `TestFilesRejectsBadPaths`.
3. **A host that sends files outside `Scope`'s list** (for example `node_modules/` or evidence blobs). They're ignored, and the result equals linting with only the scoped files. → Task 3, `TestLintIgnoresUnscopedFiles`.
4. **An Edit op that fails halfway in a batch** (the second of two ops names an unknown defect). The whole batch fails, and no partial file set comes back. → Task 5, `TestEditAtomicOnError`.
5. **The worker crashing or hanging** (a bad wasm URL, a panic in a call). The client rejects the call with `GantryCrashError` and replaces the worker on the next call. → Task 7, client tests copied from Starboard's `client.test.ts`.

---

## File Structure

```
core/
  core.go          # Files, errors, load(); Lint, Format, Generate
  scope.go         # Scope
  model.go         # Model, Query, Rules
  edit.go          # Edit and its ops
  core_test.go  scope_test.go  model_test.go  edit_test.go  cli_test.go (parity)
internal/lintrun/lintrun.go       # the lint.Options assembly the CLI and core share
internal/wasmbridge/bridge.go     # Names, Call, the JSON envelope
cmd/gantry-wasm/main.go           # js glue; build tag js && wasm
web/
  package.json  pnpm-workspace.yaml  pnpm-lock.yaml  tsconfig.base.json  eslint.config.js
  core/package.json  tsconfig.json  tsconfig.build.json  vitest.config.ts
  core/src/{index,client,protocol,serve,worker,types}.ts
  core/test/{core,client,serve}.test.ts  keys.ts  node-transport.ts  node-worker.ts  empty-module.ts
Makefile                          # + wasm, wasm-vet, web-install, web-test
.github/workflows/ci.yml          # + web job, in ci-gate's needs
docs/reference/core.md            # the core API and the bridge, for hosts
```

---

### Task 1: Shared lint-option assembly

**Files:**
- Create: `internal/lintrun/lintrun.go`, `internal/lintrun/lintrun_test.go`
- Modify: `internal/cli/commands.go` (lint and update-baseline use it; delete `testGlobs` there)

**Interfaces:**
- Produces:
  - `func lintrun.TestGlobs(cfg *config.Config) map[string][]string`. It is moved from `cli.testGlobs`; `core` is added when `cfg.Core != nil`.
  - `func lintrun.Options(p *project.Project, fsys fs.FS, strict bool) (lint.Options, error)`. It fills:
    - `Strict`;
    - `Generated = generate.All(p)`, only when the load had no error-severity diagnostics (the CLI's current rule; keep it);
    - `Baseline` from `baseline.Load(fsys)`;
    - `Symbols` from `symbols.Build(fsys, TestGlobs(p.Config))`.

    It returns the first error from baseline or symbols, unwrapped.
  - The history fields (`Base`, `Ancestor`, `BaseRequested`, `BaseEmpty`) stay the caller's job.

- [ ] **Step 1:** Write `TestOptionsMatchesTheCLIsAssembly`. Load `examples/reference-slice` from `os.DirFS` and assert that `Generated` has the 7 generated paths, that `Symbols["ios"]` contains `TabBarIOSTests.testPlacesLeadsAndTheDestinationsAreInOrder` (read the example's test file for an exact symbol), and that `Strict` is passed through. Write `TestOptionsBadBaseline`: a MemFS with `.gantry/lint.baseline.json` = `{` gives an error.
- [ ] **Step 2:** Run `go test ./internal/lintrun/`. Expected: FAIL (no package).
- [ ] **Step 3:** Implement. Rewire the CLI's lint and update-baseline paths to call `lintrun.Options`. There is no behavior change: every existing CLI test and txtar must pass unmodified.
- [ ] **Step 4:** Run `make ci examples-check`. Expected: PASS.
- [ ] **Step 5:** Commit `refactor(lint): one assembly of lint options for the CLI and the core`.

---

### Task 2: `core` skeleton: Files, errors and loading

**Files:**
- Create: `core/core.go`, `core/core_test.go`
- Modify: `internal/archtest/archtest_test.go` (add `core/` and `cmd/gantry-wasm/` to the no-OS check, with the existence guard; `cmd/gantry-wasm/main.go` doesn't exist until Task 6, so add that path's guard in Task 6)

**Interfaces:**
- Produces:
  - `type core.Files map[string]string`
  - Errors:
    - `core.ErrNoProject` (= `project.ErrNoProject`);
    - `ErrInvalidPath` (message `file name must be a project-relative path written with /`);
    - `ErrNotLoaded` (message `the project has load errors; fix the errors lint reports, then retry`);
    - `ErrUnknownRecord` (message `unknown record`).
  - Unexported `load(f Files) (project.MemFS, *project.Project, []diag.Diagnostic, error)`. It validates every key, building the MemFS that `project.Load` reads, and wraps a bad key as `fmt.Errorf("%w: %q", ErrInvalidPath, key)`. Behave like Starboard's `load`/`loadClean`. Also `loadClean`, which returns `ErrNotLoaded` on any error-severity load diagnostic.

- [ ] **Step 1:** Write the tests:
  - `TestFilesRejectsBadPaths` (Review Focus 2) is a table over `/abs`, `a/../b`, `a\b`, `C:x`, `./a`, `a/`, and `""`. Each gives `errors.Is(err, ErrInvalidPath)`, and the message contains the key.
  - `TestNoProject`: `Files{"README.md": "x"}` gives `ErrNoProject`.
  - `TestLoadMinimal` loads `examples/minimal` into `Files` through a helper `readDir(t, dir) Files`. It loads with zero error diagnostics.
- [ ] **Step 2:** Run `go test ./core/`. Expected: FAIL.
- [ ] **Step 3:** Implement. Extend archtest.
- [ ] **Step 4:** Run `go test ./core/ ./internal/archtest/`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(core): the public core's project loading`.

---

### Task 3: `core.Lint`, `Format`, `Generate`, `Scope`, plus CLI parity

**Files:**
- Create: `core/scope.go`, `core/scope_test.go`, `core/cli_test.go`
- Modify: `core/core.go`, `core/core_test.go`

**Interfaces:**
- Consumes: `lintrun.Options` (Task 1), `load` (Task 2).
- Produces:
  - `type LintOptions struct{ Strict bool; Base Files; Ancestor Files }`, with JSON `strict`, `base`, `ancestor`. A nil `Base` means no history: those rules are skipped with "no --base". A non-nil `Base` with no `gantry.yaml` means `BaseEmpty`. `Ancestor` nil means none.
  - `type LintResult struct{ Diagnostics []diag.Diagnostic; Tally []diag.TallyRow; Errors, Warnings, Infos int; Passed bool }`, with JSON `diagnostics`, `tally`, `errors`, `warnings`, `infos`, `passed`. `Passed` is true when there are no errors and, under `Strict`, no warnings.
  - `func Lint(f Files, opts LintOptions) (LintResult, error)`. A `gantry.yaml` that doesn't parse is a finding (nil error), as in the CLI.
  - `func Format(f Files) (map[string]string, error)`: the files `gantry fmt` would rewrite, in canonical form. Files already canonical are left out, and so are files that fail to parse. When `gantry.yaml` doesn't parse, the result is empty.
  - `type GenerateResult struct{ Write map[string]string; Remove []string }`, with JSON `write`, `remove`.
  - `func Generate(f Files) (GenerateResult, error)`. `Write` holds every generated file whose content differs from what's in `f` or is missing. `Remove` holds orphans, sorted. It returns `ErrNotLoaded` if the project has load errors (generating from a partial project would drop pages).
  - `type ScopeResult struct{ Content string; Read []string }`, with JSON `content`, `read`.
  - `func Scope(f Files) (ScopeResult, error)`. `f` is a folder as a host lists it: `gantry.yaml` with contents, and every other path present (contents optional). `Read` is the sorted list of paths the host must read in full:
    - `gantry.yaml`;
    - `.gantry/lint.baseline.json` if present;
    - `.gitattributes` if present;
    - every path under the content root except `<content>/evidence/blobs/**`;
    - every path matching a configured test glob (`lintrun.TestGlobs`, doublestar semantics);
    - `starboard.yaml` and its screens registry if present;
    - `airframe.yaml` if present.

    A `gantry.yaml` that doesn't parse gives the default content root `docs/design`.

- [ ] **Step 1:** Write the tests:
  - `TestLintUnreadableConfig` (Review Focus 1): `gantry.yaml` = `version: [` gives a nil error, a `config-invalid` or `yaml-syntax` finding, and `Passed == false`.
  - `TestLintIgnoresUnscopedFiles` (Review Focus 3): lint `examples/minimal` with and without extra `node_modules/x/a.md` and `docs/design/evidence/blobs/ab/cd.png` (binary bytes). The results are deep-equal.
  - `TestLintStrict`: a warning-only project gives `Passed == true` without strict and `false` with it.
  - `TestLintHistoryNeedsBase`: without `Base`, the 5 history tally rows say `Skipped == "no --base"`. With `Base` equal to the head files they run and find nothing.
  - `TestGenerateWritesAndRemoves`: a stale ledger is in `Write`, an orphan `generated/x.md` is in `Remove`, and a current project gives empty `Write` and `Remove` (non-nil, as JSON `{}`/`[]`).
  - `TestScope`:
    - a listing with `gantry.yaml`, `docs/design/rulings/a.md`, `docs/design/evidence/blobs/x.png`, `tests/ios/A.swift` (an ios glob) and `src/unrelated.go` gives exactly `Read == ["docs/design/rulings/a.md", "gantry.yaml", "tests/ios/A.swift"]`, with no blob and no unrelated file;
    - an unparseable config gives `Content == "docs/design"`.
  - `TestJSONHasNoNulls`: marshal every result type from an empty project and assert the JSON has no `null`.
  - `cli_test.go`, `TestLintMatchesCLI`, for each of `examples/minimal`, `examples/reference-slice` and a deliberately broken copy (one blank cell, one unresolved ref):
    - run the real CLI in-process (`cli.Run([]string{"--dir", dir, "lint", "--json"}, …)`) and decode its JSON;
    - read only the `Scope` paths into `Files`;
    - assert `core.Lint` gives deep-equal `diagnostics`, `tally` and counts.

    `TestFormatMatchesCLI` and `TestGenerateMatchesCLI` do the same against `gantry fmt` and `gantry generate` in a temp copy, comparing the written bytes.
- [ ] **Step 2:** Run `go test ./core/`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `go test ./core/ && make ci`. Expected: PASS, with core at 95% coverage or more.
- [ ] **Step 5:** Commit `feat(core): lint, format, generate and scope, matching the CLI`.

---

### Task 4: `core.Model`, `Query`, `Rules`

**Files:**
- Create: `core/model.go`, `core/model_test.go`

**Interfaces:**
- Produces:
  - `type Model struct`, the read view the UIs render. JSON keys:
    - `config`: `{content, platforms []string (PlatformOrder), core bool, apps, appearances, severities, classes (ClassOrder), owners, requiredRulingFields, defectPrefix}`;
    - `rulings`: `[]Ruling`, each `{id, noun, status, supersededBy, owner, apps, cells map[platform]{default, apps map}, fields map[string]any, assertions [{kind, ref, platform}], refs, amendments [{date, pass, by, summary, change, replaces{ruling, pass, section, none}, assertions, evidence}], body, file}`, sorted by noun then id;
    - `defects`: `[]Defect`, each `{id, title, platforms, apps, rulings, severity, class, status, legacyDuplicateOf, wontfixReason, frames, issue, owes [{kind, assertion?, primer?, gate?, amendment?}], body, file}`, sorted with `records.CompareDefectIDs`;
    - `passes` and `primers` (with `lines`);
    - `frames`: the manifest frames;
    - `citedBy`: `map[recordRef][]recordRef`, where a recordRef is `"ruling:<id>"`, `"defect:<id>"` or `"pass:<id>"`, built with `query.CitedBy`;
    - `loadErrors`: the count of error-severity load findings, so a UI can say "fix lint first".

    Every list and map is non-nil.
  - `func Model(f Files) (Model, error)`. A partially loaded project still returns what loaded. Only `ErrInvalidPath` and `ErrNoProject` are errors.
  - `func Query(f Files, expr string) ([]any, error)` is `query.Run`'s result. A bad expression is an error wrapping the query package's message.
  - `type RuleInfo struct{ ID, Rung, Kind, Default, Summary, Docs string }` (JSON lowerCamelCase).
  - `func Rules() []RuleInfo`: exactly `lint.Rules()`, in `gantry rules` order (rung, then ID). The CLI-only findings in `lint.CLIFindings` are left out, as `gantry rules` leaves them out.

- [ ] **Step 1:** Write the tests:
  - `TestModelReferenceSlice`: `examples/reference-slice` gives 3 rulings sorted by noun, the `mobile-tab-bar` cells for all 5 platforms, the defect `D-042` closed with its owe, and `citedBy["defect:D-042"]` including the ios primer.
  - `TestModelEmptyProject`: just `gantry.yaml` gives an all-empty, non-nil model, with no `null` in the JSON.
  - `TestModelPartialLoad`: one ruling with broken front matter gives that ruling absent and `loadErrors >= 1`, while the others are present.
  - `TestQueryMatchesCLI`: `defects status=closed` gives the same IDs as `gantry query`.
  - `TestRulesMatchesCLI`: same IDs and order as `gantry rules --json`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. Map from `records` types to the `core` types explicitly. Don't marshal `records` structs directly, because their field names aren't API.
- [ ] **Step 4:** Run `go test ./core/`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(core): the read model, query and rules for hosts`.

---

### Task 5: `core.Edit`

**Files:**
- Create: `core/edit.go`, `core/edit_test.go`

**Interfaces:**
- Consumes: `scaffold.NewRuling`, `NewDefect`, `NewPass`, `Amend`, `Close`, `ParseOwe`, `ParseAssertion`, `ParseReplaces`; `format.File`.
- Produces:
  - `type EditOp struct`, with JSON `op` plus fields per op:

    | `op` | Fields |
    |---|---|
    | `new-ruling` | `id`, `noun` |
    | `new-defect` | `title`, `class`, `severity`, `rulings`, `platforms`, `apps`, `frames` |
    | `new-pass` | `slug`, `title`, `date` |
    | `amend` | `ruling`, `summary`, `replaces` (the CLI's string grammar: `none` or `ruling:pass:section`), `change`, `by`, `pass`, `date`, `assertions []string` (CLI grammar) |
    | `close` | `defect`, `owes []string` (CLI grammar) |

    The host always passes `date`: core reads no clock.
  - `type EditResult struct{ Files map[string]string; Created []string; Diagnostics []diag.Diagnostic }`. `Files` holds every changed or new file's full new content. `Created` holds the new record IDs in op order. `Diagnostics` holds the lint findings whose File is one of the changed files, from a lint of the edited project.
  - `func Edit(f Files, ops []EditOp) (EditResult, error)` applies the ops in order, each seeing the previous ones' results. Any op error fails the whole call with a nil result, wrapping `op <i> (<op>): <message>`. That error includes `ErrUnknownRecord` for an amend or close of a missing record, and a bad `op` name.

- [ ] **Step 1:** Write the tests:
  - `TestEditNewDefectThenClose`: a two-op batch (new-defect, then close it with `assertion:ui-test:ios:T.a`) gives one file, `Created == ["D-0001"]` (minimal width 4), and the file has `status: closed`.
  - `TestEditAtomicOnError` (Review Focus 4): `[new-ruling ok, close "D-9999"]` gives an error wrapping `ErrUnknownRecord` and mentioning `op 1 (close)`, and the result is the zero value.
  - `TestEditMatchesCLI`: the same amend through `cli.Run(... "amend" ...)` in a temp copy and through `core.Edit` gives byte-identical files. Pass `core.Edit` today's date (`time.Now().Format("2006-01-02")`), the date the CLI stamps. Don't add a date flag to the CLI.
  - `TestEditReportsTouchedFindings`: closing an `unseen` defect with only a primer owe gives `defect-closed-owing` in `Diagnostics`.
  - `TestEditUnknownOp`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement on an in-memory copy of `f`.
- [ ] **Step 4:** Run `go test ./core/ && make ci`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(core): edit records through the same scaffolding as the CLI`.

---

### Task 6: The bridge and `cmd/gantry-wasm`

**Files:**
- Create: `internal/wasmbridge/bridge.go`, `internal/wasmbridge/bridge_test.go`, `cmd/gantry-wasm/main.go`
- Modify: `internal/archtest/archtest_test.go` (the existence guard for `cmd/gantry-wasm/main.go`), `Makefile`, `.gitignore`

**Interfaces:**
- Produces:
  - `var wasmbridge.Names = []string{"scope", "lint", "format", "generate", "model", "query", "edit", "rules"}`
  - The JSON arguments:

    | Function | Argument |
    |---|---|
    | `scope`, `format`, `generate`, `model` | `{files}` |
    | `lint` | `{files, strict, base?, ancestor?}` |
    | `query` | `{files, expr}` |
    | `edit` | `{files, ops}` |
    | `rules` | `{}` |

  - `func wasmbridge.Call(fn, arg string) string`, with the envelope from Global Constraints. An unknown name gives `unknown function "<fn>"`. Bad JSON gives `<fn>: …` from `decode`, which disallows unknown fields as Starboard's does.
  - `cmd/gantry-wasm/main.go` sets `globalThis.__gantry` (Starboard's main.go, renamed).
  - Make targets:
    - `wasm` builds `web/core/dist/gantry.wasm` (`-trimpath -ldflags="-s -w"`) and copies `wasm_exec.js` from `$(go env GOROOT)/lib/wasm/`;
    - `wasm-vet` runs `GOOS=js GOARCH=wasm go vet ./cmd/gantry-wasm/...` and is added to `ci`.
  - `.gitignore` gets `web/core/dist/`, `web/**/node_modules/` and `bin/`.

- [ ] **Step 1:** Write the tests:
  - `TestCallEveryName`: each name with a minimal valid argument (`examples/minimal` files) gives `"ok":true`.
  - `TestCallUnknown`.
  - `TestCallBadJSON`: `"{"` gives `"ok":false` and an error starting with `lint: `.
  - `TestCallUnknownField`.
  - `TestCallPanicIsInternalError`: temporarily register a panicking func through an unexported test hook; the output contains `internal error`.
  - `TestNamesMatchFuncs`: every name has a func, and vice versa.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make ci wasm && ls -la web/core/dist/`. Expected: PASS, with `gantry.wasm` and `wasm_exec.js` present.
- [ ] **Step 5:** Commit `feat(wasm): the core as WebAssembly behind a JSON bridge`.

---

### Task 7: `web/` workspace and `@c65llc/gantry-core`

**Files:**
- Create: everything under `web/` in the File Structure, `docs/reference/core.md`
- Modify: `Makefile` (`web-install`, `web-test`), `.github/workflows/ci.yml` (a `web` job like Starboard's, without the Playwright/e2e steps since there is no app yet; added to `ci-gate`'s `needs`), the SPDX check script (cover `web/**/*.ts`, excluding `dist` and `node_modules`), `README.md` (a short "Using the core from JavaScript" section linking `docs/reference/core.md`)

**Interfaces:**
- Consumes: the bridge names and argument shapes (Task 6), and the result JSON (Tasks 3–5).
- Produces:
  - `@c65llc/gantry-core` exports `createCore(opts: {wasmUrl: URL; workerUrl?: URL; timeoutMs?: number}): GantryCore`, `createClient`, `GantryError`, `GantryCrashError`, `DEFAULT_TIMEOUT_MS`, and every type in `types.ts`.
  - The `GantryCore` interface:
    - `scope(files)`, `lint(files, opts?: {strict?, base?, ancestor?})`, `format(files)`, `generate(files)`, `model(files)`, `query(files, expr)`, `edit(files, ops)`, `rules()`, each returning a Promise of the Go result type;
    - `close()`.
  - `types.ts` hand-writes every result type from Tasks 3–5 (`LintResult`, `Diagnostic`, `TallyRow`, `GenerateResult`, `ScopeResult`, `Model` and its records, `EditOp`, `EditResult`, `RuleInfo`).
  - `test/keys.ts` lists every field as Starboard's does, so a Go/TS drift fails the test.

- [ ] **Step 1:** Copy Starboard's `web/` scaffolding (`package.json`, `pnpm-workspace.yaml` minus the `app` package and the workbox override, `tsconfig.base.json`, `eslint.config.js`) and `web/core/` (`client.ts`, `protocol.ts`, `serve.ts`, `worker.ts`, `index.ts` and their tests), renamed. Write `types.ts` and `keys.ts` for Gantry. Run `cd web && pnpm install` to create the lockfile.
- [ ] **Step 2:** Write `test/core.test.ts`, loading the real `gantry.wasm` through the node worker transport:
  - `lint matches the CLI`: for `examples/minimal` and `examples/reference-slice`, read the `scope` list, then `lint`. The result deep-equals `bin/gantry --dir <ex> lint --json`'s `errors`/`warnings`/`infos`/`tally`/diagnostics.
  - `generate is empty for a current example`.
  - `model keys match`: every key in `keys.ts` for `Model`, `Ruling`, `Defect`, `LintResult` and `Diagnostic` is present, and no unexpected key appears (Starboard's `keysMatch`).
  - `edit then lint`: the same as Go's `TestEditNewDefectThenClose`.
  - `errors are GantryError`: `lint({ "/abs": "x" })` rejects with `GantryError` mentioning `project-relative`.
  - `size budget`: at most 10 MB raw and at most 2,000,000 bytes brotli.

  The client and serve tests come over from Starboard renamed, covering Review Focus 5.
- [ ] **Step 3:** Run `make build wasm web-install && cd web && pnpm lint && pnpm build && pnpm test`. Expected: PASS.
- [ ] **Step 4:** Write `docs/reference/core.md`:
  - the `Files` contract;
  - each function with its argument and result JSON;
  - the envelope;
  - the host's two-step "list, `scope`, read, call" flow;
  - that history needs base files.
- [ ] **Step 5:** Run `make ci web-test` and `actionlint`. Expected: PASS.
- [ ] **Step 6:** Commit `feat(web): @c65llc/gantry-core, the core as a typed WebAssembly client`.

---

## Done means

- `make ci examples-check web-test` passes locally on Node 24, and CI's `test`, `lint`, `web` and `ci-gate` jobs are green on the PR.
- The Go parity tests (`TestLintMatchesCLI`, `TestFormatMatchesCLI`, `TestGenerateMatchesCLI`, `TestQueryMatchesCLI`, `TestRulesMatchesCLI`, `TestEditMatchesCLI`) and the TypeScript `lint matches the CLI` all pass.
- `gantry.wasm` is within budget, archtest keeps `core/` and `cmd/gantry-wasm/` off the OS, and every Review Focus test exists and passes.
- After merge, the release is `v0.2.0` (a feature release; edit the release-drafter draft's name and notes before tagging).
