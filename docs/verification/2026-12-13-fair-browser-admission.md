# Fair admission integration verification

- **Related:** c65llc/starboard#171; #142
- **Status:** Focused controls pass; full gates and platform CI pending

Layer 1 at 3b5f1599609d600832aff6f3beb121dd191915b7 passed full make ci
and make web-test: 20 coordinator/queue controls, 769 workspace units and 219
browser cases, including serial performance, with 12 unchanged capability skips.
Its published evidence-only head is 88eb68ce610f72c87ef4c26afbf12709b5aa3877.
Those results precede this active-admission integration.

Real-process RED controls reproduce a later contender overtaking an older
waiter, a peer reset killing the owner, and an idle resource peer retaining a
completed command's lease. The integrated source passes all 23 process cases.
The actual queue module reports 99.39% lines, 83.54% branches and 100% functions
with the unchanged enforced 95% line floor. The new CI governance control fails
before configuration and passes after the approved patch: existing OS jobs use
the root web test's actual process command and supported Node version.

No retry, deadline, capability guard, dependency or baseline was changed. Full
production builds, browser/native editor checks, current-head CI, Windows queue
behavior and clean automated review are not yet verified for this integration.
Mixed legacy gates remain exclusive; only updated registrations share fair order.

## Current integrated source

Tested implementation: `f38020d589c808ab93daf9e16b03a59fa7ae0a93`.
A deterministic reset-observation regression reproduced a finishing older peer
resetting its admission probe. The foundation correction preserves that peer's
registration for the next check and reports the original cause. The integrated
source now passes all 24 process controls and four CI governance controls, with
99.42% line, 83.95% branch and 100% function coverage against the unchanged 95%
line floor. The approved existing-job macOS/Linux/Windows checks are included;
no runner jobs were added.

`make web-test` passed CLI/WASM/workspace production builds, lint/types, 769 units
(50 core, 545 app, 174 extension) and 219 browser tests, including serial
performance, with 12 unchanged capability skips. `make vscode-test` passed all
63 native macOS tests across eight suites. Both ran through the shared resource
coordinator, without bypassing its port or stopping another owner.

The full Go/design gate remains blocked by the published Airframe v0.23.0 module
ZIP: the ordinary Go downloader rejects its Unicode fixture directory, even
when the downstream command pins v0.22.0. Airframe #263 is merged and its exact
merged archive passes Go ZIP validation, but a valid newer release is still
required. No real checksum policy was disabled or unchanged failing gate retried.
Current-head integration CI, Windows/Linux queue behavior and mixed-version
rollout remain unverified. Keep this layer draft until the upstream release
repairs the full local gate and all required CI and automated review pass.

## Upstream packaging repair verified

Owner-approved Airframe v0.24.0 at b9edfeee3895 downloads through the public Go
proxy with checksum verification enabled. Full `make ci` now passes at 3710501,
including the previously failing pinned Airframe command. This retry followed
the upstream fix; no checksum workaround or assertion changes were used.
Current-head CI and automated review remain required before merge.

## Foundation merged and integration refreshed

Foundation #142 merged as f2288ef after the draft-preservation fix #141. Stack
synchronization retargeted this layer to main. At synchronized implementation
`7dd8466ee66c798963f1c4bf42422bb5ad9cc961`, full `make ci` passes. Fresh
`make web-test` passes CLI/WASM/production builds, lint/types, 775 units
(50 core, 551 app, 174 extension) and 219 browser tests, including isolated
performance, with 12 unchanged capability skips. All 63 native macOS tests in
eight suites pass through the same resource coordinator. All 24 process and
four CI governance controls pass with the unchanged 95% queue line floor.

The final commit only records this refreshed proof. Current-head CI and automated
review remain required. Linux/Windows queue behavior is verified by the approved
existing-job matrix, not by these macOS local receipts; mixed legacy gates remain
exclusive and fair order covers updated registrations only.
