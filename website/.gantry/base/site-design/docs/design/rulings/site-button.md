---
id: site-button
noun: Site button
status: ruled
owner: system
cells:
  web: "Calls to action are filled with the site accent, with site-text-invert on it, and are at least @token:site-button-height tall (@token:site-button-compact-height in the header)."
assertions:
  - {kind: ui-test, ref: "the calls to action meet their minimum heights", platform: web}
---

One primary call to action per section. The header's compact variant stays
reachable by keyboard at phone widths.
