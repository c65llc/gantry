# Existing ruling content authoring UI verification

- **Status:** Full browser/workspace/native gates passed; Corten dogfood remains pending
- **Related:** #132; c65llc/corten#35

The model regressions failed first because current-answer and cell fields were
not included in amendment operations. All 15 model/control tests now pass. They
cover an explicitly empty body, changed defaults, app reset, reverting edits,
Unicode/whitespace preservation in the operation, literal prototype-like app names,
initial inherited values and reset-only handling of orphan app overrides.

The form uses native labelled textareas and inheritance checkboxes inside the
existing retained-save fieldset. It sends only changed content, keeping the
existing preview request ownership, disk stamp checks and retry path. The existing
metadata-only golden remains unchanged. No dependencies, grammar, lockfile or CI
configuration changes are introduced.

Actual WASM/host browser tests cover preview/save/reopen, preserving unrelated
profile and app values, failed write/retry exactly once, outside-file refusal and
invalid-default refusal. These tests are written but their results are pending.
No manual Corten dogfood, desktop packaging or assistive-technology certification
is claimed yet. The first core layer alone does not close the authoring gap.

The eight new Chromium/WebKit WASM/host cases passed first. The full run then
passed 212 cases and failed the two existing keyboard-entry cases: the content
fieldset had moved ahead of Summary in native tab order. Content now follows the
amendment metadata, preserving Summary → Replaces and Enter-to-save. The existing
keyboard assertions are unchanged, and both failed traces are retained. Twelve
existing capability cases skipped; the dependent performance case did not run.
A native VS Code panel case also verifies answer/default/app edits in both buffer
and disk, then app reset without changing the answer, default or another app.
Full corrected browser/native verification remains pending.

Native-case preparation also exposed a helper bug: without an original ruling
snapshot, a requested app reset was discarded as if it already inherited. The
new failing regression now passes, and all 16 focused model/control cases pass.
Known-baseline no-op filtering is retained; unknown-baseline reset intent reaches
core for authoritative validation.

Final UI validation passed at c431f5e: full make ci, 18 focused content/keyboard
browser cases and 215 full browser cases including performance (12 existing
capability skips), plus all eight native suites (63 cases including content/reset).
After inheriting the fixture repair, 151ab69 passed the complete workspace gate
(50 core + 174 extension + 523 app cases) and all 63 native cases again. Only
fixture tests and verification docs differ; production UI/core sources are
byte-identical. Corten authoring dogfood, manual visual inspection and full
assistive-technology certification are not claimed yet. Current-head CI and
automated review remain required before merge.

## Batched field ownership

Two new regressions reproduced lost updates when body, platform defaults and app
inheritance changed before a rerender, and when content followed a metadata edit
in the same batch. Content callbacks now derive their patch from the latest
parent draft. Enabling an app override copies the latest platform default. The
18 focused control/model cases and workspace lint/typecheck pass. Full build,
browser and native validation of this follow-up remains pending.
