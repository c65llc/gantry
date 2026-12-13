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
