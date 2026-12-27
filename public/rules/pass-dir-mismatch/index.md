---
title: "pass-dir-mismatch"
description: "A pass's directory is not named <id>-<slug>, or a second pass has the same id."
---

# pass-dir-mismatch

Rung `schema` · correctness · default `error`

## What it catches

A pass's directory is not named <id>-<slug>, or a second pass has the same id.

## Why

A design pass is a dated unit of review work, and its frames, defects and rulings are cited by its ID. If the directory name and the ID disagree, or two passes share an ID, a citation can resolve to the wrong pass without anyone noticing. The directory name is the address, so it has to say what the record says.

## Fix

Rename the directory to `<id>-<slug>`, or change the pass's `id` so it is unique.

## Example

```text
passes/037-editor-iphone/pass.md   # id: 038  -> pass-dir-mismatch
```
