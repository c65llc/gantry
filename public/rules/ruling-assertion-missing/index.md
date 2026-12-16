---
title: "ruling-assertion-missing"
description: "A ruling with status ruled has no assertions."
---

# ruling-assertion-missing

Rung `assertions` · correctness · default `error`

## What it catches

A ruling with status ruled has no assertions.

## Why

A ruling without an assertion is advice. The ledger exists so that a rule can be enforced, and enforcement needs something that fails when the rule is broken. Requiring at least one assertion per ruled ruling means the ledger never holds a decision that nothing can notice being violated. Manual checklists and "inspected on device" are not assertions.

## Fix

Add an assertion naming a test, gate check or geometry function that holds the ruling.

## Example

```yaml
status: ruled
assertions: []     # ruling-assertion-missing
```
