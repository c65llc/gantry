# Gantry — design

- **Status:** v1 design; steps 1 to 8 (core, CLI, lint, Action; the public core; evidence; skills, hooks and MCP; the PWA; the VS Code extension; the desktop app; the Airframe reader) built, the rest roadmap. License AGPL-3.0-only, © 2026 C65 LLC.
- **Family:** [Starboard](https://github.com/c65llc/starboard) (screens and flows) · [Airframe](https://github.com/c65llc/airframe) (design systems) · **Gantry** (decisions, defects, evidence)

Where this document describes something not yet built, it says so: the editing surfaces of §6.8, the PWA, the VS Code extension and the desktop app, are all built.

---

## 1 · Intent

Teams that ship one product on several platforms tend to run a design-decision loop: capture the UI, read it, file a defect, fix it, and prevent the next one. The records are usually Markdown that a person or an agent reads before touching the UI: a ledger of rulings (one answer per pattern), a defect log, per-platform primers on what keeps going wrong, and design passes. The loop works. It is held together by discipline, though, and discipline does not scale:

- A hand-kept ledger grows past what anyone checks. "One row per pattern" turns into pages of prose amendments.
- Rules stated in prose ("every ruling names its assertion", "every amendment says what it replaces") are checked only by reading.
- "A closed defect owes a gate, a primer line, an assertion or an amendment" is a rule nobody enforces.
- Screenshots that justify decisions pile up as untracked binaries in git history, with no record of which device, appearance or commit they came from.
- Project checks that pass on an empty scan look exactly like checks that passed.

**Gantry formalizes the loop as a tool.** Records are plain text in the adopting repo, with a schema. A linter with stable rule IDs enforces the loop's integrity rules in CI. A gate protocol runs the project's own checks and refuses a clean result that read nothing. It adds a content-addressed evidence store for the screenshots that justify each decision, and editing surfaces for people (the PWA, VS Code and a desktop app, all built) and for agents (skills, MCP).

The aim is a *simple* tool that supports cross-platform app development and design.

## 2 · Goals, non-goals, anti-goals

**Goals**
1. Every rule a design loop states in prose and that can be checked mechanically is a lint rule with a stable ID.
2. Rulings, defects, platform primers, design passes and evidence are typed records with cross-references that must resolve.
3. One page to read before you start: a generated ledger index is the "read this first" artifact.
4. Visual evidence is first-class. Every capture has provenance (platform, device, appearance, commit), and rulings and defects link to their frames.
5. Generic: platforms, root-cause classes, severities, required ruling fields and ID prefixes come from config. Gantry ships profiles; none is privileged.
6. People and agents use the same records through the same core.

**Non-goals**
- Capturing screenshots. Capture is platform tooling (XCUITest, adb, Playwright, PowerShell). Gantry will *ingest* captures with metadata; a project's capture scripts end by calling `gantry evidence add`.
- Design tokens and components. That is Airframe.
- Screens and flows. That is Starboard.
- Issue tracking. A defect may cite an issue number, but Gantry is not a tracker and has no backend.
- Pixel-diff visual regression testing. It may come later as an evidence feature.

**Anti-goals** (failure even if it works)
- **A clean result that read nothing.** Every check fails closed on an empty scan and reports what it checked, by name.
- **Records nobody reads before starting.** If the generated ledger stops being the page people open first, Gantry has failed at its main job.
- **Ceremony that outweighs the decision.** Filing a defect must stay as fast as typing a Markdown block.
- **Renumbering.** A published ID is an address. It is never deleted or reused.
- **A server, in v1.** Everything is files in git, with evidence in Git LFS.

## 3 · The family and its boundaries

| Tool | Owns | Answers |
|---|---|---|
| Starboard | screen registry, flows, wireframes | *where* things appear |
| Airframe | tokens, tiers, component inventory, token gates, platform emitters | *what* things are built from |
| **Gantry** | rulings (the current answer for each pattern, its per-platform cells and its history), defects, primers, passes, evidence, the gate protocol | *what was decided, and the proof it held* |

**Gantry holds the current ruling.** Airframe components and tokens link *to* rulings; they do not restate them.

**Cross-references.** A reference is `@<kind>:<id>`, usable in any record body or front matter:

| Ref | Resolves against |
|---|---|
| `@ruling:mobile-tab-bar` | Gantry |
| `@defect:D-0042`, or the bare `D-0042` in prose | Gantry |
| `@pass:037` | Gantry |
| `@evidence:<id>` | Gantry |
| `@screen:trip.timeline`, `@screen:trip.timeline#add` | Starboard, when `starboard.yaml` is present |
| `@component:tab-bar`, `@token:tabbar-h` | Airframe, when `airframe.yaml` is present |

A sibling's references are checked only when that sibling's config is in the repo. Otherwise they are kept verbatim and reported once, at info level, as `sibling-unchecked` with a count and a reason ("no starboard.yaml"). They are never silently clean. As built, `@screen` refs resolve against Starboard's `screens.yaml`, including the `#region` part; `@component` and `@token` refs resolve against Airframe's tokens and components (token names as Airframe prints them, hyphenated, from `<content>/**/*.tokens.json`, component IDs from `<content>/components/*.yaml`), and are unchecked only when `airframe.yaml` cannot be read. A sibling config that exists but cannot be read is `sibling-unreadable`.

Shared family conventions (Gantry follows Starboard's choices; Airframe does the same):

- the lint JSON shape and kebab-case rule IDs with a docs page each;
- `version: 1` formats;
- byte-stable `fmt`;
- the composite GitHub Action;
- GoReleaser targets;
- the `skills install` mechanism.

These may move into a small shared Go module once a second tool needs the same code, not before.

## 4 · Constraints

- **Go core**, mirroring Starboard: a native CLI, and later the same core compiled to wasm (`GOOS=js GOARCH=wasm`) as a JSON-in/JSON-out API for the PWA, the desktop app and VS Code. Minimal dependencies: a YAML parser, doublestar for globs, a JSON Schema validator, and the `git` binary for history.
- Output is deterministic and byte-stable: LF, a final newline, fixed key order, no timestamps in generated files, no map-order iteration.
- Works offline and on files alone. Every surface reads the local checkout.
- Runs on macOS, Linux and Windows, on amd64 and arm64.
- License AGPL-3.0-only, © 2026 C65 LLC, matching Starboard.

## 5 · Approaches considered

**Core language**
- **Go, like Starboard (chosen).** The family shares conventions, release tooling and the PWA shell. A desktop shell can host the PWA with the core as wasm, so no second language holds logic.
- Rust. Native to Tauri, but it splits the family's stack in two.
- TypeScript. Native to VS Code, but needs Node in CI and gives up the single static binary.

**Where the current ruling lives**
- **Gantry (chosen).** One place to read before you start, and behaviour rulings (save state, deletion) have a natural home.
- Airframe component specs. That splits "what is ruled" across two tools.

**Evidence storage**
- **A committed manifest plus files in Git LFS, read from the local checkout (chosen).** No hosting and no credentials, and visibility equals repo access. Cost: the host's LFS quotas.
- A manifest plus an S3-compatible bucket. Keeps the repo lean, but needs hosting, credentials and an auth story for unreleased work. Deferred: a server-side store may come later, behind the same content hashes.

**Record layout**
- **One file per record, plus a generated one-page index (chosen).** Parallel branches do not conflict on one large file, and the "one page" virtue comes back as `generated/ledger.md`.
- A single ledger file with a schema. Keeps "one file" literally, but every PR touching it conflicts, and per-record validation and references get harder.

## 6 · The design

### 6.1 Project layout

```
gantry.yaml                      # config (§6.2)
.gantry/lint.baseline.json       # tolerated backlog findings; may only shrink (§6.4)
docs/design/                     # content root, configurable
  rulings/<ruling-id>.md         # one per pattern
  defects/<D-nnnn>.md            # one per defect
  primers/<platform>.md          # what keeps going wrong on one platform
  passes/<nnn>-<slug>/pass.md    # a design pass: scope, findings, frames
  evidence/manifest.yaml         # every capture: hash + provenance (§6.5)
  evidence/blobs/                # content-addressed frames, tracked by Git LFS
  generated/                     # owned output, never hand-edited
    ledger.md                    # the page to read first
    defects.md                   # open defects by severity, then class
    platforms/<platform>.md      # every ruling's cell for one platform
```

`gantry generate` owns `generated/`: it rewrites every file there and deletes files it no longer produces. It refuses a project with load errors (a record that does not parse, a content root outside the project): it prints those errors, writes and deletes nothing, and exits 1, since generating from a partly read project would drop the pages of whatever was not read. `lint` then shows `generated-stale` as skipped, with that reason. `generated/ledger.md` is for reading, never a parsing contract; tools use `gantry query --json` or `gantry show --json`.

### 6.2 `gantry.yaml`

```yaml
version: 1
content: docs/design                 # the content root
platforms:                           # any list; a ruling has one cell per platform
  web: {label: Web, tests: ["apps/**/*.test.ts", "apps/**/e2e/**/*.ts"]}
  macos: {label: macOS, tests: ["macos/**/*Tests.swift"]}
  ios: {label: iOS, tests: ["ios/**/*Tests.swift"]}
  android: {label: Android, tests: ["android/**/src/*Test/**/*.kt"]}
  windows: {label: Windows, tests: ["windows/**/*.Tests/**/*.cs"]}
core:                                # shared-core tests; never a ruling cell
  tests: ["core/**/*_test.go", "packages/**/*.test.ts"]
appearances: [light, dark]
ids:
  defect: {prefix: "D-", width: 4}   # D-0042
  pass: {width: 3}                   # 037
rulings:
  owners: [os, system, split]
  required: [noun, owner, cells, assertion]
defects:
  severities: [blocking, polish, future]
  classes:                           # what closing a defect of each class owes
    unruled: {owes: {anyOf: [amendment]}}
    unread: {owes: {anyOf: [assertion]}}
    mistranslated: {owes: {anyOf: [primer]}}
    contested: {owes: {anyOf: [amendment]}}
    unwired: {owes: {anyOf: [assertion]}}
    unseen: {owes: {anyOf: [gate, assertion], assertionKinds: [ui-test]}}
    residue: {owes: {anyOf: [gate]}}
apps: [notes, tasks, calendar]       # optional; omit for a single-app project
gates:                               # project-owned checks (§6.6)
  chrome: {run: "node scripts/check-chrome-gate.mjs --json", checks: [pattern-has-row, class-has-row]}
  retired-treatments: {run: "node scripts/check-retired-treatments.mjs --json", checks: [css, native], timeout: 90s}
evidence:
  store: {backend: lfs}              # the only backend in v1
lint:
  rules: {evidence-unreferenced: off, cell-unasserted: error}
```

Notes on the schema (`gantry schema config` prints it in full):

- Only `version` and `platforms` are required. `core` is reserved as a platform name; it is a pseudo-platform that assertions may target but rulings never have a cell for.
- A class's `owes` takes `anyOf` (closing needs at least one of the kinds) or `allOf` (every kind). The shipped profiles use `anyOf` throughout. `assertionKinds` narrows which assertion kinds count: an `unseen` defect is one nobody looked at, so only a test that looks at the screen discharges it.
- `gates.<id>` is `{run, checks, timeout}`. `checks` declares the check IDs the gate reports, so `lint`, which runs no commands, can resolve a reference to `gate#check`, and `sweep` can fail when a gate reports different checks. `timeout` defaults to 300s.
- `lint.rules` sets the severity (`error`, `warn`, `off`) of a *quality* rule. Naming an unknown rule, or setting a correctness rule, is `config-invalid`: correctness rules are always errors.
- `gantry fmt` rewrites this file into canonical block style; the flow style above is for the page.

**Profiles.** `gantry init --profile <name>` writes a starting config:

- `minimal`: three platforms (web, iOS, Android), no apps and no `core`, the seven root-cause classes above, and the four required ruling fields.
- `reference`: a profile for a multi-app, five-platform suite. Five platforms plus `core`, six example apps, the seven classes, two example gates, three-digit defect IDs, and a ten-item ruling checklist (nine required front-matter fields: `noun`, `owner`, `cells`, `assertion`, `box`, `states`, `touch`, `dark-edge`, `tokens`; the tenth item is the ruling record itself).

`examples/minimal` and `examples/reference-slice` in the repo are complete, lint-clean projects built from each.

### 6.3 Records

Every record is Markdown with YAML front matter. Anchors, aliases and merge keys are not allowed (`yaml-alias-not-allowed`), so a record reads the same to every parser. `gantry schema <config|ruling|defect|pass|primer|manifest>` prints each JSON Schema.

**Ruling** (`rulings/mobile-tab-bar.md`). Front matter carries the current answer; the body carries the argument, briefly.

```yaml
---
id: mobile-tab-bar
noun: Mobile tab bar
status: ruled            # proposed | ruled | superseded | retired
# supersededBy: <ruling-id>   # required when superseded: a DIFFERENT pattern replaced this one.
#                             # A change to the same pattern is an amendment, never a supersession.
apps: all                # or a list from config `apps:`
owner: split
cells:                   # every configured platform; "n/a: <reason>" is legal, blank is not
  ios: "App-drawn capsule of five destinations, with the accent circle for New to its right."
  android: "n/a: Android uses the system navigation bar"
  web: "n/a: the phone-width web app uses the bottom bar of @ruling:mobile-shell"
  macos: "n/a: no compact width"
  windows: "n/a: no compact width"
  # a cell may vary by app instead of a separate ruling:
  # windows: {default: "…", apps: {tasks: "…"}}
# touch: 44              # a profile field: legal only when rulings.required lists it
assertions:              # ≥1 per ruled ruling; a ruled cell with none of its own is cell-unasserted
  - {kind: ui-test, ref: TabBarIOSTests.testFiveDestinationsInOrder, platform: ios}
  # kinds: ui-test | unit-test | gate-check | geometry-fn
  # - {kind: gate-check, ref: "chrome#pattern-has-row", platform: web}
  # a manual checklist or "inspected on device" is not an assertion
refs: ["@component:tab-bar", "@screen:edit.places"]
amendments:              # newest last
  - date: 2026-09-15
    pass: "037"
    by: design
    summary: New is a prominent control to the right of the capsule.
    replaces: {ruling: mobile-tab-bar, pass: "034", section: "Rule 4"}   # or `replaces: none`
    change: answer       # answer | none (the ruling was reviewed and upheld) | scope
    assertions: [{kind: ui-test, ref: TabBarIOSTests.testFiveDestinationsInOrder, platform: ios}]
    evidence: ["037-ios-01-places"]
---
Why the row is shaped this way, in a few paragraphs at most.
```

A ruling's keys are the fixed ones above plus whatever `rulings.required` lists; any other key is `schema-invalid`. A `proposed` ruling is a stub that work may proceed behind. It owes nothing: the required-field, blank-cell and assertion rules apply only once a ruling is `ruled`. An amendment's `replaces.ruling` must resolve; its `pass` and `replaces.pass`/`section` are free text, because a project's older passes may predate Gantry. Replacing a retired ruling is what an amendment records, so it is not `ruling-retired-referenced`.

**Defect** (`defects/D-0042.md`):

```yaml
---
id: D-0042
title: The tab bar clips under the home indicator on a small iPhone
platforms: [ios]
apps: [tasks]            # optional
rulings: [mobile-tab-bar]
severity: blocking
class: unseen
status: closed           # open | fixed (code landed) | closed (owes discharged) | wontfix (with a reason)
frames: ["037-ios-06-tab-bar"]
issue: 42                # optional
owes:
  - kind: assertion      # assertion | primer | gate | amendment
    ref: {kind: ui-test, ref: TabBarIOSTests.testBarClearsTheHomeIndicator, platform: ios}
  - {kind: primer, ref: {platform: ios, line: tab-bar-safe-area}}
  # a gate owe names a CHECK inside a gate, never only the gate: {kind: gate, ref: "chrome#pattern-has-row"}
---
What the frame shows and what the ruling says instead. Root cause.
```

A defect ID is the configured prefix and a number. A project that adopts Gantry with older IDs that were published twice keeps them: the duplicates take a letter suffix `b`–`z` (`D-249b`) and carry `legacyDuplicateOf: D-249`. A new defect never takes a suffix (`defect-id-suffix-new`).

**Primer** (`primers/ios.md`). Free prose, plus a structured `lines` list of what keeps going wrong. Each line has `id`, `wrong`, `right`, `reference`, `why` and `defect`. **Admission rule:** a line must cite a defect whose `owes` names that line, so a primer grows only from a real failure.

**Pass** (`passes/037-editor-iphone/pass.md`). Front matter: `id`, `title`, `date`, `apps`, `platforms`, `appearances`, `status` (open | landed), the `rulings` it touched and the `defects` it filed. The body is the pass README. The directory is `<id>-<slug>` (`pass-dir-mismatch`). A pass's frames are the evidence entries tagged with its ID.

### 6.4 Integrity rules (lint)

Rule IDs are stable and kebab-case, and each has a docs page (`docs/rules/<id>.md`; `gantry explain <id>` prints it). `gantry rules` lists every rule with its rung, kind and default severity. A **correctness** rule is always an error; a **quality** rule's severity is configurable.

Rules run in **rungs**, in order: schema → refs → assertions → owes → history → gates → evidence. `lint` runs the first four and the evidence rung (never hashing a whole file); `sweep` runs gates. History runs only with `--base`.

"Base" means the `--base <ref>` comparison (in CI, the PR base). History rules compare HEAD with the **merge-base** of base and HEAD, the point the branch forked from, so a change made on base after the fork is never mistaken for this branch's edit or removal. Without `--base` the history rules are reported as skipped, by name. With a `--base` that cannot be read (a typo, a shallow clone, an unreadable merge-base) lint fails with `base-unavailable` rather than skipping. A base with no Gantry project (the project's first PR) is `base-empty`, at info level: the history rules ran against an empty base, and the finding says so.

| Rule | Rung | Default | What it holds |
|---|---|---|---|
| `config-invalid`, `content-missing`, `path-invalid` | schema | error | gantry.yaml loads, and its content root exists inside the project |
| `yaml-syntax`, `yaml-alias-not-allowed`, `frontmatter-invalid`, `schema-invalid` | schema | error | every file parses as one plain YAML document and fits its schema |
| `not-formatted`, `generated-stale` | schema | error | files are in `fmt`'s canonical form; `generated/` is current |
| `record-file-mismatch`, `defect-id-invalid`, `pass-dir-mismatch` | schema | error | a record's ID is its file or directory name, and has the configured shape |
| `unknown-platform`, `record-platform-unknown`, `unknown-app`, `unknown-class`, `unknown-owner`, `unknown-severity` | schema | error | every vocabulary value comes from gantry.yaml |
| `ruling-duplicate-noun` | schema | error | one ruling per pattern |
| `ruling-field-missing` | schema | error | a ruled ruling carries every `rulings.required` field |
| `ruling-cell-blank` | schema | error | "n/a is legitimate; blank is not": every ruled cell has an answer or `n/a: <reason>` |
| `superseded-without-successor` | schema | error | `superseded` names a `supersededBy` |
| `cell-platform-unknown` | refs | error | a ruling's cells name only configured platforms |
| `ref-unresolved` | refs | error | every `@kind:id`, `rulings`, `refs` and `supersededBy` entry resolves |
| `defect-ruling-missing` | refs | error | every defect cites a ruling, except class `unruled`… |
| `unruled-without-stub` | refs | error | …which must cite a `proposed` stub ruling created for it |
| `frame-unresolved` | refs | error | a defect's frames and an amendment's evidence are in the manifest |
| `primer-line-without-defect` | refs | error | the primer admission rule |
| `ruling-retired-referenced` | refs | warn | a live record cites a retired or superseded ruling |
| `sibling-unchecked`, `sibling-unreadable` | refs | info | sibling references that could not be checked, counted |
| `ruling-assertion-missing` | assertions | error | a ruled ruling has at least one assertion |
| `assertion-unresolved` | assertions | error | the named test symbol is in that platform's `tests` globs, or the named gate check is declared (a symbol search, not a test run) |
| `cell-unasserted` | assertions | warn | a ruled cell (not n/a) has an assertion on its own platform |
| `test-globs-empty` | assertions | info | a configured test glob matches no file, so the cause of unresolved assertions is named once |
| `amendment-replaces-missing` | owes | error | every amendment says what it replaces, or `replaces: none` |
| `defect-closed-owing` | owes | error | a closed defect owes at least what its class requires; `wontfix` gives a reason |
| `owes-unresolved` | owes | error | an owed assertion, primer line, gate check or amendment exists |
| `ruling-edited-without-amendment` | history | error | a ruling's front matter (apart from `amendments` and `refs`) changed since the merge-base, with no new amendment |
| `defect-id-collision` | history | error | an ID absent at the merge-base appears on both base and HEAD with different titles: two branches took the same number. The finding suggests the next free ID. An ID present at the merge-base with a new title is a retitle, not a collision |
| `defect-id-removed` | history | error | an ID that existed at the merge-base is gone (IDs are addresses) |
| `defect-id-suffix-new` | history | error | a new ID carries a letter suffix. Skipped when the base is empty, so the first, converting PR may introduce legacy suffixes |
| `baseline-grew` | history | error | the baseline gained an entry that neither base's nor the merge-base's baseline has |
| `base-unavailable` / `base-empty` | history | error / info | the `--base` ref could not be read / held no project |
| `gate-empty-scan`, `gate-failed`, `gate-selftest-missing` | gates | error | the gate protocol (§6.6) |
| `evidence-blob-missing` | evidence | error | a manifest entry has a file, real or LFS pointer, at its blob path |
| `evidence-hash-mismatch` | evidence | error | a pointer's oid and size equal the frame's `sha256` and `bytes` |
| `evidence-not-lfs` | evidence | error | `.gitattributes` stores the evidence blob directory through Git LFS |
| `evidence-unreferenced` | evidence | warn | a frame nothing cites |

Every finding carries a stable code, a position and, where one exists, a **suggested rewrite** that an agent or an editor quick fix can apply verbatim. One omission gives one finding: when `assertion` is a required field, `ruling-assertion-missing` reports it and `ruling-field-missing` does not.

Every run ends with a tally *by rule name*: what each rule examined and found, and for a rule that did not run, why ("no --base", "run by gantry sweep"). A rule that examined zero records says so. A clean result is believed only by name, never by total.

**Baseline.** `lint --update-baseline` records current findings in `.gantry/lint.baseline.json`, so a project can adopt Gantry with a backlog and CI blocks only *new* findings. The baseline may only shrink: `baseline-grew` fails any entry that neither base's nor the merge-base's baseline has (an entry the branch started with is not growth, even if base has since fixed it). Some findings are **never baselined**, are always reported, and are never written by `--update-baseline`: every history finding, `generated-stale` (always fixable by running `generate`), and every correctness finding the loader reports (a file that does not parse, a broken gantry.yaml, a content root that is missing or outside the project). A baselined load failure would be a clean lint of a project Gantry could not read.

`--strict` fails on warnings too. `--format github` emits annotations and appends a summary to the job's step summary.

### 6.5 Evidence

Built (step 3): `gantry evidence add|ls|pull|verify`, the evidence lint rules, and frames with a `state` in the core's model.

**Evidence lives in the repo, in Git LFS, and every surface reads it from the local checkout.** No server, no bucket and no credentials. Access to the frames is exactly access to the repo, which also settles visibility: unreleased work is seen only by people who can clone.

- `gantry init` already writes `.gitattributes` with `docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text`, and `gantry doctor` checks for `git-lfs` and that its filter is installed (`git lfs install`).
- `gantry evidence add <files…> --pass 037 --platform ios --device "iPhone 17 Pro" --appearance dark [--app tasks] [--label 037-ios-01-places]` hashes each file (SHA-256), records it in `evidence/manifest.yaml` and copies it to `evidence/blobs/<sha256[0:2]>/<sha256>.<ext>`. Content addressing dedupes identical frames. Git LFS takes over on `git add` and `push`. The commit defaults to `git rev-parse HEAD` plus a dirty flag.
- `evidence add` reads each file through a root on its own directory, so it refuses a symlink that points outside the directory it sits in.
- Manifest entry: `id` (the label, unique), `sha256`, `bytes`, `mime`, `width`, `height`, `platform`, `device`, `appearance`, `app`, `pass`, `commit`, `dirty`, `note`.
- **An un-pulled LFS pointer is its own state, never "clean" and never "corrupt".** A pointer names its object as `oid sha256:<hex>`, and LFS hashes with SHA-256 too, so the oid must equal the manifest's `sha256`. Lint checks every frame's identity without downloading it:

  | Blob file is… | Result |
  |---|---|
  | the real file | not examined by lint; `verify` re-hashes it |
  | a pointer | compare oids, and report "N frames not pulled" by name |
  | absent | `evidence-blob-missing` |

  CI therefore needs no LFS checkout for lint. `gantry evidence verify` re-hashes real files, and `gantry evidence pull [--pass 037]` wraps `git lfs pull --include` for one pass.
- Surfaces read the checkout path. A frame whose file is still a pointer renders as a "not pulled — `gantry evidence pull --pass 037`" tile, never a broken image.
- Existing captures are re-added through `evidence add`, which moves them under LFS. History is never rewritten. Imported frames start in the baseline for `evidence-unreferenced`.
- **Known cost:** the host's LFS storage and bandwidth quotas. Every clone that pulls frames counts; CI does not need to pull.
- **Later:** a server-side store. The content hashes are the seam: a future `evidence.store` backend serves the same `sha256` keys without changing any record. v1 has one backend, `lfs`, and keeps the key so the format needs no migration.

### 6.6 The gate protocol

Gantry does not implement project gates. It **runs them and refuses to believe a clean result that read nothing.**

A gate is any command, run from the project root, that prints JSON:

```json
{ "gate": "chrome",
  "checks": [ { "id": "pattern-has-row", "scanned": 36 }, { "id": "class-has-row", "scanned": 176 } ],
  "selftest": { "flagged": 6, "ignored": 4, "ok": true },
  "scanned": { "files": 212, "items": 36 },
  "findings": [ { "file": "…", "line": 12, "message": "…", "rule": "chrome-no-row" } ],
  "exemptions": [ { "file": "…", "line": 40, "marker": "audited-not-retired-treatment", "reason": "…" } ] }
```

`gantry sweep [--gate <id>]...` runs the configured gates and fails on:

- any finding (`gate-failed`);
- a gate or check that scanned zero items or fewer, or **no gates configured at all** (`gate-empty-scan`): a sweep with nothing to run proves nothing;
- a missing or failed `selftest`, or **one that flagged nothing** (`gate-selftest-missing`): the selftest feeds the gate known-bad input, and a gate that cannot flag it cannot be trusted;
- an exemption without a reason, a timeout, a non-JSON report, a non-zero exit without findings, or reported checks that differ from the `checks` declared in gantry.yaml (`gate-failed`).

A defect's `owes: {kind: gate, ref: "chrome#pattern-has-row"}`, and an assertion of kind `gate-check`, resolve only to a **check ID** declared under `gates.<id>.checks`. Naming a gate that merely exists is not enough, and `sweep` holds the declaration to what the gate reports, including that the check scanned more than zero items.

### 6.7 CLI

Built in plan 1 (`gantry --help` is the reference):

```
gantry [--dir D] <command>
gantry init [--profile reference|minimal]   # gantry.yaml, content dirs, .gitattributes, generated pages
gantry fmt [--check]
gantry lint [--json] [--format text|json|github] [--base REF] [--strict] [--update-baseline]
gantry generate [--check]
gantry sweep [--gate ID]... [--json] [--format text|json|github]
gantry new ruling [--noun N] <id>           # a proposed stub
gantry new defect [--title T] [--class C] [--severity S] [--ruling R]... [--platform P]... [--app A]... [--frame F]...
gantry new pass [--title T] <slug>
gantry amend [--summary S] [--replaces R|none] [--change C] [--by B] [--pass P] [--assertion kind:platform:symbol]... [--evidence frame]... <ruling>
gantry close [--owes OWE]... <defect>       # exit 1 when the owes do not satisfy the class
gantry show [--json] <ref>
gantry query [--json] '<rulings|defects|passes|frames> [field=value]...'
gantry explain <rule-id|ref>                # a rule's page, or a record and everything citing it
gantry doctor                               # git, the work tree, gantry.yaml, .gitattributes, git-lfs, its filter
gantry schema <config|defect|manifest|pass|primer|ruling>
gantry rules [--json]
gantry version
```

An owe on the command line is `assertion:<kind>:<platform>:<symbol>`, `primer:<platform>:<line-id>`, `gate:<gate>#<check>` or `amendment:<ruling>@<date>`. `close` without `--owes` keeps the owes already recorded. Exit status: 0 clean, 1 findings, 2 a usage error or no project.

`new defect` allocates the next free number on the current branch. `defect-id-collision` catches the parallel-branch race at PR time and names the next free ID. There is no ID reservation server; the race is rare and lint names the fix.

`query` orders defects by number, then suffix (`D-2` before `D-10`), as `generate` does. A list field matches by membership; an unknown field is an error.

`doctor` finds the project root by walking up from `--dir` to the nearest `gantry.yaml`, so a Gantry project can live in a subdirectory of a monorepo. It accepts the `.gitattributes` line in the project root, or in the work-tree root with the path prefixed by the project's subdirectory (gitattributes patterns are relative to the file they sit in).

Built in step 4 (§6.9): `gantry skills install|list|hooks|mcp`, `gantry hook claude-code` and `gantry mcp [--read-only]`. Roadmap: `gantry migrate` for the first format change.

### 6.8 Surfaces

**CI (built).** A composite `action.yml` (`c65llc/gantry@v0`) with `version` and `args` inputs. It downloads the release, verifies its SHA-256 against `checksums.txt` and runs the binary. The recommended pull-request job:

```yaml
- uses: actions/checkout@v7
  with: { fetch-depth: 0 }      # --base needs history; lint needs no LFS
- uses: c65llc/gantry@v0
  with: { version: v0.1.0, args: "lint --format github --base origin/${{ github.base_ref }}" }
```

**Architecture of the later surfaces.** They follow [Starboard](https://github.com/c65llc/starboard)'s architecture piece for piece:

| Piece | What it is |
|---|---|
| `core/` | Gantry's public, pure Go API. Every function takes a project as `Files` (contents keyed by project-relative slash path) and returns values that marshal to JSON with lowerCamelCase names, never `null` lists or maps. It never touches the OS. Its main operations are `Scope`, `Lint`, `Format`, `Generate`, `Edit`, `Query` and `Model`. `Scope` says which files a host must read: the content root plus the configured test globs, so `Lint` builds the test-symbol index itself and needs nothing from git. `Model` is the read view the UIs render. |
| `cmd/gantry-wasm` + `internal/wasmbridge` | The same `core`, compiled to WebAssembly and exposed as `__gantry`. |
| `web/core` | `@c65llc/gantry-core`: the wasm bundle with typed wrappers. |
| `web/app` | The PWA: Preact, Vite and signals. A `host/` layer covers File System Access, in-memory and read-only folders; tests are Vitest and Playwright. Edits go through `Edit` → `Format` → write. |
| `internal/mcp` | `gantry mcp`, over the same `core`. |
| `skills/` | Embedded skill Markdown that `gantry skills install` writes into an agent's folder. |

The VS Code extension and the Tauri desktop app (both built) join the `web/` pnpm workspace and reuse `web/core` and `web/app`. Starboard has neither, so they set the pattern for the family. History rules need git, so a surface without it (the PWA) reports them as skipped by name, as the CLI does without `--base`.

*PWA* (built) — static Preact/Vite; File System Access on Chromium for in-place edits; read-only on Safari and Firefox through the folder picker, with changes downloaded; the guide is `docs/guides/app.md`:
- **Ledger:** the rulings list and a ruling × platform matrix. Each cell shows its state: ruled, n/a, missing assertion, or open defect.
- **Ruling:** the current answer, per-platform cells, the amendment timeline, and an evidence strip (an appearance × platform grid for the latest pass, with a slider back through earlier passes).
- **Defects:** a board grouped by status, filtered by platform, class and severity. Closing a defect prompts for its owed items and will not save until they resolve.
- **Pass:** a frame grid. Select a frame, choose "disagrees with…", pick a ruling, and a draft defect is pre-filled with the frame and platform: capture → read → file in one gesture.
- **Compare:** any two frames, or one label across two passes, side by side or as an onion-skin overlay.

*Tauri desktop app* (built; `web/desktop`, packaged as unsigned `Gantry_<version>_aarch64.dmg`, `_x64-setup.exe` and `_amd64.AppImage` attached to each release; the guide is `docs/guides/desktop.md`) (macOS, Windows, Linux):
- the same PWA bundle with native filesystem access, so Safari and Firefox users can edit;
- drag-and-drop or watch-folder ingestion of captures (`evidence add` with a metadata prompt);
- open a checkout by path, with recent checkouts remembered;
- a tray badge for blocking defects.
- The Rust side is file I/O, folder watching and windowing only. All logic stays in the wasm core.

*VS Code extension* (built; `web/vscode`, packaged as `gantry-vscode-<version>.vsix` and attached to each release; the guide is `docs/guides/vscode.md`):
- `lint` diagnostics as you type in any record;
- `@ruling:` and defect-ID hovers, go-to-definition and completion *in any file*, including code comments in Swift, Kotlin, TypeScript and C#;
- a CodeLens over a test that a ruling or defect names ("guards @ruling:mobile-tab-bar · closes D-0042");
- commands: New defect, Amend ruling, Close defect, Add evidence;
- a webview reusing the PWA's Ruling and Pass views.

### 6.9 AI: skills and MCP

Built in step 4: six skills embedded in the binary, `gantry skills install|list|hooks|mcp`, the Claude Code hook `gantry hook claude-code`, and the MCP server `gantry mcp [--read-only]`. The guide is `docs/guides/agents.md` and the tool reference `docs/reference/mcp.md`.

**Skills.** Installed by `gantry skills install`, using Starboard's mechanism: agent detection, a lock file with a SHA-256 per file, staging of user-edited files under `.gantry/pending/`, and `hooks` printing config without editing it.

| Skill | When an agent loads it |
|---|---|
| `gantry` | before any UI change: read the ruling for the pattern, its platform cell, the platform primer, and open defects |
| `gantry-file` | a screenshot or report disagrees with a ruling: classify it, file the defect, attach frames |
| `gantry-close` | after a fix: discharge `owes`, then lint |
| `gantry-pass` | running a design pass: create it, ingest captures, read every frame against the rulings |
| `gantry-amend` | a ruling changes: write the amendment with `replaces`, assertions and evidence |
| `gantry-adopt` | bringing an existing ledger into Gantry |

**Hooks.**
- Claude Code: a `PostToolUse` entry on edits runs `gantry hook claude-code`, which lints the touched records and exits 2 with findings on stderr.
- Pre-commit: `gantry fmt --check && gantry lint`.

**MCP** (`gantry mcp`, stdio, the same core). Tools:
- read: `gantry_show`, `gantry_query`, `gantry_ruling_for_platform` (ruling, cell, primer lines and open defects in one call), `gantry_lint`, `gantry_evidence_list`, `gantry_evidence_get` (returns the image as MCP image content, so a model can look at the frame);
- write: `gantry_defect_new`, `gantry_defect_close`, `gantry_ruling_amend`, `gantry_evidence_add`.

Writes go through `edit` → `fmt` and return the lint result for the touched records. `--read-only` exposes only the reads. MCP earns its place beside skills because the evidence tool lets an agent *see* the frames, and a structured query beats grepping Markdown.

### 6.10 Adopting Gantry in an existing project

1. **Init a profile.** `gantry init --profile minimal` or `--profile reference`, then edit `gantry.yaml`: platforms and their test globs, apps, classes, required ruling fields, the defect ID prefix and width (keep the width your existing IDs use). Run `gantry doctor`.
2. **Convert the existing ledger.** Split a hand-kept ledger and defect log into one file per record with a one-off script, agent-assisted and reviewed record by record. Gantry does not ship a converter: every project's prose is different.
   - Keep every published ID. Where one ID was published on several records, the first occurrence keeps the bare ID and the others take `b`, `c`… with `legacyDuplicateOf`.
   - Prose amendments become structured `amendments` entries. A dated review that touched several rulings becomes a `pass`, with an amendment on each ruling it changed.
   - Map states onto `proposed`, `ruled`, `superseded` (+ `supersededBy`) and `retired`; a ruling reviewed and kept becomes an amendment with `change: none`.
   - App-specific variants become a per-app cell on the shared ruling, or a ruling scoped with `apps:`.
   - Done means every record is converted. A representative slice does not prove the format.
3. **Baseline the backlog.** Turn rules on in order of cost (schema → refs → assertions → owes), then run `gantry lint --update-baseline`. CI blocks new findings from day one, and the baseline may only shrink.
4. **Cut over CI.** In one PR: add the Action with `--base`, run `gantry generate` and point contributors at `generated/ledger.md` as the page to read first, delete the hand-kept ledger, give existing check scripts `--json` and list them under `gates:` with their checks, and switch any script that parsed the old Markdown to `gantry query --json`, proving with its selftest that it still flags what it should. The first PR's base has no Gantry project, so history rules report `base-empty` and legacy suffixes are allowed in that PR only.

## 7 · Build order and roadmap

1. **Plan 1, built:** core, CLI, records, references, the schema/refs/assertions/owes/history rules, baseline, `fmt`, `generate`, the gate protocol and `sweep`, `doctor`, the two profiles and examples, the Action and GoReleaser releases.
2. **The public core:** `core/` and the wasm build (`cmd/gantry-wasm`, `web/core`), with CLI parity tests showing `core.Lint` and `gantry lint` agree. Every later surface sits on it.
3. **Evidence, built:** the manifest, LFS-tracked blobs, pointer-aware lint, `evidence add|pull|verify|ls`, and evidence in `core.Model`.
4. **Skills, hooks and MCP, built:** the six skills, `gantry skills install|list|hooks|mcp`, `gantry hook claude-code` and `gantry mcp`, over `core`.
5. **The PWA, built** (`web/app`), with the evidence views from the start: Ledger, Ruling, Defects, Pass and Compare, editing in place on Chromium and view only with downloads on Safari and Firefox, offline, and the app guide `docs/guides/app.md`.
6. **The VS Code extension, built** (`web/vscode`): diagnostics as you type, hovers, go-to-definition and completion for refs, CodeLens over named tests, New defect, Amend ruling, Close defect and Add evidence, and the Ruling and Pass views in a panel. It ships as a `.vsix` attached to each release, not yet on the Marketplace; the guide is `docs/guides/vscode.md`.
7. **The Tauri desktop app, built** (`web/desktop`): the PWA in a Tauri v2 window with native file access confined to the opened project, drop or watch-folder ingestion through the Ingest prompt, recent projects and a tray badge for blocking defects. It ships as unsigned bundles attached to each release (macOS on Apple silicon only); the guide is `docs/guides/desktop.md`.
8. **An Airframe reader, built:** `@component` and `@token` refs resolve against Airframe's token files and component files, and `core.scope` lists those files so every host reads them.

Each step is its own reviewed pull request and minor release. All of them are in scope for 1.0. The core comes first because MCP and every UI are built on it. Evidence comes before the PWA so the screenshot views ship with it.

## 8 · Prior art

**Declare** (davidtemkin/declarelang, MIT) is a UI language, not a ledger, so it is not a dependency. Gantry takes three ideas from it:

- **Diagnostics with a rewrite:** every finding has a code, a position and, where possible, an applicable fix.
- **`explain` for agents:** `gantry explain <rule-id|ref>` says why a rule exists and how to fix a finding, or what a record means and what cites it.
- **A verification ladder:** Declare's verifier reports *which rung* failed (structure → resolution → typecheck → boot → behaviour → visual baseline). Gantry reports in rung order (schema → refs → assertions → owes → history → gates → evidence), and its tally names every rule that ran or was skipped. A failure says how far the check got, so a run that stopped early cannot read as clean.

Later: a `visual-baseline` assertion kind that compares a fresh capture with a ruling's pinned evidence frame.

## 9 · Left to the builder

- The wasm export signatures and the PWA's component structure.
- How `assertion-unresolved` finds a test symbol per language. Plan 1 uses regexes on declaration shapes (`func test…`, `@Test fun`, `it(…)`/`test(…)`/`describe`, `[TestMethod]`); tree-sitter is not required.
- Mermaid or SVG output in `generated/` (none in v1).
- A docs site, mirroring Starboard's.
