---
id: chrome-button
noun: Push buttons
status: ruled
owner: system
cells:
  web: "A push button is a neutral filled control with a hairline border at the control height; the default action is the primary button, near-black or near-white, never a colour. Small buttons, such as a group box's actions, use the small control height."
assertions:
  - kind: ui-test
    ref: "controls are the system's: buttons, segmented controls, search fields and selects at the control heights"
    platform: web
  - kind: ui-test
    ref: "the chrome has no colour accent: the primary button, the selection and the focus ring are grey, light and dark"
    platform: web
---

On the start screen, Open Folder… is the primary button; Open Example Project is a default button beside it.
