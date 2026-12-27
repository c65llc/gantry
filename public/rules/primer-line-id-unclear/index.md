---
title: "primer-line-id-unclear"
description: "A primer line ID looks truncated or names different guidance on another platform."
---

# primer-line-id-unclear

Rung `refs` · quality · default `warn`

## What it catches

A primer line ID looks truncated or names different guidance on another platform.

## Why

People need to recognize a line from its ID when reading or writing a
citation. Older importers sometimes cut an ID in the middle of a word or
derived the same short ID from unrelated guidance.

## Fix

Choose a distinct, short ID based on the behavior the line describes.
Update any defect owes and citations, then run `gantry generate`. If a
shared ID is intentional, `lint.rules.primer-line-id-unclear` can be set
to `off` in `gantry.yaml`.

To rename a published line ID, first preview the affected files:

```bash
gantry rename-id primer:ios:old-id pin-to-safe-area
gantry rename-id primer:ios:old-id pin-to-safe-area --apply
```

Configure `lint.citations` with the relevant code and docs globs. The
command updates the primer line, matching defect owes, canonical
addresses, link fragments, and affected generated pages.

## Example

A line whose wrong text begins “Body clips under the toolbar” may have
been imported as `body-c`. Use a readable ID such as `toolbar-clipping`.
