---
title: "reference-slice: Ledger"
---

# reference-slice: Ledger

One row per pattern. Read its row before changing the UI it names.

## Ruled

| Pattern | Owner | Web | macOS | iOS | Android | Windows | Assertions | Open defects |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| [Editability](https://github.com/c65llc/gantry/blob/main/examples/reference-slice/docs/design/rulings/editability.md) | os | n/a | ✓ | ✓ | n/a | n/a | 2 | - |
| [Mobile tab bar](https://github.com/c65llc/gantry/blob/main/examples/reference-slice/docs/design/rulings/mobile-tab-bar.md) | split | n/a | n/a | ✓ | n/a | n/a | 1 | - |
| [Naming labels](https://github.com/c65llc/gantry/blob/main/examples/reference-slice/docs/design/rulings/naming-labels.md) | system | n/a | ✓ | ✓ | n/a | n/a | 2 | - |

### Editability

- Web: n/a: the web app is not part of this slice
- macOS: Click the text to edit it in place.
- iOS: Tap the text to edit it in place.
- Android: n/a: the Android app is not part of this slice
- Windows: n/a: the Windows app is not part of this slice

### Mobile tab bar

- Web: n/a: the phone-width web app uses the bottom bar of the mobile shell
- macOS: n/a: no compact width
- iOS: App-drawn capsule of five destinations, with the accent circle for New to its right.
- Android: n/a: Android uses the system navigation bar
- Windows: n/a: no compact width

Latest amendment 2026-09-15: New is a prominent control to the right of the capsule.

### Naming labels

- Web: n/a: the web app is not part of this slice
- macOS: Window titles use the short name, written as one word.
- iOS: Navigation titles use the short name, written as one word.
- Android: n/a: the Android app is not part of this slice
- Windows: n/a: the Windows app is not part of this slice
