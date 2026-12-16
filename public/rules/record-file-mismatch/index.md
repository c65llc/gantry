---
title: "record-file-mismatch"
description: "A ruling's or a defect's id is not its file name."
---

# record-file-mismatch

Rung `schema` · correctness · default `error`

## What it catches

A ruling's or a defect's id is not its file name.

## Why

Records are found by name: `@ruling:mobile-tab-bar` is `rulings/mobile-tab-bar.md`. When the ID inside a file differs from its file name, two readers can disagree about which record a reference means, and a rename can leave citations pointing at an answer that has moved. The file name and the ID are one address, written twice, and Gantry checks that they agree.

## Fix

Rename the file to the ID, or correct the `id` field. If other records cite the old ID, update them in the same change.

## Example

```text
rulings/tab-bar.md     # id: mobile-tab-bar  -> record-file-mismatch
```
