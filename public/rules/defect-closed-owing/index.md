---
title: "defect-closed-owing"
description: "A closed defect owes nothing or less than its class requires, or a wontfix defect gives no reason."
---

# defect-closed-owing

Rung `owes` · correctness · default `error`

## What it catches

A closed defect owes nothing or less than its class requires, or a wontfix defect gives no reason.

## Why

Closing a defect is the point at which the team claims it will not recur, so closing it has to leave something behind. What it must leave depends on the cause: a misunderstood rule leaves a primer line, an unchecked rule leaves an assertion, an unseen defect leaves a test that looks at the screen. A defect closed with nothing owed repeats, and the next person finds it without the history.

## Fix

Add the owes the class requires (`defects.classes.<class>.owes`), or reopen the defect. A `wontfix` defect must say why in `wontfixReason`.

## Example

```yaml
class: unseen
status: closed
owes: []           # defect-closed-owing: unseen owes a gate or a ui-test assertion
```
