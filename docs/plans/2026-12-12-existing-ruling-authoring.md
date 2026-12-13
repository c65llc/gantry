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

Native verification prerequisite (#133): replace simulated external fixture edits
and teardown restores atomically. A held native reader must retain its original
bytes, pathname readers see the replacement, staging files are removed and the
original filesystem cause is preserved. Keep native Local History enabled, all
eight suites and existing assertions/deadlines. Revalidate native completion;
the sampled/interrupted commands run is negative evidence.
