---
title: "base-empty"
description: "The --base ref holds no gantry project, so the history rules compared against an empty base."
---

# base-empty

Rung `history` · quality · default `info`

## What it catches

The --base ref holds no gantry project that loads, so the history rules compared against an empty base.

## Why

The first pull request of a new project has no gantry.yaml at its base, so there is nothing for the history rules to compare against. Gantry runs them against an empty base so that nothing fails, and says so, so that the absence of findings is not mistaken for a comparison that happened.

## Fix

Nothing, if this is the project's first change. Otherwise check that `--base` names the ref you meant.

## Example

```text
info base-empty: origin/main has no gantry.yaml that loads, so the history rules compared against an empty base
```
