# Ruling save ownership verification

- **Related:** #138
- **Status:** Full production gates and real Corten authoring passed; current-head CI/review required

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

## Completed production verification

At 848bb4cb7acf1396a4872e1131f944f1941c0bf4, the full local Go/design gate
and complete CLI/WASM/workspace/embed builds passed, followed by ten coordinator
cases, all 772 units (50 core, 548 app, 174 extension), all 215 browser cases
including the isolated performance project, and all 63 native macOS editor cases
in eight suites. Twelve existing browser capability skips remain unchanged. The
original outside-source assertions and their deadlines now pass unchanged.

Real Corten records were opened in the production browser build. A test-only
transport observer held one actual worker edit reply for the earlier save; newer
Summary, Markdown and macOS/Android defaults remained editable and survived
completion. The refreshed Preview included the first saved answer as its base,
then a second save and page reload/reopen preserved the newer values with exactly
two amendments. Unrelated records, cells, assertions and history were unchanged;
runtime errors were empty. Probe content stayed in the memory host: the Corten
workspace was checked unchanged. Its config has no app variants; app override
controls are covered by rendered unit and full browser/native fixture suites.

Visual inspection of the first probe exposed missing native assertion files in
its input fixture and a capture scrolled below the controls. The complete probe
includes those source files, requires no assertion-unresolved preview diagnostic,
and captures the actual current-answer/platform controls before and after reopen.
Both content captures were inspected. This corrects the evidence fixture rather
than any product validation rule. No pixel baseline was regenerated.

Main's merge-queue workflow was integrated afterward. All web, Go/module and
design source is byte-identical to 848bb4c; only CI/Makefile/queue-test/docs changed.
The expanded local gate is recorded separately. Current-head platform CI, clean
completed automated review and resolved threads remain required before merge.
Native outliner foreground/IME/assistive-technology acceptance remains separate.

## Review correction: cancellation during an outstanding write

The clean production results above precede this correction and do not certify
it. Review exposed a missing Retry save after closing a pending amendment.
New regression tests fail on both newer and unchanged cancelled failed writes,
and on unchanged cancelled success leaving an already-saved draft. The fix
keeps the applied write locked across close/reopen, while preserving editable
fields, and separates its retained-write bookkeeping from stale UI completion.
All 32 focused rendered controls pass; full build, production dogfood and full
local/browser/native gates remain pending for the corrected source.

The first corrected-source full run at 50435a8 passed CLI/WASM builds, then
workspace type checking caught the regression helper returning dispatchEvent's
boolean from act. Its callback now explicitly returns void. The cancellation
control also waits for a fresh completed Preview before testing the pending
write lock: the old 40523bd source fails six controls, while the correction
passes all 32. This strengthens readiness evidence rather than relaxing it.
The failed full-run receipt is retained; browser/native stages had not run.
