# Browser queue foundation verification

- **Related:** c65llc/starboard#171; c65llc/starboard#177
- **Status:** Foundation; full local gates and platform CI pending

Gantry carries the same queue module, process regressions and coordinator test
as the Starboard foundation. All three queue-related checksum entries match
byte-for-byte across the isolated tool branches. Existing unrelated shell and
manifest differences are preserved. Active gate admission is unchanged; the next
layer integrates ordered admission and its real overtaking regression.

All 16 queue/coordinator cases pass locally on macOS: FIFO identity, idempotent
cleanup, stale PID/nonces, temporarily unresponsive owners, cancellation, dead
registrations, filesystem registration errors and failed collision replacement.
The Starboard first CI run passed these cases on Linux but rejected the stale
coordinator-test checksum; this branch includes its explicit manifest correction.
No failing assertion was weakened. Full builds, local gates and this repository's
current-head CI remain pending; no Windows result is claimed yet.

The queue adds per-user metadata and one loopback listener. It preserves slow
owners and reclaims only proven dead/mismatched identities. Mixed gate versions
remain exclusive; fairness requires the coordinated three-tool rollout. Ordinary
interruption remains required because this is not a process supervisor.
No dependency, lockfile, CI, test deadline or capability change is included.
