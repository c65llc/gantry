---
id: chrome-no-footer
noun: No footer
status: ruled
owner: system
cells:
  web: "No window has a footer or status line of links: the version, the docs and source links and the offline note are in About, and lint lives in the toolbar's problems indicator."
assertions:
  - kind: ui-test
    ref: "there is no footer: no version, docs or offline line in the window"
    platform: web
---

Neither @screen:app.open nor @screen:app.project-window has a contentinfo landmark.
