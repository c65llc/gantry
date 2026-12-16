---
title: "cell-unasserted"
description: "A ruled ruling has an answer for a platform (not n/a) and no assertion on that platform."
---

# cell-unasserted

Rung `assertions` · quality · default `warn`

## What it catches

A ruled ruling has an answer for a platform (not n/a) and no assertion on that platform.

## Why

A ruling's answer for a platform can be held by a test on that platform, or by nothing. A cell with no assertion of its own is a decision that only people remember. The warning lists where the ledger relies on memory so the team can decide which gaps are acceptable.

## Fix

Add an assertion for the platform, or mark the cell `n/a: <reason>` if the platform has no such pattern.

## Example

```yaml
cells: {ios: "Five items.", android: "Five items."}
assertions:
  - {kind: ui-test, ref: TabBarTests.testFive, platform: ios}   # android has none: warn
```
