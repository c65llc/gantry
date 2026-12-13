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
