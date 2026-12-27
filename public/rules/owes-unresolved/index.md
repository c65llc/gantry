---
title: "owes-unresolved"
description: "An owe names an assertion, primer line, gate check or amendment that does not exist."
---

# owes-unresolved

Rung `owes` · correctness · default `error`

## What it catches

An owe names an assertion, primer line, gate check or amendment that does not exist.

## Why

An owe is a promise that something durable now exists: a test, a primer line, a gate check or an amendment. A promise to a thing that cannot be found is the same as no promise. Gantry resolves each owe the way an assertion is resolved, and a gate owe has to name a check the gate declares, never just a gate that exists.

## Fix

Create what the owe names, or correct the reference.

## Example

```yaml
owes:
  - kind: primer
    ref: {platform: ios, line: tab-bar-safe-area}   # owes-unresolved if the line is not in primers/ios.md
```
