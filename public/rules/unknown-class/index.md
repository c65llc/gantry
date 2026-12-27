---
title: "unknown-class"
description: "A defect's class is not one of defects.classes."
---

# unknown-class

Rung `schema` · correctness · default `error`

## What it catches

A defect's class is not one of defects.classes.

## Why

A defect's class is its root cause, and the class decides what closing it owes: an unread rule owes an assertion, a mistranslation owes a primer line, and so on. A class that is not in `defects.classes` has no owe attached, so the defect could be closed without leaving anything behind to stop it recurring.

## Fix

Use one of the classes listed under `defects.classes`, or add the class and what it owes to gantry.yaml.

## Example

```yaml
class: sloppy      # unknown-class
```
