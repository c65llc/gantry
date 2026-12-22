# Ruling read-input verification

- **Related:** #207
- **Scope:** Public opt-in delivery layer; execution results belong to exact PR heads
- **Spec:** ../specs/2026-12-20-read-inputs.md

## Contract under test

`gantry_ruling_for_platform` accepts optional boolean `includeInputs`. Omitted
and false calls preserve the legacy successful result shape and ruling edit
version. True calls add versioned source observations from the same loaded
model, bound to the validated ruling/platform/app context. `recordVersion`
remains an edit precondition and is not an aggregate dependency version.

The observer captures actual files, bounded prefixes, directory membership,
optional absence and consumed portable stat fields. The coordinator retains the
actual project/base mapping, checks provider selection, seals all scopes and
releases owned providers exactly once. Changed, incomplete, unsupported or
over-limit reads refuse instead of returning partial metadata. The standalone
encoded metadata has an 8 MiB limit, including context; framing and the answer
are separate. Original causes/findings remain in quoted local audit data and
unfenced errors use server-written guidance.

## Required current-head evidence

- Full unchanged `make ci`: race tests, coverage floors, lint, WASM vet, headers,
  formatting, tidy, CLI build/strict examples and Node resource lifecycle tests.
- Public tool tests: opt-in/schema/false compatibility, validated query context,
  output bound, source mutation, unsupported and uncached providers, original
  audit causes, safe public errors and older fenced transport.
- Six compiled read-only process controls in both macOS/Android outliner
  contexts: baseline, new defect discovery, linked primers, independent Mac
  Unicode primer edit, defect edit and exact restoration. Independently compare
  reported digests, lengths, directory/missing/stat observations with provider
  data. Verify no source bytes/modes/mtime/inventory or cache writes from reads.
- Compiled base controls: an owned pinned Git base with no own records, immutable
  results after working-tree edits, an explicit local override, and uncached
  refusal without fetching or cache creation. Compare Git observations with
  actual `git show`/`ls-tree` data and preserve exact edit-version semantics.
- Existing selected web/design/site/VSCode/package/desktop CI lanes and a clean
  completed current-head automated review with all threads resolved before
  normal squash merge. Per-layer scoped verification accompanies this record.

## Retained findings and corrections

Failing-first tests exposed untracked entry metadata, invalid portable names,
copy/budget mistakes, nil stat transitions, mixed optional-absence/close causes,
provider cleanup on rejection, alias helper routing and root/provider changes.
The original direct host-provider import failed WASM vet; the inward optional
`BaseReader` contract corrected that dependency. A compiled base-only fixture
then exposed a second files-only model reload losing inherited records. The
shared `ModelLoaded` projection preserves the original loaded project without
fake marker files or live provider reads.

Automated review additionally reproduced lost directory fallback close errors
and symlink entry metadata following targets. The appended observation fix owns
fallback closes and explicitly refuses link-entry `Info`; portable and actual
Unix tests cover intact/dangling targets. Corten owned snapshots reject links.
All original failures remain retained evidence and are not counted as passes.

The normal web gate initially exceeded both unchanged raw and compressed WASM
budgets. Same-input measurements showed `-O1 --shrink-level=1` meets both existing
limits; the product Makefile adopts that setting. No budget, dependency, lock,
workflow or coverage floor is changed. Earlier complete-feature gates at
`8a6c44e`/`87b6fef` and compiled controls at `d491c01` are historical evidence;
the newly composed head requires its own exact-commit results in the PR.

## Limits and remaining product work

Sealing is optimistic stable-read validation, not an arbitrary provider
transaction. Capability implementations are trusted extensions; consumers
needing atomic source authority must supply an immutable owned snapshot. The
metadata is not a capability to reopen providers in another environment.

This work does not establish Corten's aggregate reader, owned snapshot authority,
assembly, Rust/TSX generation, CLI/native adoption or full authoring matrix. It
does not establish native selection ownership, event payload consumption, AT,
IME, scene/save-panel or performance acceptance. No cloud/collaboration work,
new dependencies or runner jobs are included. Those remain explicit follow-up
requirements for the broader macOS + Android framework POC.
