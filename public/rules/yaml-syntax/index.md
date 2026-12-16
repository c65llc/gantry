---
title: "yaml-syntax"
description: "gantry.yaml, a record's front matter or the evidence manifest cannot be read as one YAML document."
---

# yaml-syntax

Rung `schema` · correctness · default `error`

## What it catches

gantry.yaml, a record's front matter or the evidence manifest cannot be read as one YAML document.

## Why

If a file cannot be read as one YAML document, nothing in it can be checked, and a rule that skips what it cannot read reports a clean result for a file it never saw. Reporting the syntax error by name keeps an unreadable record from looking like a good one.

## Fix

Fix the syntax at the line the finding gives. Quote any value that contains a colon followed by a space, and keep to one document per file.

## Example

```yaml
noun: Mobile tab bar: five items   # yaml-syntax: a second colon; quote the value
```
