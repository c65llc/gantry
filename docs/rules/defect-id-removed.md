---
id: defect-id-removed
rung: history
kind: correctness
default: error
---

# defect-id-removed

## What it catches

A defect ID that exists at the base is gone: IDs are addresses, never deleted or renumbered.

## Why

Defect IDs are addresses: commits, reviews, primer lines and other defects use them. Deleting or renumbering a published ID turns every one of those into a dead link, and the history of what went wrong goes with it. A defect that no longer applies is closed or marked `wontfix`, never deleted.

## Fix

Restore the defect file. To retire the problem, close it or mark it `wontfix` with a reason.

## Example

```console
$ git rm docs/design/defects/D-042.md   # defect-id-removed
```
