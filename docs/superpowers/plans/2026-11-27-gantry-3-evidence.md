# Gantry Evidence — Implementation Plan (step 3 of §7)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Screenshots as first-class evidence. `gantry evidence add|ls|pull|verify` keep content-addressed frames in Git LFS. The evidence rung of `gantry lint` checks every frame's identity without downloading it. `core` reports each frame's state (pulled, not pulled, missing), so a UI can draw a "not pulled" tile instead of a broken image.

**Architecture:** A pure package, `internal/evidence`, owns:
- blob paths;
- LFS pointer parsing;
- frame state, decided from at most the first 1024 bytes of a blob read through `fs.FS`.

The lint rules and `core` both use it, so CLI and wasm agree. Commands that touch git or git-lfs (`add`'s commit stamp, `pull`) go through `internal/hostexec`; file writes go through `internal/osfs`. `core.Scope` returns blob paths to read *as heads*, so a browser host never reads whole images.

**Tech Stack:** Go 1.27 stdlib only, adding no dependencies:
- `crypto/sha256`;
- `image` with the `image/png`, `image/jpeg` and `image/gif` decoders, for dimensions;
- `net/http.DetectContentType` and `mime`, for types.

The web package needs only type and test updates.

**Spec:** `docs/specs/2026-11-27-gantry-design.md` §6.5 (Evidence) and §7 step 3. Read §6.5 first.

## Global Constraints

- **Storage:** Git LFS in the adopting repo, read from the local checkout. No server, no bucket, no credentials. `evidence.store.backend` stays `lfs`, the only v1 backend.
- **Blob path:** `<content>/evidence/blobs/<sha256[0:2]>/<sha256>.<ext>`. `ext` comes from the frame's MIME type:

  | MIME | ext |
  |---|---|
  | `image/png` | `png` |
  | `image/jpeg` | `jpg` |
  | `image/gif` | `gif` |
  | `image/webp` | `webp` |
  | `video/mp4` | `mp4` |
  | anything else | `bin` |

  This is the only mapping. Both writer and reader use `evidence.BlobPath`.
- **Manifest fields** (spec §6.5): `id`, `sha256`, `bytes`, `mime`, `width`, `height`, `platform`, `device`, `appearance`, `app`, `pass`, `commit`, `dirty`, `note`. The `id` is unique and kebab-case. `gantry fmt` sorts frames by id (already built).
- **LFS pointer:** text starting `version https://git-lfs.github.com/spec/v1\n` with `oid sha256:<64 hex>` and `size <n>` lines (the git-lfs spec). It is pointer-shaped only if the whole blob is under 1024 bytes and parses.
- **A frame's state is exactly one of:**
  - `pulled`: the blob is the real file;
  - `pointer`: an LFS pointer whose oid equals the manifest `sha256` and whose size equals `bytes`;
  - `missing`: no file.

  A pointer with the wrong oid or size is an `evidence-hash-mismatch` finding, and its state is `pointer`.
- **Lint never hashes whole files.** It reads at most 1024 bytes per blob, so CI needs no LFS checkout. Re-hashing pulled files is `gantry evidence verify`.
- **Never "clean" for an unchecked frame:** "N frames not pulled" is reported by name as an Info finding (`evidence-not-pulled`), never silently.
- **Parity and purity:** as in step 2. `internal/evidence` and `core` never import `os`. `core.Lint` on the same files gives the CLI's evidence findings.
- **Licensing and gates:** the SPDX header goes on every new file. `make ci examples-check web-test` stays green, with every package at 95% coverage or more.
- **No LFS objects in this repo's own git history:** don't put binary blobs under `examples/`. Example and fixture evidence lives in tests (in-memory or txtar), and blobs there are tiny or pointer text.

## Review Focus

1. **A blob that is a pulled real file but happens to be under 1024 bytes** (a tiny PNG). It is not mistaken for a pointer: the pointer check needs the `version https://git-lfs…` first line. → Task 1, `TestStateTinyRealFileIsPulled`.
2. **A manifest frame whose MIME has no mapping** (`application/pdf`). Its blob path uses `.bin` in both writer and reader, so `add` then `lint` agree. → Task 1, `TestBlobPathUnknownMIME`; Task 3, `TestAddUnknownTypeThenLint`.
3. **`evidence add` of the same image twice under two labels.** Two manifest entries, one blob file, no error. A second add under an existing label is an error naming the label, and leaves the manifest unchanged. → Task 3, `TestAddDedupesByHash`, `TestAddDuplicateLabel`.
4. **`evidence add` outside a git work tree, or with uncommitted changes.** Outside a work tree, `commit` is `""` and `dirty` is `false`, with a warning on stderr, never a failure. With uncommitted changes, `dirty: true`. → Task 3, `testdata/script/evidence_add.txtar`.
5. **A browser host passing truncated heads for every blob.** `core.Lint` and `core.Model` give the same states and findings as the CLI reading full files. → Task 2, `TestEvidenceMatchesCLI`.

---

## File Structure

```
internal/evidence/evidence.go  evidence_test.go     # BlobPath, ExtForMIME, ParsePointer, State, HeadSize
internal/lint/rules_evidence.go  rules_evidence_test.go   # the evidence rung, replacing the skips
internal/cli/evidence.go  evidence_test.go          # evidence add | ls | pull | verify
internal/hostexec/git.go                            # + Head(dir) (sha, dirty, error), LFSPull(dir, include []string) error
internal/hostexec/doctor.go                         # + an LFS-filter check
core/scope.go  core/model.go                        # Scope.Heads, Frame.state
web/core/src/types.ts  web/core/test/{keys.ts,core.test.ts}
cmd/gantry/testdata/script/evidence_{add,ls,verify,pull}.txtar
docs/rules/evidence-*.md                            # four updated, one new (evidence-not-pulled)
docs/specs/2026-11-27-gantry-design.md  README.md  docs/reference/core.md
```

---

### Task 1: `internal/evidence`, the pure frame logic

**Files:**
- Create: `internal/evidence/evidence.go`, `internal/evidence/evidence_test.go`

**Interfaces:**
- Produces:
  - `const HeadSize = 1024`
  - `func ExtForMIME(mime string) string`: the table in Global Constraints.
  - `func BlobPath(content string, f records.Frame) string`: `path.Join(content, "evidence/blobs", sha[0:2], sha+"."+ExtForMIME(f.MIME))`.
  - `type Pointer struct{ OID string; Size int64 }`
  - `func ParsePointer(b []byte) (Pointer, bool)`: true only for a well-formed pointer under `HeadSize` bytes whose first line is exactly `version https://git-lfs.github.com/spec/v1`, with `oid sha256:` followed by 64 lowercase hex characters and a decimal size.
  - `type State string`, with the values `Pulled = "pulled"`, `NotPulled = "pointer"` and `Missing = "missing"`.
  - `func Inspect(fsys fs.FS, name string) (State, Pointer, error)`. It opens `name`: not-exist gives `Missing`; otherwise it reads up to `HeadSize` bytes, and if they parse as a pointer returns `NotPulled` and the pointer, else `Pulled`. Any other I/O error is returned.
  - `func Hash(r io.Reader) (sha string, n int64, err error)`: hex SHA-256 and the byte count.

- [ ] **Step 1:** Write the tests:
  - `TestExtForMIME` (every row of the table, plus `text/plain` → `bin`);
  - `TestBlobPath` (`ab12…`, `image/png` → `docs/design/evidence/blobs/ab/ab12….png`);
  - `TestBlobPathUnknownMIME` (Review Focus 2);
  - `TestParsePointer`, a table covering: valid; uppercase hex rejected; 63-hex oid rejected; missing size; wrong version line; over 1024 bytes;
  - `TestInspect` over a MemFS: a missing file → `Missing`; pointer text → `NotPulled` with the oid; PNG bytes → `Pulled`;
  - `TestStateTinyRealFileIsPulled` (Review Focus 1: a 67-byte PNG is `Pulled`);
  - `TestHash` (`"abc"` → `ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad`, 3).
- [ ] **Step 2:** Run `go test ./internal/evidence/`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `go test ./internal/evidence/ && make ci`. Expected: PASS. Extend archtest so `internal/evidence` may not import `os`.
- [ ] **Step 5:** Commit `feat(evidence): blob paths, LFS pointers and frame state`.

---

### Task 2: The evidence lint rung, plus core state and Scope heads

**Files:**
- Modify:
  - `internal/lint/rules_evidence.go`: replace the four `Skip` registrations with real rules and add a fifth;
  - `core/scope.go`: `ScopeResult.Heads`;
  - `core/model.go`: `Frame.State`;
  - `web/core/src/types.ts`, `web/core/test/keys.ts`, `web/core/test/core.test.ts`;
  - `docs/rules/evidence-blob-missing.md`, `evidence-hash-mismatch.md`, `evidence-not-lfs.md`, `evidence-unreferenced.md` (drop "not yet available", describe the behaviour);
  - `docs/reference/core.md`.
- Create: `internal/lint/rules_evidence_test.go`, `docs/rules/evidence-not-pulled.md`, `core/evidence_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces these rules, all in the evidence rung (`lint` now runs it):

  | Rule | Kind | Fires when |
  |---|---|---|
  | `evidence-blob-missing` | correctness | `Inspect` gives `Missing`. File is the manifest, Path is `frames[i]`, the message names the frame id and the blob path. |
  | `evidence-hash-mismatch` | correctness | A pointer's OID differs from `sha256`, or its Size from `bytes`. The message names both values. |
  | `evidence-not-lfs` | correctness | The manifest has at least one frame, and the project-root `.gitattributes` has no line whose pattern matches `<content>/evidence/blobs/x/y.png` (doublestar) with `filter=lfs`. File is `.gitattributes` (or the manifest when that file is absent). One finding per project. |
  | `evidence-unreferenced` | quality, default warn | A frame cited by no defect `frames`, no amendment `evidence`, no `@evidence:` ref, and with an empty `pass` field. A frame tagged with a pass counts as referenced, because a pass's frames are the entries tagged with its ID (spec §6.3). |
  | `evidence-not-pulled` | quality, default info | One finding when one or more frames are in state `pointer`. The message is `N frames not pulled: id1, id2, …` (the first 10, then `…and K more`) followed by `run gantry evidence pull`. |

  Examined counts are honest: the number of frames inspected, and 1 for `evidence-not-lfs` when the manifest has frames, else 0.
- `core.ScopeResult` gains `Heads []string` (JSON `heads`): the blob path of every manifest frame present in the listing, sorted.
  - Hosts read these files' first `evidence.HeadSize` bytes only and pass them in `Files`.
  - `Read` never contains blobs, as now.
  - Document in core.md: "A blob may be passed truncated to its first 1024 bytes; core reads only LFS pointers from it."
- `core.Frame` gains `State string` (JSON `state`): `pulled`, `pointer` or `missing`, computed with `evidence.Inspect` over the loaded files.

- [ ] **Step 1:** Write the tests:
  - **Lint units:** one per rule over a MemFS (real blob, pointer, wrong-oid pointer, wrong-size pointer, missing blob, no `.gitattributes`, an LFS line that doesn't match, a matching line, an unreferenced untagged frame, a tagged frame, a cited frame). Each asserts rule, File, Path and message substring.
  - `TestEvidenceNotPulledListsNames`: 12 pointer frames give one Info finding naming 10 and `…and 2 more`.
  - `TestEvidenceRungExamined`.
  - `core/evidence_test.go`:
    - `TestScopeHeads`: a listing with the manifest, two blob paths and one stray blob not in the manifest gives `Heads` of exactly the two.
    - `TestModelFrameState`: pulled, pointer and missing.
    - `TestEvidenceMatchesCLI` (Review Focus 5): write a temp project to disk with real tiny PNG blobs, pointer blobs and one missing blob. Run `cli.Run(… "lint", "--json")`. Build `Files` from `Scope`'s `Read`, plus each `Heads` file truncated to 1024 bytes. Assert `core.Lint`'s evidence-rung diagnostics and tally rows equal the CLI's, and that `Model` frame states are `pulled`, `pointer` and `missing` as written.
  - **Web:**
    - `keys.ts` adds `state` to `FRAME`;
    - `core.test.ts` adds `evidence frames match keys`, building `Files` in-memory with a manifest of 2 frames (one pointer, one missing). The `FRAME` key list is now checked against real output (remove the "tsc only" comment).
- [ ] **Step 2:** Run `go test ./internal/lint/ ./core/`. Expected: FAIL.
- [ ] **Step 3:** Implement. Remove the `skipEvidence` constant and its tally behaviour. Write `docs/rules/evidence-not-pulled.md` with the four required sections; the docs gate enforces it.
- [ ] **Step 4:** Run `make ci examples-check web-test`. Expected: PASS. The examples have no manifest, so their evidence tally rows show `examined 0`.
- [ ] **Step 5:** Commit `feat(lint): the evidence rung checks every frame without downloading it`.

---

### Task 3: `gantry evidence add`

**Files:**
- Create: `internal/cli/evidence.go`, `internal/cli/evidence_test.go`, `cmd/gantry/testdata/script/evidence_add.txtar`
- Modify: `internal/cli/commands.go` (register the `evidence` group), `internal/hostexec/git.go` (`Head`)

**Interfaces:**
- Consumes: Task 1 (`Hash`, `BlobPath`), `format.File` for the manifest, `osfs` for writes.
- Produces:
  - `func hostexec.Head(dir string) (sha string, dirty bool, err error)`. It runs `git rev-parse HEAD` and `git status --porcelain --untracked-files=no`. Outside a work tree it returns `ErrNotWorkTree`, a new sentinel.
  - The CLI command `evidence add <file>... --platform P --appearance A [--pass ID] [--device D] [--app APP] [--label L] [--note N]`. Per file:
    1. Hash it, and get `bytes`.
    2. Get `mime` from `http.DetectContentType` on the first 512 bytes. If that gives `application/octet-stream`, use `mime.TypeByExtension`. Strip parameters.
    3. Get `width`/`height` from `image.DecodeConfig` for png, jpeg and gif, and 0 otherwise.
    4. The label defaults to `<pass>-<platform>-<appearance>-<stem>`, joined with `-`, skipping empty parts, lower-cased, with runs of non-`[a-z0-9]` collapsed to `-`. `--label` is allowed only with a single file.
    5. Stamp `commit`/`dirty` from `Head`. If it returns `ErrNotWorkTree`, warn `gantry: not a git work tree; frames carry no commit` and use `""`/`false`.
    6. Write the blob to `BlobPath` if it's absent; dedupe by hash.
    7. Append the frame and rewrite `<content>/evidence/manifest.yaml` canonically.
    8. Print `added <id> (<sha[0:12]>, <w>x<h>)` per frame and a reminder line: `git add` the manifest and blobs; LFS stores the blobs.
  - Validation happens before writing anything:
    - `--platform` must be configured and `--appearance` must be in `appearances`;
    - `--pass` must exist if given, and `--app` must be configured if given;
    - every label must be kebab-case and new;
    - every file must be readable.

    Any failure exits 2 (usage) or 1 (a validation finding, naming it) and writes nothing.

- [ ] **Step 1:** Write the tests:
  - `TestAddRecordsAFrame` (tiny PNG: sha, bytes 67, mime `image/png`, w/h, path, manifest canonical);
  - `TestAddDedupesByHash` (Review Focus 3);
  - `TestAddDuplicateLabel` (Review Focus 3: exit 1, manifest byte-identical);
  - `TestAddValidation` (unknown platform, appearance, pass or app, and a bad label → nothing written);
  - `TestAddUnknownTypeThenLint` (Review Focus 2: a `.pdf` gives a `.bin` blob, and `lint` has no `evidence-blob-missing`);
  - `TestHeadOutsideWorkTree`, `TestHeadDirty` (temp git repos);
  - `evidence_add.txtar` (Review Focus 4): inside a git repo the frame carries the HEAD sha and `dirty: false`, then `dirty: true` after editing a tracked file; outside a repo there's a warning on stderr and `commit: ""`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make ci examples-check`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(cli): gantry evidence add`.

---

### Task 4: `gantry evidence ls`, `pull`, `verify`

**Files:**
- Modify: `internal/cli/evidence.go`, `internal/cli/evidence_test.go`, `internal/hostexec/git.go` (`LFSPull`)
- Create: `cmd/gantry/testdata/script/evidence_{ls,verify,pull}.txtar`

**Interfaces:**
- Produces:
  - **`evidence ls [--pass ID] [--json]`.** Text output is one frame per line: `<id>  <state>  <platform>/<appearance>  <pass>  <w>x<h>`. `--json` gives an array of objects with the `core.Frame` fields, including `state`. With no frames it prints nothing and exits 0.
  - **`evidence verify [--pass ID]`.**
    - Re-hashes every pulled frame with `evidence.Hash` and compares the hash and byte count with the manifest. A mismatch is `evidence-hash-mismatch`.
    - Pointer frames are checked as in lint, without hashing, and counted.
    - Missing frames are `evidence-blob-missing`.
    - Output goes through the lint reporters, with an `evidence` tally row named `verify`.
    - Exits 1 on any error. Ends with `verified N pulled, M not pulled`.
  - **`hostexec.LFSPull(dir string, include []string) error`** runs `git lfs pull --include=<comma-joined, root-relative paths>`. Errors wrap git's stderr.
  - **`evidence pull [--pass ID]`** pulls exactly the pointer frames' blob paths (filtered by pass), then prints `pulled N frames`. With nothing to pull it prints `nothing to pull` and does not call git. A missing `git-lfs` gives exit 2, naming `git lfs install`.

- [ ] **Step 1:** Write the tests:
  - `TestLsTextAndJSON`;
  - `TestVerifyDetectsATamperedPulledFile` (write a PNG, add it, overwrite the blob with other bytes → exit 1, `evidence-hash-mismatch`);
  - `TestVerifyCountsPointers`;
  - `TestPullNothingToPull` (no git call: inject the runner as `doctor` does);
  - `TestPullPassesIncludes` (a fake runner receives `lfs pull --include=docs/design/evidence/blobs/ab/ab….png`);
  - the txtars cover the user-visible lines.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make ci examples-check`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(cli): gantry evidence ls, pull and verify`.

---

### Task 5: Doctor's LFS filter check and the docs

**Files:**
- Modify:
  - `internal/hostexec/doctor.go` and its tests: a sixth check, `lfs filter`;
  - `cmd/gantry/testdata/script/doctor.txtar`;
  - `docs/specs/2026-11-27-gantry-design.md`: §6.5 retitled from "Evidence (roadmap)" to "Evidence", its first line stating what's built; §6.4's rung sentence says lint runs the evidence rung; §7 step 3 marked built;
  - `README.md`: an "Evidence" section showing `evidence add`, `lint`, `pull`, `verify`;
  - `docs/reference/core.md`: `heads` and `state`.

**Interfaces:**
- The `lfs filter` check is OK when `git config --get filter.lfs.process` or `filter.lfs.clean` prints a non-empty value. On failure the detail is `run git lfs install`. It needs the work tree, like checks 3–4, so it reports `not a git work tree` when check 2 fails.

- [ ] **Step 1:** Write the tests: `TestDoctorLFSFilter` (fake runner: set gives ok, unset gives FAIL with `run git lfs install`). The doctor txtar gains the line under `[exec:git-lfs]`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement, and edit the docs.
- [ ] **Step 4:** Run `make ci examples-check web-test`. Expected: PASS. Grep the repo for "evidence rules land in plan 3" and "not yet available": no hits.
- [ ] **Step 5:** Commit `feat(doctor): check the LFS filter; docs for evidence`.

---

## Done means

- Every Review Focus test exists and passes.
- `gantry evidence add` → `git add` → `gantry lint` is clean on a fresh project with frames in each of the three states. An end-to-end txtar holds this: `add` two frames, replace one blob with its pointer text, delete the other, and `lint` shows exactly one `evidence-blob-missing` and one `evidence-not-pulled`.
- `core.Lint`/`Model` give the CLI's evidence findings from 1024-byte heads.
- `make ci examples-check web-test` passes, and CI is green on the PR.
- After merge, the release is `v0.3.0`.
