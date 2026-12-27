---
title: "ruling-duplicate-noun"
description: "Two rulings name the same pattern: their nouns match, ignoring case and surrounding space."
---

# ruling-duplicate-noun

Rung `schema` · correctness · default `error`

## What it catches

Two rulings name the same pattern: their nouns match, ignoring case and surrounding space.

## Why

The ledger holds one row per pattern. When two rulings name the same pattern, an implementer finds whichever one they search for first, and the two answers can drift apart without any record admitting a conflict. Matching nouns ignoring case and spacing catches the near-duplicates that a plain comparison misses.

## Fix

Merge the two rulings. If one replaces the other for a different pattern, mark the old one `superseded` and name its successor. If it is the same pattern with a new answer, add an amendment instead.

## Example

```yaml
noun: Tab bar         # rulings/tab-bar.md
noun: tab  bar        # rulings/tabs.md -> ruling-duplicate-noun
```
