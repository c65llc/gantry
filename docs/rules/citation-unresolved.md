---
id: citation-unresolved
rung: refs
kind: correctness
default: error
---

# citation-unresolved

## What it catches

A Gantry record address in a file matched by lint.citations does not resolve.

## Why

Comments and docs point readers at the design decisions behind the code.
Renamed records or primer lines can leave those addresses dangling.

## Fix

Update the address to an existing ruling, defect, or primer line. See
[checking citations](../concepts/lint-rungs-and-gates.md#checking-citations)
for the supported forms and how to select files.

## Example

```swift
// See primer:ios:pin-to-safe-area.
```
