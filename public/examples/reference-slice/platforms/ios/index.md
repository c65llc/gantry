---
title: "reference-slice: iOS"
---

# reference-slice: iOS

## Rulings

### [Editability](https://github.com/c65llc/gantry/blob/main/examples/reference-slice/docs/design/rulings/editability.md)

Tap the text to edit it in place.

### [Mobile tab bar](https://github.com/c65llc/gantry/blob/main/examples/reference-slice/docs/design/rulings/mobile-tab-bar.md)

App-drawn capsule of five destinations, with the accent circle for New to its right.

### [Naming labels](https://github.com/c65llc/gantry/blob/main/examples/reference-slice/docs/design/rulings/naming-labels.md)

Navigation titles use the short name, written as one word.

## Primer

- <a id="primer-ios-tab-bar-safe-area"></a>**tab-bar-safe-area**
  - ❌ Pin the tab bar to the screen edge.
  - ✅ Pin it to the bottom safe area.
  - Reference: tests/ios/TabBarIOSTests.swift
  - Why: The home indicator overlaps a bar pinned to the edge on a small phone.

## Open defects

No open defects.
