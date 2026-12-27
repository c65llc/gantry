---
title: "link-unresolved"
description: "A relative Markdown link in a record or generated page points at a path that does not exist."
---

# link-unresolved

Rung `refs` · correctness · default `error`

## What it catches

A relative Markdown link in a record or generated page points at a path that does not exist.

## Why

Record authors write links relative to the file they edit. Gantry
rebases those destinations when it copies the text into a generated
page whose directory differs. Checking both locations catches broken
source links and generated links.

## Fix

Correct the destination relative to the record that contains it, then
run `gantry generate`. Paths from the repository root, external URLs
and anchor-only links are left alone. Gantry checks paths outside the content directory as well. Scoped hosts
use the file names in their folder listing to check targets they did not
read.

## Example

In `docs/design/primers/ios.md`, a link to `docs/guides/safe-area.md`
use this destination:

```markdown
[Safe area](../../guides/safe-area.md)
```
