---
title: "not-formatted"
description: "gantry.yaml or a record is not in the canonical form gantry fmt writes."
---

# not-formatted

Rung `schema` · correctness · default `error`

## What it catches

gantry.yaml or a record is not in the canonical form gantry fmt writes.

## Why

Records are edited by people, agents and tools. Without one canonical form, every edit also reshapes unrelated lines, diffs fill with noise and merge conflicts multiply. A single form that `gantry fmt` writes keeps each change to the lines that meant to change, and keeps the history rules' comparison with the base meaningful.

## Fix

Run `gantry fmt` and commit the result. A difference in line endings alone does not count.

## Example

```console
$ gantry fmt
docs/design/rulings/editability.md
```
