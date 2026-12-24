---
title: "primer-line-drift"
description: "A legacy ❌/✅ bullet in a primer body disagrees with a structured line whose wrong text matches."
---

# primer-line-drift

Rung `refs` · correctness · default `error`

## What it catches

A legacy ❌/✅ bullet in a primer body disagrees with a structured line whose wrong text matches.

## Why

A hand-kept primer converted to Gantry may still include copies of the
front matter's rules. Readers can get conflicting answers when only one
copy is edited.

## Fix

Keep the structured line and remove its duplicate bullet from the body.
If both copies are needed, make the answer and the optional **Why**
annotation agree. Whitespace and line wrapping are ignored. The check
recognizes a ❌ Markdown list item with a ✅ answer on the same line or
in its indented continuation, with optional **Reference** and **Why**
annotations.

## Example

```markdown
- ❌ Pin a bar to the screen edge.
  ✅ Pin it to the safe area.
  **Why** The home indicator overlaps it.
```
