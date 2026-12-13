# Ruling save ownership verification

- **Related:** #138
- **Status:** Focused controls passed; full production gates and real authoring pending

On main 9ef59b8, a deferred real AmendForm save received the original answer,
then closed the form and erased a newer draft when it completed. Four save/
download/retry controls failed at the missing-form assertion. Five cancellation,
project/ruling/read controls failed because the old pending save kept the new
form busy. A same-batch double submit applied the amendment twice before busy
state rendered. The correction addresses these independent ownership boundaries.

All 24 focused rendered controls pass: 18 save ownership cases and six existing
content controls. They preserve newer Summary, Markdown, both platform defaults
and a Corten app override, retain the one-apply retry path, release cancelled or
replaced ownership and suppress old replies/errors. Current errors retain their
cause and recovery; unchanged successful saves still close and return focus.
Unmount controls verify replacement forms. Workspace lint and type checks pass.

The first test harness attempt needed the core package build, then an explicit
wait for automatic Preview before submitting. Those setup failures are distinct
from the recorded meaningful failures. No unchanged failed test was retried.

Full CLI/WASM/workspace/embed builds, full units/browser/native editor suites,
real Corten Preview/save/reopen, complete platform CI and exact-head review
remain required. No Android outliner runtime, VoiceOver/TalkBack or complete
platform/environment coverage is claimed. No dependencies, lockfiles, generated
outputs, CI configuration, test deadlines or capability rules changed.

## Save-owned reload correction

At 68c974d, full Go/design checks, production builds and all 767 unit cases
passed. The full browser run passed 212 cases and failed the existing outside-
answer recovery assertion on Chromium and WebKit: the new read fence hid the
current save's changed-on-disk status. Twelve existing capability skips remained;
the dependent performance case and native suites did not run. Those failures
remain recorded, without changing their assertions or deadlines.

A controlled new unit case reproduced that blank status while the other 18
ownership controls passed. The current save may now report its own reload only
while request, host, ruling and mounted lifetime still match. Four additional
controls reject reload notices after cancel, host/ruling replacement or unmount.
All 29 focused controls pass. The harness awaits the actual apply promise so the
new reload's additional async boundary is observed before assertions. Fresh full
production validation is required for this correction before merge.
