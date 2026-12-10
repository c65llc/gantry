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

The view switcher in the toolbar of @screen:app.project-window moves between @screen:app.ledger, @screen:app.defects and @screen:app.compare; the problems indicator beside it opens Lint.
