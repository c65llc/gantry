# Existing ruling content authoring UI verification

- **Status:** Focused model/control tests and workspace lint/type checks passed; browser and full gates pending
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
