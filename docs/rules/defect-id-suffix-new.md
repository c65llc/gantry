---
id: defect-id-suffix-new
rung: history
kind: correctness
default: error
---

# defect-id-suffix-new

## What it catches

A new defect ID carries a letter suffix: suffixes only mark legacy duplicates, so a new defect takes the next number.

## Why

A letter suffix such as `D-249b` only exists in older projects, where two defects once shared a number. It is a scar, not a scheme. Allowing new suffixes would make collisions look resolved while leaving two addresses that sort and parse differently, so a new defect takes the next number.

## Fix

Rename the new defect to the next free number.

## Example

```yaml
id: D-249b      # defect-id-suffix-new
```
