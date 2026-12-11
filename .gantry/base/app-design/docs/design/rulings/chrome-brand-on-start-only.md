---
id: chrome-brand-on-start-only
noun: Brand on the start screen only
status: ruled
owner: system
cells:
  web: "The app's icon, name and tagline appear on the start screen alone. A project window leads with the project's name; Close Project (Shift+Cmd+W, in the project menu and in the desktop app's File menu) is the way back to the start screen."
assertions:
  - kind: ui-test
    ref: "the start screen alone shows the app's icon, name and tagline"
    platform: web
  - kind: ui-test
    ref: "Close Project, in the project menu, goes back to the start screen"
    platform: web
---

The start screen has the brand header; the project window has none, and its toolbar leads with the project menu.
