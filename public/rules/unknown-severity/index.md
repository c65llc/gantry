---
title: "unknown-severity"
description: "A defect's severity is not one of defects.severities."
---

# unknown-severity

Rung `schema` · correctness · default `error`

## What it catches

A defect's severity is not one of defects.severities.

## Why

Severity is how a team triages: blocking, polish or future. A value outside the configured list cannot be sorted into the defect list, and a defect nobody can triage sits unseen. The closed list keeps the generated defect page ordered.

## Fix

Use one of `defects.severities`, or add the severity to gantry.yaml.

## Example

```yaml
severity: urgent     # unknown-severity
```
