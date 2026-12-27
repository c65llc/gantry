---
title: "frontmatter-invalid"
description: "A Markdown record's front matter is missing or never closed."
---

# frontmatter-invalid

Rung `schema` · correctness · default `error`

## What it catches

A Markdown record's front matter is missing or never closed.

## Why

Each record keeps its structured answer in front matter, and the body carries the argument. A record whose front matter is missing or unclosed has no machine-readable answer, so every rule that would have read it would skip it. Failing loudly here keeps a malformed file from disappearing from the ledger.

## Fix

Start the file with a line of `---`, put the YAML under it, and close it with another `---` line.

## Example

```markdown
---
id: mobile-tab-bar
status: ruled

The closing line is missing.   # frontmatter-invalid
```
