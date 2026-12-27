---
title: "cell-platform-unknown"
description: "A ruling's cells name a platform that gantry.yaml does not configure."
---

# cell-platform-unknown

Rung `refs` · correctness · default `error`

## What it catches

A ruling's cells name a platform that gantry.yaml does not configure.

## Why

A ruling's cells are keyed by platform. A cell for a platform the project does not configure is an answer to a question nobody asks, and it hides the real platform's cell being missing. Matching the keys to the configuration keeps every answer attached to a platform that is actually built.

## Fix

Rename the cell to a configured platform, or add the platform to gantry.yaml.

## Example

```yaml
cells:
  iphone: "..."     # cell-platform-unknown: the platform is ios
```
