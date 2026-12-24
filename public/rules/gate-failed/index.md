---
title: "gate-failed"
description: "A gate reported a finding, or could not be believed: it timed out, printed no JSON report, exited non-zero without a finding, exempted without a reason, or reported other checks than gantry.yaml declares."
---

# gate-failed

Rung `gates` · correctness · default `error`

## What it catches

A gate reported a finding, or could not be believed: it timed out, printed no JSON report, exited non-zero without a finding, exempted without a reason, or reported other checks than gantry.yaml declares.

## Why

A project gate is a command Gantry runs and believes only on its own terms. A gate that reports a finding has found a defect. A gate that times out, prints no JSON, exits non-zero without saying why, exempts something without a reason, or reports different checks than gantry.yaml declares cannot be believed, and not believing it is the safe reading.

## Fix

Fix the finding the gate reports, or repair the gate so that it prints the JSON report, exits cleanly and gives a reason for every exemption.

## Example

```yaml
gates:
  chrome: {run: "node scripts/check-chrome-gate.mjs --json", checks: [pattern-has-row]}
```
