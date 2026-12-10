---
id: chrome-version-in-about
noun: Version in About
status: ruled
owner: system
cells:
  web: "The app's version is in About and nowhere else: the native About panel in the desktop app (the app menu on macOS, Help elsewhere), and About Gantry in the project menu in a browser, which also gives the license and the docs and source."
assertions:
  - kind: ui-test
    ref: "About, from the project menu, shows the version, the license and the docs and source"
    platform: web
---

@screen:app.about opens over @screen:app.project-window and closes with OK.
