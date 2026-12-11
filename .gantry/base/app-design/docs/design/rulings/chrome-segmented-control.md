---
id: chrome-segmented-control
noun: Segmented controls
status: ruled
owner: system
cells:
  web: "A set of views or modes is a segmented control: a grey track whose chosen segment is raised, not a row of tabs or pills. The toolbar's view switcher and the right pane's Inspector and Agent tabs are segmented controls."
assertions:
  - kind: ui-test
    ref: "the toolbar holds the project menu, the view switcher, problems and the pane toggles"
    platform: web
  - kind: ui-test
    ref: "controls are the system's: buttons, segmented controls, search fields and selects at the control heights"
    platform: web
---

The view switcher in the project window's toolbar moves between the app's views; the right pane's Inspector and Agent tabs are a small one.
