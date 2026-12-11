---
id: chrome-no-accent
noun: No colour accent in the chrome
status: ruled
owner: system
cells:
  web: "The chrome has no accent hue. The primary button is neutral near-black in light and near-white in dark; selection, focus, the current view and the selected row are grey; links are underlined. Only the error and warning glyphs are red and amber."
assertions:
  - kind: ui-test
    ref: "the chrome has no colour accent: the primary button, the selection and the focus ring are grey, light and dark"
    platform: web
---

Each app's chrome reads this base's tokens through its web/app/airframe.yaml, and this base's chrome-no-hue invariant (design-system/invariants.yaml) rejects any hue outside the status colours. A pressed or selected state is a grey fill or a raised segment. What the app shows as content (a canvas, a state's dot, a token's swatch) may have colour; the chrome around it does not.
