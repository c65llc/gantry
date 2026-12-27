---
title: "defect-id-collision"
description: "A defect ID is on both sides with a different title: two branches took the same number. The finding carries the next free ID."
---

# defect-id-collision

Rung `history` · correctness · default `error`

## What it catches

A defect ID is on both sides with a different title: two branches took the same number. The finding carries the next free ID.

## Why

Two branches that each file a defect can both take the next number. When they merge, one ID names two different problems and every citation of it is ambiguous. Comparing with the base finds the clash before the merge and offers the next free ID.

## Fix

Renumber the defect that is new on your branch to the ID the finding suggests, and update anything that cites it.

## Example

```text
base:   D-043 "Label is lower case"
branch: D-043 "Tab bar clips"   # defect-id-collision: use D-044
```
