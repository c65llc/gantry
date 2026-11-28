# Gantry Step 8: The Airframe Reader Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a repository has `airframe.yaml`, resolve `@component:<id>` and `@token:<name>` references against Airframe's sources, as `@screen:` refs resolve against Starboard's registry today. Unknown IDs become findings, and the `sibling-unchecked` info for Airframe goes away.

**Architecture:** A lenient reader in `internal/project/siblings.go` loads only names. Token names come from `<content>/**/*.tokens.json`, and component IDs from `<content>/components/*.yaml`. `<content>` is `airframe.yaml`'s `content` key; when it is absent the default is `design-system`. A file the reader cannot read gives `sibling-unreadable`, never a failure. Lint's refs rung checks these refs through the same path it uses for `@screen`. `core.Scope` lists the Airframe files a host must read, so the PWA, VS Code and desktop resolve them the way the CLI does. No new dependencies.

**Tech Stack:** Go 1.27.4. JSON comes from `encoding/json`, and YAML from the `go.yaml.in/yaml/v3` already in use.

**Spec:** `docs/specs/2026-11-27-gantry-design.md`. §3's sibling paragraph (line 69: "`@component` and `@token` are always reported unchecked, because the Airframe reader is roadmap"), and §7 step 8.

**Airframe's formats** (c65llc/airframe, v0.10.0):
- `airframe.yaml` has `version: 1` and `content: <dir>`.
- Token files are DTCG JSON under `<content>/**/*.tokens.json`.
  - A token is any object node with a `$value`.
  - Its name is the path of keys from the root, joined with `-` (Airframe v0.10.0, `internal/tokens/parse.go`: `strings.Join(cp, "-")`), so `{"gray": {"50": {"$value": …}}}` names `gray-50`. Airframe requires names to match `^[a-z0-9]+(-[a-z0-9]+)*$`; Gantry is lenient and keeps any name. An alias `{a.b}` is the token `a-b`.
  - Keys starting with `$` (`$type`, `$extensions`, `$description`) are not path segments.
  - Theme files (for example `themes/dark.tokens.json`) repeat names and add none.
- A component is `<content>/components/<id>.yaml`. It has an `id:` that equals the file stem. When the two differ, the ID is the file stem; Airframe reports the mismatch.

## Global Constraints

- **Headers:** every new `.go` and `.ts` file starts with the AGPL SPDX header and `Copyright 2026 C65 LLC`.
- **Public repo:** nothing committed may contain private names or paths. Fixtures are built in tests or added under `examples/` from scratch.
- **Coverage and imports:** coverage stays at 95% or more per package, and archtest still holds (only osfs and hostexec may use os or os/exec).
- **The reader never fails a load.** Malformed JSON or YAML, a bad `content`, or an unreadable file each yield one `sibling-unreadable` info per file that names it. That file's names are left out, and the rest still resolve.
- **Not clean by default:** when Airframe's reader produced nothing, because there is no `airframe.yaml` or `content` is unreadable, refs stay `sibling-unchecked` with a reason. They are never silently clean.
- **Gate:** `make ci examples-check web-test`. Run `export PATH=/opt/homebrew/opt/node@24/bin:/opt/homebrew/bin:$PATH` first.
- **Commits:** use the global noreply author, end each with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`, and stage files by name.

## Review Focus

1. **A token file that is valid JSON but deeply nested or huge.** Reading stops at a depth of 64, and a file over 8 MiB is `sibling-unreadable`. Neither ever crashes or hangs. Owner: Task 1, `TestAirframeReaderLimits`.
2. **`@token:gray-50` and `@token:gray.50`.** Only the exact hyphenated name resolves; the dotted form is a finding that suggests `@token:gray-50`. Names are case-sensitive, as in Airframe. Owner: Task 2, `TestTokenRefsResolve`.
3. **A browser host.** The PWA, VS Code and desktop hosts read only what `scope` lists. With Airframe present, `core.Lint` on the scoped files gives the CLI's ref findings. Owner: Task 1, `TestScopeListsAirframe` and a CLI parity test.
4. **A project with `airframe.yaml` and no component directory.** An `@component:` ref is then a finding (unknown component), not unchecked. The reader did run; it found none. Owner: Task 2.

---

### Task 1: The reader and scope

**Files:**
- Modify `internal/project/siblings.go` and `core/scope.go`, with their tests.
- Add `docs/reference/core.md` lines for the new `read` entries.

**Interfaces:**
- `Siblings` gains `Tokens map[string]bool` and `Components map[string]bool`. Each is nil when Airframe is absent or its config is unreadable, and non-nil (perhaps empty) once the reader ran.
- `AirframeContent(cfg []byte) (dir, why string)` mirrors `StarboardRegistry`: it reads `content` (default `design-system`), cleans it, and requires a valid relative path.
- `core.Scope`, when `airframe.yaml` is in the listing, adds `airframe.yaml` (already read) plus every listed path matching `<content>/**/*.tokens.json` and `<content>/components/*.yaml` to `read`. It must parse `airframe.yaml`, so a host passes its contents in the first listing, as it does for `starboard.yaml`. Update core.md's step 1.

- [ ] **Step 1:** Write the tests.
  - `TestAirframeReader`:
    - nested groups;
    - `$`-prefixed keys skipped;
    - theme files adding no new names;
    - component IDs from file stems;
    - a malformed token file gives one `sibling-unreadable`, with the others still loaded;
    - a missing `content` dir gives an empty, non-nil set.
  - `TestAirframeReaderLimits` (Review Focus 1).
  - `TestScopeListsAirframe`.
  - `TestAirframeMatchesCLI`: through `core.Lint` from the scoped files, the result equals the CLI's `lint --json` on the same tree.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement. Decode JSON with `json.Decoder` token streaming, or into `map[string]any` with an explicit depth check. The file size check comes before reading.
- [ ] **Step 4:** Run the gate. Expected: PASS.
- [ ] **Step 5:** Commit `feat(project): read Airframe's tokens and components`.

### Task 2: Lint resolves the refs; docs

**Files:**
- Modify `internal/lint/rules_refs.go` and its tests.
- Modify `docs/rules/sibling-unchecked.md` and the rule page for an unknown ref (whichever rule `@screen` uses for an unknown screen; reuse it, and add no new rule ID unless `@screen`'s is screen-specific).
- Modify `examples/reference-slice`: add a small `airframe.yaml` and `design-system/` with two tokens and one component, plus one ruling that cites each. `make examples-check` must stay clean.
- Modify `README.md` and the spec: line 69's sentence becomes "resolve against Airframe's tokens and components", and §7 step 8 is marked built. Also update the status line.

**Interfaces:**
- `unchecked(p, c)` returns, for Airframe kinds, `p.Siblings.Tokens == nil` (for token) or `p.Siblings.Components == nil` (for component).
- A resolved Airframe ref behaves exactly like a resolved screen ref. An unknown one is the same finding kind as an unknown screen, with the message naming the token or component and Airframe's content dir.
- The `sibling-unchecked` reason for Airframe becomes `no airframe.yaml`, or `airframe.yaml could not be read: <why>`. The "reader not available" text is removed.

- [ ] **Step 1:** Write the tests.
  - `TestTokenRefsResolve` (Review Focus 2).
  - `TestComponentRefsResolve` (Review Focus 4).
  - `TestAirframeUncheckedReasons`.
  - The example lints clean, with zero `sibling-unchecked`.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement, then update the docs.
- [ ] **Step 4:** Run the gate. Expected: PASS. Grep for "Airframe reader is roadmap" and "reader not available": no hits.
- [ ] **Step 5:** Commit `feat(lint): @component and @token refs resolve against Airframe`.

---

## Done means

- Every Review Focus test exists and passes.
- `gantry lint` on `examples/reference-slice` resolves its `@component`/`@token` refs.
- The PWA's lint panel shows the same.
- CI is green on the PR.
- After merge, the release is the next minor (`v0.8.0` if step 7 ships as v0.7.0 first).
