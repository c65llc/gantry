# Existing ruling authoring: core verification

- **Status:** Consumer regressions passed; exact-head full gates recorded in PR
- **Related:** #132

Public JSON-boundary tests failed first because body/cell fields were ignored and
invalid named changes were accepted. The additive typed amend fields now update
current Markdown, platform defaults and app overrides together with history.
Tests cover Unicode, profile metadata/comments, unchanged platforms/apps/body,
individual/final app resets, scalar conversion, new/missing cells, explicit body
clearing, invalid JSON types, unknown/blank targets, late-batch rollback and
inherited read-only refusal. Existing core/scaffold and metadata-only CLI parity
tests pass. No new dependency or record grammar is introduced.

The core still receives files/date and returns changes without I/O or a clock.
Named invalid cell inputs return ErrInvalidRulingChange with the next step.
The existing source loader rejects YAML aliases/merges before editing; this layer
does not add a private alternate syntax or bypass source validation.

The PR evidence table records full Go race/coverage/lint, WASM, web and native-panel
results and tested SHAs. This layer does not implement or certify the UI controls,
failed host writes or stale-read save/reopen path for normative content. The next
layer must exercise those through actual WASM/host/UI and dogfood Corten before
#132 is closed. Whole-body Markdown editing trades granular section controls for
a single visible field; unrelated sections stay when the caller leaves them in
that field or omits body changes.

The first full Go gate exposed an internal/scaffold package coverage gap (84.7%):
consumer tests exercise that boundary but do not instrument it in its own package
profile. Direct public-scaffold tests now cover preserved source/profile metadata,
individual/final resets, missing cells and atomic input refusal. A reset of an app
already inheriting also failed a source-fidelity regression by materializing a
platform mapping; it now preserves the scalar cell. No coverage floor or test
assertion was reduced.
