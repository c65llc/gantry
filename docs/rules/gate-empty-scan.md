---
id: gate-empty-scan
rung: gates
kind: correctness
default: error
---

# gate-empty-scan

## What it catches

A gate, or one of its checks, scanned no items: a clean result that read nothing proves nothing.

## Why

A gate that scans nothing passes. This is the failure mode behind most false confidence: a check pointed at the wrong directory, or reading a file list that came back empty, reports zero findings and looks healthy. Gantry refuses a clean result that read nothing, for the gate as a whole and for each check inside it.

## Fix

Make the gate read what it is meant to read. If a check truly has nothing to scan in this project, remove it from the gate's declared checks.

## Example

```json
{"gate": "chrome", "checks": [{"id": "pattern-has-row", "scanned": 0}]}
```

This fails with `gate-empty-scan`.
