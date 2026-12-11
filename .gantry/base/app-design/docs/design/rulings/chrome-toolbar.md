---
id: chrome-toolbar
noun: The window toolbar
status: ruled
owner: system
cells:
  web: "The project window has one toolbar, which is also the title bar on macOS: the project menu (the project's name), the view switcher, the unsaved-changes and problems indicators, and the Agent and Inspector toggles. It holds no app name or brand."
assertions:
  - kind: ui-test
    ref: "the toolbar holds the project menu, the view switcher, problems and the pane toggles"
    platform: web
---

The project window's toolbar is the drag region under macOS's overlay title bar, with room left for the traffic lights (traffic-inset).
