---
id: baseline-grew
rung: history
kind: correctness
default: error
---

# baseline-grew

## What it catches

The lint baseline has an entry the base's baseline lacks: the baseline may only shrink, so fix the finding instead.

## Why

A baseline lets a project adopt Gantry with existing findings recorded and tolerated, on the understanding that the list only ever shrinks. If a change adds a finding to the baseline, the baseline has become a way to silence new problems. Comparing it with the base ref's baseline keeps the debt from growing under the same file that records it.

## Fix

Fix the finding instead of adding it to the baseline. Baseline entries may be removed, never added.

## Example

```console
$ gantry lint --base origin/main
error baseline-grew: the baseline has a new entry for evidence-unreferenced
```
