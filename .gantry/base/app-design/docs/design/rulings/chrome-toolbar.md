---
id: chrome-toolbar
noun: The window toolbar
status: ruled
owner: system
cells:
  web: "Each desktop app owns its window. The titlebar shows the open project folder path and Search or Jump. The workspace bar below holds project context and persistence, the app's views, validation, and Inspector and Agent controls. The browser keeps one toolbar."
assertions:
  - kind: ui-test
    ref: "the toolbar holds the project menu, the view switcher, problems and the pane toggles"
    platform: web
amendments:
  - date: "2026-12-15"
    summary: Give desktop suite controls and project controls separate bars.
    change: answer
    replaces: none
  - date: "2026-12-15"
    summary: Show the open folder path in the titlebar and search the active app first.
    change: answer
    replaces: none
---

The top bar is the macOS drag region and reserves the traffic inset. An in-memory project uses a sandbox label in place of a folder path.

The command palette opens with Cmd+K and searches the active app first. Linked records from a sibling app can be included explicitly when their project configuration is available in the same checkout. The workspace remains fully usable with only the current app installed.
