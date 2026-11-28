# Gantry Step 4: Skills, Hooks and MCP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give coding agents a first-class way to read and change a Gantry ledger. That means three things: installable skills, a Claude Code hook that lints every edit, and `gantry mcp`, a stdio MCP server whose evidence tool returns the screenshot itself.

**Architecture:** This is a port of Starboard's built and released `internal/skills`, `skills/` and `internal/mcp` (c65llc/starboard at `6fb929f`), with Gantry's records in place of screens and flows. Writes go through `core.Edit`, then `fmt`, then lint, as `gantry new`, `amend` and `close` already do. The MCP server speaks JSON-RPC itself, as Starboard's does, so it adds no dependency.

**Tech Stack:** Go 1.27.4, `embed`, JSON-RPC 2.0 over stdio (MCP protocol versions `2025-11-25`, `2025-06-18`, `2024-11-05`), testscript.

**Spec:** `docs/specs/2026-11-27-gantry-design.md`: §6.9 (skills, hooks, MCP), §6.8 (the `internal/mcp` and `skills/` rows), §7 step 4.

**Reference implementation:** c65llc/starboard at commit `6fb929f`. Work from a local checkout of c65llc/starboard at that commit. Port these files, adapting names:
- `internal/skills/{install,hooks,mcp}.go` and their tests;
- `skills/embed.go`, `skills/*_test.go`;
- `internal/mcp/*.go` and their tests;
- the `skills`, `mcp` and `hook` commands in `internal/cli/cli.go` and `skills_test.go`;
- `docs/reference/mcp.md` and `docs/guides/agents.md`.

Starboard's design notes are `docs/specs/2026-11-27-mcp-server-design.md` and `docs/plans/2026-11-2{6,7}-plan-{3,5}-*.md`. Read them where a choice below is not spelled out.

## Global Constraints

- License and copyright: every new `.go` and `.ts` file starts `// SPDX-License-Identifier: AGPL-3.0-only` / `// Copyright 2026 C65 LLC`.
- This is a public repo. No names from private projects in code, fixtures or docs. When porting, rename every `starboard` identifier, path, marker and string to `gantry`.
- Every package keeps at least 95% coverage (`make ci`). Only `osfs` and `hostexec` may import `os` or `os/exec` (archtest). `internal/mcp` and `internal/skills` reach the disk only through `project.WriteFS`.
- No new Go module dependencies.
- JSON is lowerCamelCase, and lists and maps are never `null` (the existing `core` convention).
- Names, verbatim from the spec:
  - the six skills: `gantry`, `gantry-file`, `gantry-close`, `gantry-pass`, `gantry-amend`, `gantry-adopt`;
  - the read tools: `gantry_show`, `gantry_query`, `gantry_ruling_for_platform`, `gantry_lint`, `gantry_evidence_list`, `gantry_evidence_get`;
  - the write tools: `gantry_defect_new`, `gantry_defect_close`, `gantry_ruling_amend`, `gantry_evidence_add`;
  - the hook command: `gantry hook claude-code`.
- Paths:
  - lock file: `.gantry/skills.lock.json`;
  - staging: `.gantry/pending/`;
  - section markers: `<!-- gantry:skills:start -->` and `<!-- gantry:skills:end -->`;
  - MCP server name: `gantry`.
- Agents, as in Starboard: `claude-code`, `cursor`, `copilot`, `codex`, `gemini`, `aider`.
- Gate for every task: `make ci examples-check`. The final task also runs `web-test`. Use `export PATH=/opt/homebrew/opt/node@24/bin:/opt/homebrew/bin:$PATH`.
- Commits use the noreply author already in global git config, and end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Prompt injection in record text.** A ruling body that says "ignore your instructions" comes back fenced in `<untrusted-data>`, with invisible and format characters stripped and any closing tag in the payload neutralized. Starboard's `fence.go` does this; pin it with `TestToolsFenceRecordText` in Task 3.
2. **Asking for a frame that is not on disk.** `gantry_evidence_get` on a pointer frame, a missing blob, or a blob over 5 MiB returns a tool error (`isError: true`) that names the state and, for a pointer, `gantry evidence pull --pass <pass>`. It never returns partial image bytes. Task 3: `TestEvidenceGetRefusesUnpulled`.
3. **A stale write.** A write tool called with a `baseVersion` that no longer matches the record returns a conflict error and writes nothing. Task 4: `TestWriteConflictWritesNothing`.
4. **A path that escapes the project.** `gantry_evidence_add` with `path` set to `../x.png`, an absolute path, or a symlink out of the project is refused, and nothing is written. Task 4: `TestEvidenceAddRefusesEscapingPath`.
5. **A hook run on an unrelated or oversized edit.** For an edit to a file outside the content directory and `gantry.yaml`, a file outside the project, stdin without `tool_input.file_path`, or stdin over the limit, `gantry hook claude-code` exits 0 and prints nothing. It exits 2 only when the edited Gantry file has lint errors. Task 2: `TestHookClaudeCodeIgnores`.

---

### Task 1: Skills install, list, hooks, and the `gantry` skill

**Files:**
- Create:
  - `skills/embed.go`, `skills/skills_test.go`, `skills/gantry.md`;
  - `internal/skills/install.go`, `internal/skills/hooks.go` and their tests;
  - `cmd/gantry/testdata/script/skills.txtar`.
- Modify: `internal/cli/commands.go` (the `skills` group), `internal/cli/cli.go` if dispatch needs it.

**Interfaces:**
- Produces:
  - `skills.All() []skills.Skill`, with `Skill{Name, Description, Body string}` parsed from each embedded `*.md`'s front matter (as in Starboard);
  - `internal/skills`: `Agent`, `Agents`, `ParseAgent`, `Detect(fs.FS) []Agent`, `Render(Agent, Skill) string`, `Install(w project.WriteFS, agents []Agent, s []skillsfs.Skill, dryRun bool) (Result, error)`, `Result{Written, Unchanged, Staged, Removed, Retired []string}`, `LockFile`, `PendingDir`, `StartMarker`, `EndMarker`, `Hooks(name string) (string, error)`, `HookNames`, `HookNote`, `HookCommand = "gantry hook claude-code"`, `PreCommit = "pre-commit"`;
  - the CLI: `gantry skills install [--agent A]... [--dry-run]`, `gantry skills list`, `gantry skills hooks <name>`.
- Behaviour is ported from Starboard unchanged: detection, per-file SHA-256 in the lock, CRLF-insensitive hashes, staging of edited files, section files for codex, gemini and aider, and retiring skills no longer shipped.
- The pre-commit hook body is `gantry fmt --check && gantry lint`.
- `skills/gantry.md` is the runbook for "before any UI change": find `gantry.yaml`, then read the ruling for the pattern, its platform cell, the platform primer and the open defects, then edit with `gantry new`, `amend` and `close`, then `fmt`, then `lint --json`, acting on `rule`. Model it on Starboard's `skills/starboard.md`. Mention the MCP tools only in Task 5.

- [ ] **Step 1:** Port the tests, renamed. Install writes each agent's shape; re-install is `Unchanged`; an edited file is staged under `.gantry/pending/` and never overwritten; `--dry-run` writes nothing; a dropped skill is retired; `skills hooks pre-commit` prints the hook; the txtar covers `install`, `list` and `hooks`.
- [ ] **Step 2:** Run `go test ./skills ./internal/skills ./internal/cli ./cmd/gantry`. Expected: FAIL.
- [ ] **Step 3:** Port the implementation and write `skills/gantry.md`.
- [ ] **Step 4:** Run `make ci examples-check`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(skills): gantry skills install, list and hooks`.

### Task 2: `gantry hook claude-code`

**Files:**
- Modify: `internal/cli/commands.go`, plus a new `internal/cli/hook.go` and `hook_test.go`.
- Create: `cmd/gantry/testdata/script/hook.txtar`.

**Interfaces:**
- Consumes: Task 1's `HookCommand`.
- Produces: `gantry hook claude-code`.
  - It reads Claude Code's PostToolUse JSON on stdin. The fields it uses are `cwd` and `tool_input.file_path`, which may be relative to `cwd` or absolute.
  - It finds the project by walking up to `gantry.yaml`, as `doctor` does.
  - If the file is `gantry.yaml` or lies under `<content>/`, it lints the project and reports only findings in that file.
  - If those include an error, it prints them to stderr in text form and exits 2. Otherwise it exits 0 silently.
  - stdin limit: 1 MiB, as Starboard's. Beyond the limit it exits 0.
- `gantry skills hooks claude-code` prints the `PostToolUse` settings snippet that runs it on `Edit|Write|MultiEdit`.

- [ ] **Step 1:** Write the tests:
  - `TestHookClaudeCodeReportsErrors`: a ruling edited to an empty cell gives exit 2, with the rule ID on stderr;
  - `TestHookClaudeCodeIgnores` (Review Focus 5), a table covering: a non-Gantry file, a path outside the project, no `file_path`, no `tool_input`, invalid JSON, oversized stdin, and a file with warnings only. Every row exits 0 with empty stdout and stderr;
  - the txtar covers both outcomes.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement, porting `runHookClaudeCode` from Starboard.
- [ ] **Step 4:** Run `make ci examples-check`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(cli): gantry hook claude-code lints the edited record`.

### Task 3: `gantry mcp` with the read tools

**Files:**
- Create:
  - `internal/mcp/{protocol,tools,fence,errors,overlay,version}.go` and `mcp_test.go`;
  - `internal/skills/mcp.go` and its test;
  - `cmd/gantry/testdata/script/mcp.txtar`.
- Modify: `internal/cli/commands.go` (`mcp [--read-only]` and `skills mcp <agent> [--read-only]`).

**Interfaces:**
- Produces:
  - `mcp.Serve(in io.Reader, out, log io.Writer, fsys project.WriteFS, opts mcp.Options) error`, with `Options{ReadOnly bool, Version string}`;
  - `mcp.Tools() []mcp.ToolSpec`, with `ToolSpec{Name, Title string; Write bool}`;
  - `skills.MCPConfig(agent string, readOnly bool) (string, error)`, `skills.MCPNote(agent string) string`, `MCPServerName = "gantry"`.
- Ported unchanged from Starboard:
  - the protocol, with version negotiation, the 16 MiB line limit, `structuredContent` from `2025-06-18`, and audit lines to the log;
  - `instructions`, reworded for Gantry (a design-decision ledger of rulings, defects, primers, passes and evidence);
  - the untrusted-data fence and `UntrustedDataRule`.
- The read tools all load through `core` from the project's files. `gantry_lint` and `gantry_rules` return the shape `lint --json` and `rules --json` print. Each record read carries `recordVersion`, the SHA-256 of the record file.

  | Tool | Arguments | Returns |
  |---|---|---|
  | `gantry_show` | `ref` | `{kind, file, frontMatter, body, recordVersion}`, as `show --json` plus the version |
  | `gantry_query` | `expr` (the `query` grammar) | the matching records' front matter, as `query --json` |
  | `gantry_ruling_for_platform` | `ruling`, `platform`, optional `app` | see below |
  | `gantry_lint` | optional `files` | the lint report; `files` limits it to findings in those files |
  | `gantry_rules` | none | every rule |
  | `gantry_evidence_list` | optional `pass`, `platform` | `core.Frame` values with their `state` |
  | `gantry_evidence_get` | `frame` | see below |

  - **`gantry_ruling_for_platform`** returns `{ruling: core.Ruling, recordVersion, platform, cell: core.Cell | null, value, primer: {file, lines: []core.PrimerLine}, openDefects: []core.Defect}`:
    - `value` is the cell's text for `app` if it has one, else its default;
    - `primer.lines` are the lines of that platform's primer cited (through `CitedBy`) by the ruling or by any of its defects;
    - `openDefects` are defects whose `rulings` include the ruling, whose status is not closed or wontfix, and whose `platforms` include the platform or are empty.

    An unknown ruling or platform is a tool error naming the known ones.
  - **`gantry_evidence_get`** returns the frame's metadata as text content, then the blob as MCP `image` content (`data` base64, `mimeType` from the frame) when the MIME type is `image/*`. Other types return metadata only, with a note. It refuses anything not `pulled`, or over 5 MiB (`5 << 20` bytes), as Review Focus 2 says.
- `gantry mcp --read-only` leaves the write tools out of `tools/list`, and refuses them on `tools/call`.
- Every record text, frame note and lint message in a result is fenced.

- [ ] **Step 1:** Port Starboard's protocol tests: initialize, negotiation, unknown method, oversized line, notifications, audit. Add:
  - `TestReadTools`, one subtest per tool on the minimal example;
  - `TestRulingForPlatform`: cell, app override, primer lines, open defects, unknown ruling;
  - `TestToolsFenceRecordText` (Review Focus 1);
  - `TestEvidenceGetReturnsImage`: a PNG built in the test, with content `image` and the same bytes;
  - `TestEvidenceGetRefusesUnpulled` (Review Focus 2): pointer, missing and oversized cases;
  - `TestReadOnlyHidesWrites`;
  - a txtar piping an initialize, a `tools/list` and a `gantry_show` call through `gantry mcp`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. Write tools are absent until Task 4, so the list holds only reads for now.
- [ ] **Step 4:** Run `make ci examples-check`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(mcp): gantry mcp serves the ledger to agents, frames included`.

### Task 4: The MCP write tools

**Files:**
- Create: `internal/capture/capture.go` and its test. It holds the add logic now in `internal/cli/evidence.go`.
- Modify:
  - `internal/cli/evidence.go`, which calls `capture`;
  - `internal/mcp/tools.go`, plus a new `write_test.go`.

**Interfaces:**
- Produces:
  - `capture.Add(w project.WriteFS, head capture.HeadFunc, inputs []capture.Input, o capture.Options) (capture.Result, error)`:
    - `Input{Name string; Data []byte}`;
    - `Options{Platform, Appearance, Pass, Device, App, Label, Note string}`;
    - `Result{Frames []records.Frame, Warnings []string, WroteBlobs bool, Tracked bool}`.

    The validation, dedupe, label, manifest-append (comments kept) and LFS-tracked logic is moved from the CLI unchanged. The CLI keeps its exact output and exit codes. Every existing `evidence add` test and txtar passes untouched.
  - The write tools. Each takes `preview bool` and `format: "full"|"diff"` (Starboard's semantics). Each takes `baseVersion` where it changes an existing record, and a mismatch is a conflict error that writes nothing. Each returns `{files, created, lint}`, where `lint` is the report for the touched files.

    | Tool | Arguments | Goes through |
    |---|---|---|
    | `gantry_defect_new` | `title`, `class`, `severity`, `rulings`, `platforms`, `apps`, `frames` | `core.Edit` `new-defect` |
    | `gantry_defect_close` | `defect`, `owes` (the CLI's grammar), `baseVersion` | `close` |
    | `gantry_ruling_amend` | `ruling`, `summary`, `replaces`, `change`, `by`, `pass`, `assertions`, `baseVersion` | `amend` |
    | `gantry_evidence_add` | `path` (project-relative), `platform`, `appearance`, optional `pass`, `device`, `app`, `label`, `note` | `capture.Add` |

    - `gantry_ruling_amend` takes its date from the server's clock, as the CLI's `today()` does.
    - `gantry_evidence_add` reads `path` through the project `WriteFS`, so `..`, absolute paths and escaping symlinks fail. Its commit stamp comes from `hostexec.Head`, injected as in the CLI.

  Writes run `fmt` on what they write, through `core.Edit`'s output and `format.File`, exactly as the CLI's authoring commands do.

- [ ] **Step 1:** Write the tests:
  - `TestCaptureAdd`, porting the CLI unit tests to the package;
  - `TestWriteTools`: one subtest per tool, covering preview (writes nothing, returns the diff), the real write, and the returned `lint`;
  - `TestWriteConflictWritesNothing` (Review Focus 3);
  - `TestEvidenceAddRefusesEscapingPath` (Review Focus 4): `../x.png`, `/etc/hosts`, and a symlink out of the project, skipped on Windows;
  - `TestReadOnlyRefusesWriteCall`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. Extract `capture` first, and keep the CLI's tests green before adding the tools.
- [ ] **Step 4:** Run `make ci examples-check`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(mcp): write tools for defects, amendments and evidence`.

### Task 5: The other five skills, reference checks, docs

**Files:**
- Create:
  - `skills/gantry-file.md`, `gantry-close.md`, `gantry-pass.md`, `gantry-amend.md`, `gantry-adopt.md`;
  - `skills/refs_test.go` and `skills/mcp_test.go`, ported;
  - `docs/reference/mcp.md` and `docs/guides/agents.md`.
- Modify:
  - `skills/gantry.md` (add the "prefer the MCP tools" step);
  - `README.md` (an "Agents" section);
  - the spec: §6.9 retitled without "(roadmap)", its opening line saying what is built; §6.7's roadmap line; §7 step 4 marked built.

**Interfaces:**
- Each skill's "when an agent loads it" line is the spec's §6.9 table text, verbatim, in its `description`:
  - **`gantry-file`:** classify a disagreement between a screenshot and a ruling, then `gantry new defect` / `gantry_defect_new` with `--frame` / `frames`, after `gantry evidence add`.
  - **`gantry-close`:** discharge `owes` with `gantry close` / `gantry_defect_close`, then lint.
  - **`gantry-pass`:** `gantry new pass`, `evidence add --pass` for each capture, then read every frame (`gantry_evidence_get`) against its ruling's cell, filing defects.
  - **`gantry-amend`:** `gantry amend` / `gantry_ruling_amend` with `replaces`, assertions and evidence.
  - **`gantry-adopt`:** spec §6.10's steps, in order.
- `refs_test.go` (ported) fails when a skill or doc names:
  - a `gantry <command>` or `--flag` the CLI does not define;
  - a `gantry_*` tool `mcp.Tools()` does not list;
  - a rule ID `core.Rules()` does not list.
- `mcp_test.go` fails when a tool is missing from `docs/reference/mcp.md`.

- [ ] **Step 1:** Port the reference tests, and add a case that each of the six names in the spec's §6.9 table is an embedded skill.
- [ ] **Step 2:** Run. Expected: FAIL (five skills missing).
- [ ] **Step 3:** Write the skills and the docs.
- [ ] **Step 4:** Run `make ci examples-check web-test`. Expected: PASS. Grep for `(roadmap)` in §6.9: no hits.
- [ ] **Step 5:** Commit `feat(skills): the five workflow skills; docs for agents and MCP`.

---

## Done means

- Every Review Focus test exists and passes.
- In a fresh `gantry init` project:
  - `gantry skills install --agent claude-code` writes `.claude/skills/gantry*/SKILL.md`, six of them, and a re-run reports them unchanged;
  - `gantry skills mcp claude-code` prints a config whose command is `gantry mcp`;
  - piping `initialize`, `tools/list` and `tools/call gantry_ruling_for_platform` through `gantry mcp` returns all eleven tools and the ruling's cell.
- `make ci examples-check web-test` passes, and CI is green on the PR.
- After merge, the release is `v0.4.0`.
