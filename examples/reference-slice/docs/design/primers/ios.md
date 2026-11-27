---
platform: ios
lines:
  - id: tab-bar-safe-area
    wrong: Pin the tab bar to the screen edge.
    right: Pin it to the bottom safe area.
    reference: tests/ios/TabBarIOSTests.swift
    why: The home indicator overlaps a bar pinned to the edge on a small phone.
    defect: D-042
---
What keeps going wrong on iOS.
