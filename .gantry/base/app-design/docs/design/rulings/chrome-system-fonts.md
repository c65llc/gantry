---
id: chrome-system-fonts
noun: System fonts
status: ruled
owner: system
cells:
  web: "The chrome is set in the platform's own UI font (San Francisco, Segoe UI, Cantarell or the system-ui fallback) and its own monospace; the app ships no web fonts."
assertions:
  - {kind: ui-test, ref: "the chrome uses the system's fonts and ships none", platform: web}
---

The font stacks are this base's font-ui and font-mono tokens; nothing in the chrome loads a font file.
