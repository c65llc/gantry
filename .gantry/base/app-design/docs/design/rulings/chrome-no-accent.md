---
id: chrome-no-accent
noun: No colour accent in the chrome
status: ruled
owner: system
cells:
  web: "Structural surfaces, primary actions, navigation, and row selection are achromatic. Desktop may use colour for 16px app glyphs, semantic status, canvas focus, and user content. Pair status colour with text or an accessible name."
assertions:
  - kind: ui-test
    ref: "the chrome has no colour accent: the primary button, the selection and the focus ring are grey, light and dark"
    platform: web
amendments:
  - date: "2026-12-15"
    summary: Reserve hue for desktop glyphs, paired status, focus on the canvas, and content.
    change: answer
    replaces: none
---

Each app reads the shared colours through its Airframe configuration. The chrome-no-hue invariant reserves colour for declared status roles, app glyphs, and canvas focus. Desktop text contrast is held against its neutral panels and selected surfaces.
