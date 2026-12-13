# Merge queue verification

Tracked in https://github.com/c65llc/gantry/issues/139.

- Tests first reproduced missing queue event/review boundary and incorrect group routing.
- Node workflow tests: 3 PASS, using existing project tooling; no new package dependencies.
- actionlint: PASS for the changed CI workflow.
- Full remote build/test matrices remain required before merge.

Not yet verified: active queue ruleset, live merge_group check execution, actual
queued merge. Enable the queue only after this compatible workflow lands; record
the settings and resulting check/merge URLs in the tracking issue.
