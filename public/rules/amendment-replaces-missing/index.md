---
title: "amendment-replaces-missing"
description: "An amendment says neither what it replaces nor `replaces: none`."
---

# amendment-replaces-missing

Rung `owes` · correctness · default `error`

## What it catches

An amendment says neither what it replaces nor `replaces: none`.

## Why

A ruling's answer changes over time, and each change is an amendment. An amendment that does not say what it replaces leaves the reader unable to tell which earlier statement is dead, and the old text keeps being quoted. Writing `replaces: none` when nothing is replaced makes the omission a visible choice.

## Fix

Add `replaces` naming the ruling, pass or section the amendment overrides, or `replaces: none`.

## Example

```yaml
amendments:
  - date: 2026-09-15
    summary: Five items, not four.
    change: answer
    replaces: none     # required
```
