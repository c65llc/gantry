---
id: sibling-unreadable
rung: refs
kind: quality
default: info
---

# sibling-unreadable

## What it catches

A sibling's file cannot be read: starboard.yaml or screens.yaml (so @screen references go unchecked), airframe.yaml (so @component and @token references go unchecked), or one Airframe token or component file (its names are left out).

## Why

This is the same honesty as `sibling-unchecked`, for a configuration that exists but cannot be read. A broken file must not make references look checked. The finding names the file so that it can be repaired. An Airframe token file (`<content>/**/*.tokens.json`) or component file (`<content>/components/*.yaml`) that is malformed, nested deeper than 64 levels or larger than 8 MiB is skipped on its own: its names are left out, so refs to them fail as unknown until it is repaired, and the rest of Airframe still resolves.

## Fix

Repair the sibling configuration file the finding names.

## Example

```text
info sibling-unreadable: ignoring the Starboard registry: yaml: line 1: did not find expected node content
info sibling-unreadable: ignoring the Airframe file: unexpected EOF
```
