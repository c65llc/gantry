---
id: site-contrast
noun: Site contrast
status: ruled
owner: system
cells:
  web: "Every page passes axe in both schemes, and the site's accent holds the base's contrast invariants (text-accent on the ground and on panels, text-invert on the accent, accent-high on accent-low)."
assertions:
  - {kind: ui-test, ref: "axe finds no violations in dark and light", platform: web}
---

A site picks its accent by overriding the accent tokens of site-design (README, Overrides).
The invariants run in that site's own Airframe lint, so an accent that
fails contrast fails the site's build, not just this base.
