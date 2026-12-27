---
title: "minimal: Ledger"
---

# minimal: Ledger

One row per pattern. Read its row before changing the UI it names.

## Ruled

| Pattern | Owner | Web | iOS | Android | Assertions | Open defects |
| --- | --- | --- | --- | --- | --- | --- |
| [Safe area](https://github.com/c65llc/gantry/blob/main/examples/minimal/docs/design/rulings/safe-area.md) | os | n/a | ✓ | n/a | 1 | - |
| [Tabs](https://github.com/c65llc/gantry/blob/main/examples/minimal/docs/design/rulings/tabs.md) | system | ✓ | ✓ | ✓ | 3 | - |

### Safe area

- Web: n/a: browsers inset their own chrome
- iOS: Pin bars to the safe area, never to the screen edge.
- Android: n/a: the system insets the window

### Tabs

- Web: The selected tab is underlined.
- iOS: The selected tab is filled.
- Android: The selected tab has an indicator pill.
