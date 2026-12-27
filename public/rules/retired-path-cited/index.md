---
title: "retired-path-cited"
description: "A repository file points at a path retired during a Gantry migration."
---

# retired-path-cited

Rung `refs` · correctness · default `error`

## What it catches

A repository file points at a path retired during a Gantry migration.

## Why

A pointer stub helps readers who already have an old link. Current code
and docs should send readers directly to the record or generated page
that replaced it.

## Fix

Replace the retired path with its destination from `lint.retiredPaths`.
A project adopting Gantry can baseline intentional historical citations.

## Example

```yaml
lint:
  retiredPaths:
    docs/design/idioms/ios.md: docs/design/primers/ios.md
```

A comment saying `See docs/design/idioms/ios.md` would then report the
replacement primer.
