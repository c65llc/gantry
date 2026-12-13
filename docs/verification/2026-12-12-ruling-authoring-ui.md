# Existing ruling content authoring UI verification

- **Status:** Full local gates and actual Corten dogfood passed; CI/review required
- **Related:** #132; c65llc/corten#35

Current-answer and platform/app fields now enter amendment operations through
labelled native textareas and inheritance controls. Metadata, body and cell
updates derive from the latest parent draft, preserving multiple changes in one
render batch. Enabling an app override copies the latest platform default.
Explicit app reset intent reaches core even without a baseline snapshot.
Existing retained-save behavior, preview ownership and disk-stamp checks remain.

Regressions failed before model/reset, keyboard-order and batched-update fixes.
The unchanged keyboard cases enforce Summary then Replaces and Enter-to-save.
Actual WASM/host cases cover preview/save/reopen, app reset, unrelated cells,
failed-write/retry exactly once, outside-file refusal and invalid-default refusal.

The complete 2dd96603e7c734d052535ea3d818180a06419092 gate passed:
make ci, CLI/WASM/workspace builds/lint, all 749 units (50 core, 525 app,
174 extension), 18 targeted browser cases and 215 full browser cases including
performance (12 existing capability skips), plus all 63 native cases in eight
suites. Native controls edit answer/default/app content in both buffer and disk.
The fixture helper uses atomic replacement after reproducing a concurrent file
copy/truncation failure; original failures remain recorded.

Actual Corten production-UI dogfood at that same source passed on 2026-12-13:
batched metadata/body/macOS/Android defaults, Preview/Save, a real page reload and
reopen, one new amendment, preserved unrelated files/cells/assertions/history,
and blank-Android-default refusal without a write. Only the resulting Corten
ruling file was exported after every check. Both authoring/reopened screenshots
were inspected; the current-answer field has ten rows and about 197px height.
Corten has no app variants; app override/reset evidence comes from fixtures.

Two earlier driver failures remain evidence: missing required Replaces metadata
prevented the invalid-value probe reaching its intended check; a same-page helper
then toggled an already-open form closed. The corrected driver supplies metadata
and actually reloads the page. No product assertion or timeout was relaxed.

Integration e9e62ebecf05118fdc7aabcef46c2f276da9239f preserves the rebased
remote history and has an entirely byte-identical tree to tested 2dd9660. The
following record update is documentation only. Current-head CI Gate, all checks,
a clean exact-head automated review and resolved threads remain required.
No dependencies, lockfiles, source grammar or CI configuration changed. Manual
native Corten macOS QA, desktop packaging, all environment combinations and
assistive-technology certification remain outside this authoring proof.
