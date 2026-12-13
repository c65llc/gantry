# Existing ruling authoring delivery

- **Status:** Active
- **Related:** #132

1. Write public JSON-boundary regressions for combined answer/cell/amendment edits,
   no unrelated rewrites, app override reset and atomic invalid-input refusal.
2. Add the minimal typed amend fields and source-preserving scaffold updates;
   retain metadata-only CLI parity and inherited read-only behavior.
3. Run core/scaffold and full repository gates, publish the first draft stack layer.
4. Add current-answer/platform/app controls to the existing amendment form, with
   explicit override reset, preview/save/reopen and failed-write/stale-read tests
   through the actual WASM/host boundary. Dogfood against Corten's outline-row.
5. Full gates, fresh exact-head clean bot reviews, resolved threads and green CI;
   squash merge the stack, then consume the supported UI for Corten's ruling.
